// Package main demonstrates fail-closed tool policies and human approvals
// using agent.Hooks and agent.ApproverFunc with a mock model.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"

	"github.com/ijaidev/gojent/core/agent"
	"github.com/ijaidev/gojent/core/llm"
	"github.com/ijaidev/gojent/core/tool"
	"github.com/ijaidev/gojent/providers/mockllm"
)

// PurgeCacheInput specifies which cache namespace to clear.
type PurgeCacheInput struct {
	Namespace string `json:"namespace" description:"Cache namespace to purge"`
}

// PurgeCacheOutput reports the result of a cache purge.
type PurgeCacheOutput struct {
	Namespace string `json:"namespace"`
	Cleared   bool   `json:"cleared"`
}

func purgeCacheTool() tool.Tool {
	return tool.MustNew(tool.Config[PurgeCacheInput, PurgeCacheOutput]{
		ID:          "purge_cache",
		Description: "Permanently purge all entries in a cache namespace.",
		Annotations: tool.Annotations{Destructive: true},
		Execute: func(_ context.Context, in PurgeCacheInput) (PurgeCacheOutput, error) {
			fmt.Printf("  [tool] purge_cache(%s) executed\n", in.Namespace)
			return PurgeCacheOutput{Namespace: in.Namespace, Cleared: true}, nil
		},
	})
}

func destructivePolicy() agent.Policy {
	return agent.Hooks{
		OnBeforeTool: func(_ context.Context, req *agent.ToolRequest) (agent.Decision, error) {
			if req.Spec.Annotations.Destructive {
				return agent.Ask, nil
			}
			return agent.Allow, nil
		},
	}
}

func newScriptedModel(namespace string) llm.Model {
	turn := 0
	return mockllm.New().ApplyOptions(
		mockllm.WithCustomStreamHandler(func(ctx context.Context, req *llm.Request) (llm.Stream, error) {
			turn++
			if turn == 1 {
				input, err := json.Marshal(PurgeCacheInput{Namespace: namespace})
				if err != nil {
					return nil, err
				}
				return llm.NewSliceStream(ctx, []llm.StreamEvent{
					llm.MessageStart{Model: "mock-llm"},
					llm.PartStart{Index: 0, Part: llm.NewToolCallPart(llm.ToolCall{
						CallID: "call_purge",
						Name:   "purge_cache",
						Input:  input,
					})},
					llm.PartEnd{Index: 0},
					llm.MessageEnd{
						Status:       llm.MessageStatusCompleted,
						FinishReason: llm.FinishReasonTool,
					},
				}), nil
			}

			reply := fmt.Sprintf("Purged cache namespace %q.", namespace)
			for i := len(req.Messages) - 1; i >= 0; i-- {
				results := req.Messages[i].ToolResults()
				for j := range results {
					if results[j].Status == llm.ToolStatusDenied {
						reply = fmt.Sprintf("Skipped purging %q because the request was denied.", namespace)
					}
				}
			}
			return llm.NewSliceStream(ctx, []llm.StreamEvent{
				llm.MessageStart{Model: "mock-llm"},
				llm.PartStart{Index: 0, Part: llm.NewTextPart("")},
				llm.PartDelta{Index: 0, Kind: llm.PartTypeText, Text: reply},
				llm.PartEnd{Index: 0},
				llm.MessageEnd{
					Status:       llm.MessageStatusCompleted,
					FinishReason: llm.FinishReasonStop,
				},
			}), nil
		}),
	)
}

func runDemo(ctx context.Context, title, namespace string, opts agent.RunOptions) error {
	fmt.Printf("=== %s ===\n", title)

	bot, err := agent.New(agent.Config{
		Name:         "ops-assistant",
		Instructions: "You manage cache maintenance tasks.",
		Model:        newScriptedModel(namespace),
		Tools:        []tool.Tool{purgeCacheTool()},
	})
	if err != nil {
		return fmt.Errorf("create agent: %w", err)
	}

	run, err := bot.StreamWith(ctx, fmt.Sprintf("Purge the %s cache.", namespace), opts)
	if err != nil {
		return fmt.Errorf("start stream: %w", err)
	}
	for event := range run.Events() {
		if end, ok := event.(agent.ToolEnd); ok {
			switch {
			case errors.Is(end.Err, agent.ErrToolDenied):
				fmt.Printf("  [policy] %s denied (%v)\n", end.Call.Name, end.Err)
			case end.Err != nil:
				fmt.Printf("  [tool error] %s: %v\n", end.Call.Name, end.Err)
			default:
				fmt.Printf("  [policy] %s allowed and completed\n", end.Call.Name)
			}
		}
	}
	response, err := run.Wait(ctx)
	if err != nil {
		return fmt.Errorf("wait: %w", err)
	}
	fmt.Printf("Agent: %s\n\n", response.Text)
	return nil
}

func run(ctx context.Context) error {
	policy := destructivePolicy()

	if err := runDemo(ctx, "Demo 1: Destructive tool approved by operator", "staging", agent.RunOptions{
		Policy: policy,
		Approver: agent.ApproverFunc(func(_ context.Context, req agent.ToolRequest) (bool, error) {
			fmt.Printf("  [approver] approving %s(%s)\n", req.Call.Name, req.Call.Arguments)
			return true, nil
		}),
	}); err != nil {
		return err
	}

	if err := runDemo(ctx, "Demo 2: Destructive tool denied by operator", "production", agent.RunOptions{
		Policy: policy,
		Approver: agent.ApproverFunc(func(_ context.Context, req agent.ToolRequest) (bool, error) {
			fmt.Printf("  [approver] denying %s(%s)\n", req.Call.Name, req.Call.Arguments)
			return false, nil
		}),
	}); err != nil {
		return err
	}

	return runDemo(ctx, "Demo 3: Ask without approver fails closed", "production", agent.RunOptions{
		Policy: policy,
	})
}

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}
