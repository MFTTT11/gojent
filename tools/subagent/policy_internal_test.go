package subagent

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/ijaidev/gojent/core/agent"
	"github.com/ijaidev/gojent/core/tool"
)

func TestStrictPolicyChain(t *testing.T) {
	var calls []string
	policy := func(name string, decision agent.Decision) agent.Hooks {
		return agent.Hooks{
			OnBeforeModel: func(context.Context, *agent.ModelRequest) error {
				calls = append(calls, name+" before model")
				return nil
			},
			OnAfterModel: func(context.Context, *agent.ModelResult) { calls = append(calls, name+" after model") },
			OnBeforeTool: func(context.Context, *agent.ToolRequest) (agent.Decision, error) {
				calls = append(calls, name+" before tool")
				return decision, nil
			},
			OnAfterTool: func(context.Context, *agent.ToolResult) { calls = append(calls, name+" after tool") },
		}
	}
	for _, tc := range []struct{ parent, child, want agent.Decision }{
		{agent.Allow, agent.Ask, agent.Ask},
		{agent.Deny, agent.Ask, agent.Deny},
		{agent.Ask, agent.Deny, agent.Deny},
		{agent.DecisionUnknown, agent.Allow, agent.DecisionUnknown},
		{agent.Terminate, agent.Deny, agent.Terminate},
	} {
		calls = nil
		chain := strictPolicyChain{policy("parent", tc.parent), nil, policy("child", tc.child)}
		if err := chain.BeforeModel(t.Context(), &agent.ModelRequest{}); err != nil {
			t.Fatal(err)
		}
		if err := chain.AfterModel(t.Context(), &agent.ModelResult{}); err != nil {
			t.Fatal(err)
		}
		if got, err := chain.BeforeTool(t.Context(), &agent.ToolRequest{}); err != nil || got != tc.want {
			t.Errorf("%v with %v = %v, %v, want %v", tc.parent, tc.child, got, err, tc.want)
		}
		if err := chain.AfterTool(t.Context(), &agent.ToolResult{}); err != nil {
			t.Fatal(err)
		}
		want := []string{
			"parent before model", "child before model", "child after model", "parent after model",
			"parent before tool", "child before tool", "child after tool", "parent after tool",
		}
		if !slices.Equal(calls, want) {
			t.Errorf("policy order: %v", calls)
		}
	}
}

func TestStrictPolicyStopsOnError(t *testing.T) {
	failure := errors.New("policy error")
	chain := strictPolicyChain{agent.Hooks{
		OnBeforeModel: func(context.Context, *agent.ModelRequest) error { return failure },
		OnBeforeTool:  func(context.Context, *agent.ToolRequest) (agent.Decision, error) { return agent.Allow, failure },
	}, agent.Hooks{
		OnBeforeModel: func(context.Context, *agent.ModelRequest) error { t.Fatal("called after model error"); return nil },
		OnBeforeTool: func(context.Context, *agent.ToolRequest) (agent.Decision, error) {
			t.Fatal("called after tool error")
			return agent.Allow, nil
		},
	}}
	if err := chain.BeforeModel(t.Context(), &agent.ModelRequest{}); !errors.Is(err, failure) {
		t.Fatalf("BeforeModel: %v", err)
	}
	if d, err := chain.BeforeTool(t.Context(), &agent.ToolRequest{}); d != agent.Deny || !errors.Is(err, failure) {
		t.Fatalf("BeforeTool: %v, %v", d, err)
	}
}

func TestSinkPanicDoesNotDropLaterEvents(t *testing.T) {
	var text string
	sinks := subagentMultiSink{
		nil,
		agent.SinkFunc(func(agent.Event) { panic("sink failed") }),
		agent.SinkFunc(func(ev agent.Event) { text += ev.(agent.TextDelta).Text }),
	}
	sinks.Emit(agent.TextDelta{Text: "one"})
	sinks.Emit(agent.TextDelta{Text: "two"})
	if text != "onetwo" {
		t.Errorf("received %q", text)
	}
}

func TestResolveChildTools(t *testing.T) {
	makeTool := func(name string) tool.Tool {
		return tool.MustNew(tool.Config[struct{}, string]{ID: name, Execute: func(context.Context, struct{}) (string, error) { return name, nil }})
	}
	read, write, extra := makeTool("read"), makeTool("write"), makeTool("extra")
	failure := errors.New("build error")
	for _, tc := range []struct {
		name              string
		profile           Profile
		requested, want   []string
		buildErr, wantErr error
	}{
		{"static overrides and fallback", Profile{Tools: []tool.Tool{read}, ToolNames: []string{"read", "write", "fallback"}}, []string{"write", "fallback"}, []string{"read", "write", "fallback"}, nil, nil},
		{"dynamic subset", Profile{isDynamic: true, ToolNames: []string{"read", "write"}}, []string{"write"}, []string{"read", "write"}, nil, nil},
		{"outside allowlist", Profile{isDynamic: true, ToolNames: []string{"extra"}}, nil, nil, nil, ErrCapabilityDenied},
		{"missing dynamic tool", Profile{isDynamic: true, ToolNames: []string{"missing"}}, []string{"missing"}, nil, nil, ErrCapabilityDenied},
		{"missing static tool", Profile{ToolNames: []string{"missing"}}, []string{"missing"}, nil, nil, ErrInvalidProfile},
		{"static builder failure", Profile{ToolNames: []string{"write"}}, []string{"write"}, nil, failure, failure},
		{"dynamic builder failure", Profile{isDynamic: true, ToolNames: []string{"write"}}, []string{"write"}, nil, failure, failure},
		{"default tools", Profile{}, nil, []string{"extra", "write"}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &Manager{cfg: ManagerConfig{
				Dynamic: &DynamicConfig{AllowedTools: []tool.Tool{read, makeTool("fallback")}, AllowedToolNames: []string{"write", "missing"}},
				ToolBuilder: func(_ context.Context, req ToolBuildRequest) ([]tool.Tool, error) {
					if req.SubagentID != "child" || req.ParentSessionID != "parent" || req.Workspace.Path != "workspace" || !slices.Equal(req.RequestedTools, tc.requested) {
						t.Fatalf("unexpected builder request: %+v", req)
					}
					return []tool.Tool{nil, extra, write, write}, tc.buildErr
				},
			}}
			got, err := m.resolveChildTools(t.Context(), "child", "parent", tc.profile, WorkspaceHandle{Path: "workspace"})
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v", err, tc.wantErr)
			}
			var names []string
			for _, item := range got {
				names = append(names, item.Spec().Name)
			}
			if !slices.Equal(names, tc.want) {
				t.Errorf("resolved %v, want %v", names, tc.want)
			}
		})
	}
}
