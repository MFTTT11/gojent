package llm_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"

	"github.com/ijaidev/gojent/core/llm"
)

func TestSliceStream_Close(t *testing.T) {
	stream := llm.NewSliceStream(context.Background(), []llm.StreamEvent{
		llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Text: "chunk"},
	})
	if err := stream.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := stream.Recv(); !errors.Is(err, llm.ErrStreamClosed) {
		t.Errorf("Recv = %v, want ErrStreamClosed", err)
	}
}

func TestChannelStream(t *testing.T) {
	ch := make(chan llm.StreamEvent, 2)
	errCh := make(chan error, 1)
	cancels := 0
	cancel := func() { cancels++ }
	stream := llm.NewChannelStream(context.Background(), cancel, ch, errCh)

	ch <- llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Text: "part1"}
	ch <- llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Text: "part2"}
	close(ch)

	first, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv: %v", err)
	}
	if delta := first.(llm.PartDelta); delta.Text != "part1" {
		t.Fatalf("first = %+v", delta)
	}
	second, err := stream.Recv()
	if err != nil {
		t.Fatalf("Recv: %v", err)
	}
	if delta := second.(llm.PartDelta); delta.Text != "part2" {
		t.Fatalf("second = %+v", delta)
	}
	if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("Recv = %v, want io.EOF", err)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if cancels != 1 {
		t.Errorf("cancel called %d times, want once", cancels)
	}
	if _, err := stream.Recv(); !errors.Is(err, llm.ErrStreamClosed) {
		t.Errorf("Recv after Close = %v, want ErrStreamClosed", err)
	}
}

func TestChannelStream_CancellationWithoutEvents(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	stream := llm.NewChannelStream(ctx, cancel, make(chan llm.StreamEvent), nil)
	defer func() { _ = stream.Close() }()
	cancel()
	if _, err := stream.Recv(); !errors.Is(err, context.Canceled) {
		t.Errorf("Recv = %v, want context.Canceled", err)
	}
}

func TestChannelStream_Error(t *testing.T) {
	ch := make(chan llm.StreamEvent)
	errCh := make(chan error, 1)
	testErr := errors.New("network failure")
	errCh <- testErr
	stream := llm.NewChannelStream(context.Background(), nil, ch, errCh)
	defer func() { _ = stream.Close() }()
	if _, err := stream.Recv(); !errors.Is(err, testErr) {
		t.Errorf("Recv = %v, want %v", err, testErr)
	}
}

func TestChannelStream_TerminalErrorSurvivesClosedChannel(t *testing.T) {
	testErr := errors.New("provider stream failed")
	for i := 0; i < 500; i++ {
		ch := make(chan llm.StreamEvent)
		errCh := make(chan error, 1)
		errCh <- testErr
		close(errCh)
		close(ch)
		stream := llm.NewChannelStream(context.Background(), nil, ch, errCh)
		_, err := stream.Recv()
		_ = stream.Close()
		if !errors.Is(err, testErr) {
			t.Fatalf("iteration %d: Recv = %v, want %v", i, err, testErr)
		}
	}
}

func TestChannelStream_CleanCloseReturnsEOF(t *testing.T) {
	ch := make(chan llm.StreamEvent)
	errCh := make(chan error, 1)
	close(errCh)
	close(ch)
	stream := llm.NewChannelStream(context.Background(), nil, ch, errCh)
	defer func() { _ = stream.Close() }()
	if _, err := stream.Recv(); !errors.Is(err, io.EOF) {
		t.Fatalf("Recv = %v, want io.EOF", err)
	}
}

func TestAssembler_InterleavedParts(t *testing.T) {
	assembler := llm.NewAssembler(llm.RoleAssistant)
	events := []llm.StreamEvent{
		llm.MessageStart{ID: "resp-1", Model: "test"},
		llm.PartStart{Index: 0, Part: llm.NewReasoningPart("")},
		llm.PartDelta{Index: 0, Kind: llm.PartTypeReasoning, Text: "plan "},
		llm.PartDelta{Index: 0, Kind: llm.PartTypeReasoning, Text: "first"},
		llm.PartStart{Index: 1, Part: llm.NewTextPart("")},
		llm.PartDelta{Index: 1, Kind: llm.PartTypeText, Text: "hello "},
		llm.PartDelta{Index: 1, Kind: llm.PartTypeText, Text: "world"},
		llm.PartStart{Index: 2, Part: llm.NewToolCallPart(llm.ToolCall{})},
		llm.PartDelta{Index: 2, Kind: llm.PartTypeToolCall, Call: &llm.ToolCallDelta{
			ItemID: "item-a", CallID: "call-a", Name: "lookup", InputFragment: `{"q":`,
		}},
		llm.PartDelta{Index: 2, Kind: llm.PartTypeToolCall, Call: &llm.ToolCallDelta{
			InputFragment: `"go"}`,
		}},
		llm.PartStart{Index: 3, Part: llm.NewToolCallPart(llm.ToolCall{})},
		llm.PartDelta{Index: 3, Kind: llm.PartTypeToolCall, Call: &llm.ToolCallDelta{
			CallID: "call-b", Name: "lookup", InputSnapshot: json.RawMessage(`{"q":"rust"}`),
		}},
		llm.PartEnd{Index: 0},
		llm.PartEnd{Index: 1},
		llm.PartEnd{Index: 2},
		llm.PartEnd{Index: 3},
		llm.MessageEnd{
			Status:          llm.MessageStatusCompleted,
			FinishReason:    llm.FinishReasonTool,
			RawFinishReason: "tool_use",
			Usage:           llm.Usage{PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15},
		},
	}
	for _, event := range events {
		if err := assembler.Apply(event); err != nil {
			t.Fatalf("Apply(%T): %v", event, err)
		}
	}

	response, err := assembler.Finish()
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if response.ID != "resp-1" || response.Model != "test" {
		t.Errorf("response = %+v", response)
	}
	if response.FinishReason != llm.FinishReasonTool || response.RawFinishReason != "tool_use" {
		t.Errorf("finish = %q / %q", response.FinishReason, response.RawFinishReason)
	}
	if response.Usage.TotalTokens != 15 {
		t.Errorf("usage = %+v", response.Usage)
	}
	if len(response.Message.Content) != 4 {
		t.Fatalf("content = %d, want 4", len(response.Message.Content))
	}
	if got := response.Message.Content[0].(*llm.ReasoningPart).Text; got != "plan first" {
		t.Errorf("reasoning = %q", got)
	}
	if got := response.Message.Content[1].(*llm.TextPart).Text; got != "hello world" {
		t.Errorf("text = %q", got)
	}
	calls := response.Message.ToolCalls()
	if len(calls) != 2 {
		t.Fatalf("calls = %d", len(calls))
	}
	if calls[0].ItemID != "item-a" || calls[0].CallID != "call-a" || string(calls[0].Input) != `{"q":"go"}` {
		t.Errorf("call a = %+v", calls[0])
	}
	if calls[1].CallID != "call-b" || string(calls[1].Input) != `{"q":"rust"}` {
		t.Errorf("call b = %+v", calls[1])
	}
	if err := response.Message.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
}

func TestAssembler_IndexZeroWithoutPartStart(t *testing.T) {
	assembler := llm.NewAssembler(llm.RoleAssistant)
	if err := assembler.Apply(llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Text: "hi"}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if err := assembler.Apply(llm.MessageEnd{FinishReason: llm.FinishReasonStop}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	response, err := assembler.Finish()
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if len(response.Message.Content) != 1 || response.Message.Text() != "hi" {
		t.Errorf("content = %+v", response.Message.Content)
	}
}

func TestAssembler_LatePartStartMergesToolCall(t *testing.T) {
	assembler := llm.NewAssembler(llm.RoleAssistant)
	events := []llm.StreamEvent{
		llm.PartDelta{Index: 0, Kind: llm.PartTypeToolCall, Call: &llm.ToolCallDelta{
			CallID: "call-a", InputFragment: `{"q":`,
		}},
		llm.PartStart{Index: 0, Part: llm.NewToolCallPart(llm.ToolCall{Name: "lookup"})},
		llm.PartDelta{Index: 0, Kind: llm.PartTypeToolCall, Call: &llm.ToolCallDelta{
			InputFragment: `"go"}`,
		}},
		llm.MessageEnd{FinishReason: llm.FinishReasonTool},
	}
	for _, event := range events {
		if err := assembler.Apply(event); err != nil {
			t.Fatalf("Apply(%T): %v", event, err)
		}
	}
	response, err := assembler.Finish()
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	call := response.Message.ToolCalls()[0]
	if call.Name != "lookup" || call.CallID != "call-a" || string(call.Input) != `{"q":"go"}` {
		t.Errorf("call = %+v", call)
	}
}

func TestAssembler_ReplaceResetsText(t *testing.T) {
	assembler := llm.NewAssembler(llm.RoleAssistant)
	events := []llm.StreamEvent{
		llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Text: "hel"},
		llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Replace: true, Text: "hello"},
		llm.MessageEnd{},
	}
	for _, event := range events {
		if err := assembler.Apply(event); err != nil {
			t.Fatalf("Apply: %v", err)
		}
	}
	response, err := assembler.Finish()
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if got := response.Message.Text(); got != "hello" {
		t.Errorf("text = %q", got)
	}
}

func TestAssembler_ProviderMetadataMerge(t *testing.T) {
	assembler := llm.NewAssembler(llm.RoleAssistant)
	events := []llm.StreamEvent{
		llm.PartDelta{
			Index: 0, Kind: llm.PartTypeReasoning, Text: "thought",
			Provider: llm.ProviderData{
				"google":    json.RawMessage(`{"signature":"a"}`),
				"anthropic": json.RawMessage(`{"signature":"x"}`),
			},
		},
		llm.PartDelta{
			Index: 0, Kind: llm.PartTypeReasoning, Text: " more",
			Provider: llm.ProviderData{
				"google": json.RawMessage(`{"signature":"b"}`),
			},
		},
		llm.ProviderEvent{Provider: "google", Raw: json.RawMessage(`{"trace":1}`)},
		llm.MessageEnd{},
	}
	for _, event := range events {
		if err := assembler.Apply(event); err != nil {
			t.Fatalf("Apply(%T): %v", event, err)
		}
	}
	response, err := assembler.Finish()
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	reasoning := response.Message.Content[0].(*llm.ReasoningPart)
	if string(reasoning.Provider["google"]) != `{"signature":"b"}` {
		t.Errorf("google = %s", reasoning.Provider["google"])
	}
	if string(reasoning.Provider["anthropic"]) != `{"signature":"x"}` {
		t.Errorf("anthropic = %s", reasoning.Provider["anthropic"])
	}
	if string(response.Message.Provider["google"]) != `{"trace":1}` {
		t.Errorf("message provider = %s", response.Message.Provider["google"])
	}
}

func TestAssembler_Errors(t *testing.T) {
	tests := []struct {
		name   string
		events []llm.StreamEvent
	}{
		{
			name: "duplicate part start",
			events: []llm.StreamEvent{
				llm.PartStart{Index: 0, Part: llm.NewTextPart("a")},
				llm.PartStart{Index: 0, Part: llm.NewTextPart("b")},
			},
		},
		{
			name: "negative index",
			events: []llm.StreamEvent{
				llm.PartDelta{Index: -1, Kind: llm.PartTypeText, Text: "x"},
			},
		},
		{
			name: "delta after part end",
			events: []llm.StreamEvent{
				llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Text: "a"},
				llm.PartEnd{Index: 0},
				llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Text: "b"},
			},
		},
		{
			name: "kind mismatch",
			events: []llm.StreamEvent{
				llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Text: "a"},
				llm.PartDelta{Index: 0, Kind: llm.PartTypeReasoning, Text: "b"},
			},
		},
		{
			name: "part end unknown index",
			events: []llm.StreamEvent{
				llm.PartEnd{Index: 2},
			},
		},
		{
			name: "event after end",
			events: []llm.StreamEvent{
				llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Text: "a"},
				llm.MessageEnd{},
				llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Text: "b"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assembler := llm.NewAssembler(llm.RoleAssistant)
			var err error
			for _, event := range tt.events {
				if err = assembler.Apply(event); err != nil {
					break
				}
			}
			if err == nil {
				t.Fatal("Apply succeeded, want error")
			}
		})
	}
}

func TestAssembler_FinishRequiresMessageEnd(t *testing.T) {
	assembler := llm.NewAssembler(llm.RoleAssistant)
	if err := assembler.Apply(llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Text: "a"}); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if _, err := assembler.Finish(); !errors.Is(err, llm.ErrInvalidMessage) {
		t.Fatalf("Finish = %v, want ErrInvalidMessage", err)
	}
}

func TestAssembler_FinishSkipsEmptyParts(t *testing.T) {
	assembler := llm.NewAssembler(llm.RoleAssistant)
	events := []llm.StreamEvent{
		llm.PartStart{Index: 0, Part: llm.NewTextPart("")},
		llm.PartDelta{Index: 1, Kind: llm.PartTypeText, Text: "kept"},
		llm.MessageEnd{},
	}
	for _, event := range events {
		if err := assembler.Apply(event); err != nil {
			t.Fatalf("Apply: %v", err)
		}
	}
	response, err := assembler.Finish()
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if len(response.Message.Content) != 1 || response.Message.Text() != "kept" {
		t.Errorf("content = %+v", response.Message.Content)
	}
}

func TestAssembler_LateStartsAndSnapshots(t *testing.T) {
	reasoning := llm.NewReasoningPart("")
	reasoning.Summary = []string{"summary"}
	if err := reasoning.Set("test", "signature"); err != nil {
		t.Fatal(err)
	}
	events := []llm.StreamEvent{
		&llm.MessageStart{ID: "response"},
		&llm.PartDelta{Kind: llm.PartTypeReasoning, Text: "partial"},
		&llm.PartStart{Part: reasoning},
		&llm.PartDelta{Kind: llm.PartTypeReasoning, Text: "revised", Replace: true},
		&llm.PartEnd{},
		&llm.PartDelta{Index: 1, Kind: llm.PartTypeRefusal, Text: "partial"},
		&llm.PartDelta{Index: 1, Kind: llm.PartTypeRefusal, Text: "cannot", Replace: true},
		&llm.PartDelta{Index: 1, Kind: llm.PartTypeRefusal, Text: " answer"},
		&llm.PartEnd{Index: 1},
		&llm.ProviderEvent{Provider: "test", Raw: json.RawMessage(`{"id":1}`)},
		&llm.MessageEnd{},
	}
	a := llm.NewAssembler("")
	for _, event := range events {
		if err := a.Apply(event); err != nil {
			t.Fatalf("Apply(%T): %v", event, err)
		}
	}
	// The adapter can reuse its buffers after the late start is merged.
	reasoning.Summary[0] = "changed"
	reasoning.Provider["test"][1] = 'X'
	resp, err := a.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if resp.ID != "response" || resp.Message.Role != llm.RoleAssistant || string(resp.Message.Provider["test"]) != `{"id":1}` {
		t.Errorf("response = %+v", resp)
	}
	if len(resp.Message.Content) != 2 {
		t.Fatalf("content = %+v", resp.Message.Content)
	}
	got := resp.Message.Content[0].(*llm.ReasoningPart)
	if got.Text != "revised" || len(got.Summary) != 1 || got.Summary[0] != "summary" {
		t.Errorf("reasoning = %+v", got)
	}
	var signature string
	if err := got.Get("test", &signature); err != nil || signature != "signature" {
		t.Errorf("signature = %q, err = %v", signature, err)
	}
	if refusal := resp.Message.Content[1].(*llm.RefusalPart); refusal.Text != "cannot answer" {
		t.Errorf("refusal = %q", refusal.Text)
	}
}

func TestAssembler_ToolCallReplacementPreservesIdentity(t *testing.T) {
	a := llm.NewAssembler("")
	for _, event := range []llm.StreamEvent{
		llm.PartDelta{Kind: llm.PartTypeToolCall, Call: &llm.ToolCallDelta{Name: "lookup"}},
		llm.PartStart{Part: llm.NewToolCallPart(llm.ToolCall{
			CallID: "call", ItemID: "item", Input: json.RawMessage(`{"old":true}`),
		})},
		llm.PartDelta{Kind: llm.PartTypeToolCall, Replace: true, Call: &llm.ToolCallDelta{InputFragment: `{"q":`}},
		llm.PartDelta{Kind: llm.PartTypeToolCall, Call: &llm.ToolCallDelta{InputFragment: `"go"}`}},
		llm.MessageEnd{},
	} {
		if err := a.Apply(event); err != nil {
			t.Fatalf("Apply(%T): %v", event, err)
		}
	}
	resp, err := a.Finish()
	if err != nil {
		t.Fatal(err)
	}
	calls := resp.Message.ToolCalls()
	if len(calls) != 1 || calls[0].Name != "lookup" || calls[0].CallID != "call" ||
		calls[0].ItemID != "item" || string(calls[0].Input) != `{"q":"go"}` {
		t.Errorf("calls = %+v", calls)
	}
}

func TestAssembler_RejectsMalformedEvents(t *testing.T) {
	for _, tc := range []struct {
		name  string
		event llm.StreamEvent
		want  error
	}{
		{"typed nil", (*llm.PartDelta)(nil), llm.ErrInvalidPart},
		{"missing part", llm.PartStart{}, llm.ErrInvalidPart},
		{"missing kind", llm.PartDelta{Text: "text"}, llm.ErrInvalidPart},
		{"file delta", llm.PartDelta{Kind: llm.PartTypeFile, Text: "data"}, llm.ErrInvalidPart},
		{"call on text", llm.PartDelta{Kind: llm.PartTypeText, Call: &llm.ToolCallDelta{}}, llm.ErrInvalidPart},
		{"call on reasoning", llm.PartDelta{Kind: llm.PartTypeReasoning, Call: &llm.ToolCallDelta{}}, llm.ErrInvalidPart},
		{"call on refusal", llm.PartDelta{Kind: llm.PartTypeRefusal, Call: &llm.ToolCallDelta{}}, llm.ErrInvalidPart},
		{"text on call", llm.PartDelta{Kind: llm.PartTypeToolCall, Text: "text"}, llm.ErrInvalidPart},
		{"missing call", llm.PartDelta{Kind: llm.PartTypeToolCall}, llm.ErrInvalidToolCall},
		{"missing provider", llm.ProviderEvent{Raw: json.RawMessage(`{}`)}, llm.ErrInvalidPart},
		{"unknown status", llm.MessageEnd{Status: "unknown"}, llm.ErrInvalidMessage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := llm.NewAssembler("").Apply(tc.event); !errors.Is(err, tc.want) {
				t.Fatalf("Apply = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestAssembler_FinishRejectsIncompleteContent(t *testing.T) {
	for _, tc := range []struct {
		name  string
		delta llm.PartDelta
		want  error
	}{
		{"gap", llm.PartDelta{Index: 1, Kind: llm.PartTypeText, Text: "second"}, llm.ErrInvalidMessage},
		{"empty", llm.PartDelta{Kind: llm.PartTypeRefusal}, llm.ErrInvalidMessage},
		{"truncated arguments", llm.PartDelta{Kind: llm.PartTypeToolCall, Call: &llm.ToolCallDelta{
			Name: "lookup", CallID: "call", InputFragment: `{"q":`,
		}}, llm.ErrInvalidToolCall},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := llm.NewAssembler("")
			if err := a.Apply(tc.delta); err != nil {
				t.Fatal(err)
			}
			if err := a.Apply(llm.MessageEnd{}); err != nil {
				t.Fatal(err)
			}
			if _, err := a.Finish(); !errors.Is(err, tc.want) {
				t.Fatalf("Finish = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestSliceStream_CancellationStopsBufferedEvents(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stream := llm.NewSliceStream(ctx, []llm.StreamEvent{llm.MessageStart{ID: "first"}, llm.MessageEnd{}})
	defer func() { _ = stream.Close() }()
	if event, err := stream.Recv(); err != nil || event != (llm.MessageStart{ID: "first"}) {
		t.Fatalf("first Recv = %v, %v", event, err)
	}
	cancel()
	if event, err := stream.Recv(); event != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("Recv after cancellation = %v, %v, want nil, context.Canceled", event, err)
	}
}
