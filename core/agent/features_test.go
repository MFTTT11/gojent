package agent_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ijaidev/gojent/core/agent"
	"github.com/ijaidev/gojent/core/llm"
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
