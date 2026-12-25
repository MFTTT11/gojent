package agent_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ijaidev/gojent/core/agent"
	"github.com/ijaidev/gojent/core/llm"
	"github.com/ijaidev/gojent/core/tool"
)

func TestAgent_RejectsUnsupportedFeaturesBeforeModelCall(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options []agent.Option
		want    string
	}{
		{
			"media sorted and deduplicated",
			[]agent.Option{agent.WithMedia(
				llm.FileFromID("image1", "image/png"),
				llm.FileFromID("video", "video/mp4"),
				llm.FileFromID("image2", "image/jpeg"),
				llm.FileFromID("audio", "audio/wav"),
				llm.FileFromID("document", "application/pdf"),
			)},
			"audio input, documents, video, vision",
		},
		{
			"reasoning and tools",
			[]agent.Option{
				agent.WithTools(newEchoTool(t, "echo", nil)),
				agent.WithReasoning(llm.ReasoningConfig{Level: llm.ReasoningLevelMedium}),
			},
			"reasoning, tools",
		},
		{
			"json", []agent.Option{agent.WithResponseFormat(&llm.ResponseFormat{Type: llm.ResponseFormatJSON})},
			"json output",
		},
		{
			"strict schema", []agent.Option{agent.WithOutputSchema[echoInput]()},
			"json schema, strict json schema",
		},
		{
			"policy adds server state and remote tools",
			[]agent.Option{agent.WithHooks(agent.Hooks{
				OnBeforeModel: func(_ context.Context, req *agent.ModelRequest) error {
					req.Request.State.Mode = llm.StateModeServer
					req.Request.Tools = []llm.ToolDefinition{
						{Name: "search", Kind: llm.ToolKindServer},
						{Name: "lookup", Kind: llm.ToolKindMCP},
					}
					return nil
				},
			})},
			"hosted tools, mcp, server state, tools",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := &cacheFeatureModel{scriptModel: &scriptModel{}}
			a := mustAgent(t, agent.Config{Name: "limited", Model: model})
			_, err := a.Generate(t.Context(), "go", tc.options...)
			if !errors.Is(err, llm.ErrUnsupported) || !strings.HasSuffix(err.Error(), tc.want) {
				t.Fatalf("Generate = %v, want ErrUnsupported listing %q", err, tc.want)
			}
			if model.CallCount() != 0 {
				t.Error("unsupported request reached the model")
			}
		})
	}
}

func TestAgent_ChecksRemoteToolSupportOnReplay(t *testing.T) {
	history := []llm.Message{
		llm.AssistantMessageWithParts(
			llm.NewToolCallPart(llm.ToolCall{CallID: "a", Name: "search", Kind: llm.ToolKindServer}),
			llm.NewToolCallPart(llm.ToolCall{CallID: "b", Name: "lookup", Kind: llm.ToolKindMCP}),
		),
		llm.ToolResultsMessage(llm.ToolResult{CallID: "b", Name: "lookup", Kind: llm.ToolKindMCP}),
	}
	model := &scriptModel{steps: []step{finalText("done")}}
	a := mustAgent(t, agent.Config{Name: "replay", Model: model})
	_, err := a.GenerateMessages(t.Context(), history)
	if !errors.Is(err, llm.ErrUnsupported) || !strings.HasSuffix(err.Error(), "hosted tools, mcp") || model.CallCount() != 0 {
		t.Fatalf("GenerateMessages = %v, calls = %d, want unsupported replay before dispatch", err, model.CallCount())
	}
}

func TestAgent_WithMediaPreservesTurnOrder(t *testing.T) {
	file := llm.FileFromBytes([]byte("data"), "image/png")
	for _, tc := range []struct {
		name        string
		input, want []llm.Message
	}{
		{"media only", nil, []llm.Message{llm.UserMessageWithParts(file)}},
		{"trailing user", []llm.Message{llm.UserMessage("describe")}, []llm.Message{
			llm.UserMessageWithParts(llm.NewTextPart("describe"), file),
		}},
		{"after assistant", []llm.Message{llm.AssistantMessage("ready")}, []llm.Message{
			llm.AssistantMessage("ready"), llm.UserMessageWithParts(file),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := &scriptModel{steps: []step{finalText("done")}}
			a := mustAgent(t, agent.Config{Name: "media", Model: model})
			original := llm.CloneMessages(tc.input)
			if _, err := a.GenerateMessages(t.Context(), tc.input, agent.WithMedia(file)); err != nil {
				t.Fatal(err)
			}
			if got := model.Calls()[0].Messages; !reflect.DeepEqual(got, tc.want) {
				t.Errorf("messages = %+v, want %+v", got, tc.want)
			}
			if !reflect.DeepEqual(tc.input, original) {
				t.Error("WithMedia modified the caller's messages")
			}
		})
	}
}

func TestAgent_ReasoningCapabilityChecks(t *testing.T) {
	posBudget := 1024
	zeroBudget := 0
	yes := true
	no := false

	t.Run("rejects non-level reasoning requests on non-reasoning models", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			cfg  llm.ReasoningConfig
		}{
			{name: "positive budget", cfg: llm.ReasoningConfig{BudgetTokens: &posBudget}},
			{name: "include thoughts true", cfg: llm.ReasoningConfig{IncludeThoughts: &yes}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				model := &cacheFeatureModel{scriptModel: &scriptModel{}}
				a := mustAgent(t, agent.Config{Name: "limited", Model: model})
				_, err := a.Generate(t.Context(), "go", agent.WithReasoning(tc.cfg))
				if !errors.Is(err, llm.ErrUnsupported) || !strings.HasSuffix(err.Error(), "reasoning") {
					t.Fatalf("Generate = %v, want ErrUnsupported listing reasoning", err)
				}
				if model.CallCount() != 0 {
					t.Error("unsupported reasoning request reached the model")
				}
			})
		}
	})

	t.Run("allows explicit disable reasoning configs on non-reasoning models", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			cfg  llm.ReasoningConfig
		}{
			{name: "level none", cfg: llm.ReasoningConfig{Level: llm.ReasoningLevelNone}},
			{name: "zero budget", cfg: llm.ReasoningConfig{BudgetTokens: &zeroBudget}},
			{name: "include thoughts false", cfg: llm.ReasoningConfig{IncludeThoughts: &no}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				model := &cacheFeatureModel{scriptModel: &scriptModel{steps: []step{finalText("ok")}}}
				a := mustAgent(t, agent.Config{Name: "limited", Model: model})
				res, err := a.Generate(t.Context(), "go", agent.WithReasoning(tc.cfg))
				if err != nil {
					t.Fatalf("Generate = %v, want nil", err)
				}
				if res.Text != "ok" || model.CallCount() != 1 {
					t.Fatalf("res.Text=%q calls=%d", res.Text, model.CallCount())
				}
			})
		}
	})
}

func TestAgent_ChecksFilePartsInToolResultsAndMixedCaseMIME(t *testing.T) {
	t.Run("mixed-case MIME types map to media capabilities", func(t *testing.T) {
		model := &cacheFeatureModel{scriptModel: &scriptModel{}}
		a := mustAgent(t, agent.Config{Name: "limited", Model: model})
		_, err := a.Generate(t.Context(), "go", agent.WithMedia(
			llm.FileFromID("img", "IMAGE/PNG"),
			llm.FileFromID("aud", "Audio/WAV"),
			llm.FileFromID("vid", "ViDeO/mp4"),
			llm.FileFromID("doc", "Application/PDF"),
		))
		want := "audio input, documents, video, vision"
		if !errors.Is(err, llm.ErrUnsupported) || !strings.HasSuffix(err.Error(), want) {
			t.Fatalf("Generate = %v, want ErrUnsupported listing %q", err, want)
		}
		if model.CallCount() != 0 {
			t.Error("unsupported mixed-case MIME request reached the model")
		}
	})

	t.Run("tool result file parts rejected on replay", func(t *testing.T) {
		history := []llm.Message{
			llm.AssistantMessageWithParts(llm.NewToolCallPart(llm.ToolCall{CallID: "c1", Name: "fetch"})),
			llm.ToolResultsMessage(llm.ToolResult{
				CallID: "c1",
				Name:   "fetch",
				Content: []llm.Part{
					llm.NewTextPart("attached"),
					llm.FileFromBytes([]byte("png"), "IMAGE/PNG"),
					llm.FileFromBytes([]byte("pdf"), "application/pdf"),
				},
			}),
		}
		model := &cacheFeatureModel{scriptModel: &scriptModel{steps: []step{finalText("done")}}}
		a := mustAgent(t, agent.Config{Name: "replay", Model: model})
		_, err := a.GenerateMessages(t.Context(), history)
		want := "documents, vision"
		if !errors.Is(err, llm.ErrUnsupported) || !strings.HasSuffix(err.Error(), want) {
			t.Fatalf("GenerateMessages = %v, want ErrUnsupported listing %q", err, want)
		}
		if model.CallCount() != 0 {
			t.Error("unsupported tool result media reached the model on replay")
		}
	})

	t.Run("tool result file parts rejected after tool execution before next model call", func(t *testing.T) {
		fileTool := newFileReturningTool(t, "screenshot", llm.FileFromBytes([]byte("png"), "IMAGE/PNG"))
		model := &cacheFeatureModel{
			features: llm.Features{Tools: true},
			scriptModel: &scriptModel{steps: []step{
				toolCallStep(llm.ToolCall{CallID: "c1", Name: "screenshot", Input: []byte(`{}`)}),
				finalText("should not run"),
			}},
		}
		a := mustAgent(t, agent.Config{Name: "exec", Model: model, Tools: []tool.Tool{fileTool}})
		_, err := a.Generate(t.Context(), "take screenshot")
		if !errors.Is(err, llm.ErrUnsupported) || !strings.HasSuffix(err.Error(), "vision") {
			t.Fatalf("Generate = %v, want ErrUnsupported listing vision", err)
		}
		if model.CallCount() != 1 {
			t.Fatalf("model calls = %d, want 1 (blocked before second dispatch)", model.CallCount())
		}
	})
}

func newFileReturningTool(t *testing.T, id string, part *llm.FilePart) tool.Tool {
	t.Helper()
	return tool.MustNew(tool.Config[struct{}, tool.Result]{
		ID:          id,
		Description: "Return a file part.",
		Execute: func(_ context.Context, _ struct{}) (tool.Result, error) {
			return tool.NewFileResult("captured", part), nil
		},
	})
}
