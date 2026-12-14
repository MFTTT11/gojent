package agent_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/ijaidev/gojent/core/agent"
)

func TestDecision_ZeroValueIsFailClosed(t *testing.T) {
	if agent.Decision(0) != agent.DecisionUnknown {
		t.Fatalf("zero Decision = %v, want DecisionUnknown", agent.Decision(0))
	}
	if got := agent.DecisionUnknown.String(); got != "unknown" {
		t.Errorf("DecisionUnknown.String() = %q", got)
	}
}

func TestPolicyChain_BeforeToolUsesExplicitRestrictiveness(t *testing.T) {
	policyFor := func(decision agent.Decision) agent.Policy {
		return agent.Hooks{
			OnBeforeTool: func(context.Context, *agent.ToolRequest) (agent.Decision, error) {
				return decision, nil
			},
		}
	}

	tests := []struct {
		name  string
		chain agent.PolicyChain
		want  agent.Decision
	}{
		{
			name:  "all allow",
			chain: agent.PolicyChain{policyFor(agent.Allow), policyFor(agent.Allow)},
			want:  agent.Allow,
		},
		{
			name:  "deny wins over allow",
			chain: agent.PolicyChain{policyFor(agent.Allow), policyFor(agent.Deny)},
			want:  agent.Deny,
		},
		{
			name:  "ask wins over deny",
			chain: agent.PolicyChain{policyFor(agent.Deny), policyFor(agent.Ask)},
			want:  agent.Ask,
		},
		{
			name:  "terminate wins",
			chain: agent.PolicyChain{policyFor(agent.Terminate), policyFor(agent.Ask), policyFor(agent.Deny)},
			want:  agent.Terminate,
		},
		{
			name:  "unknown fails closed",
			chain: agent.PolicyChain{policyFor(agent.DecisionUnknown), policyFor(agent.Allow)},
			want:  agent.DecisionUnknown,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.chain.BeforeTool(context.Background(), &agent.ToolRequest{})
			if err != nil {
				t.Fatalf("BeforeTool: %v", err)
			}
			if got != tc.want {
				t.Errorf("decision = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPolicyChain_ErrorDenies(t *testing.T) {
	boom := errors.New("boom")
	chain := agent.PolicyChain{agent.Hooks{
		OnBeforeTool: func(context.Context, *agent.ToolRequest) (agent.Decision, error) {
			return agent.Allow, boom
		},
	}}

	decision, err := chain.BeforeTool(context.Background(), &agent.ToolRequest{})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if decision != agent.Deny {
		t.Errorf("decision = %v, want Deny", decision)
	}
}

func TestPolicyChain_HookOrder(t *testing.T) {
	var calls []string
	hooks := func(name string) agent.Hooks {
		return agent.Hooks{
			OnBeforeModel: func(context.Context, *agent.ModelRequest) error {
				calls = append(calls, "before model "+name)
				return nil
			},
			OnAfterModel: func(context.Context, *agent.ModelResult) {
				calls = append(calls, "after model "+name)
			},
			OnBeforeTool: func(context.Context, *agent.ToolRequest) (agent.Decision, error) {
				calls = append(calls, "before tool "+name)
				return agent.Allow, nil
			},
			OnAfterTool: func(context.Context, *agent.ToolResult) {
				calls = append(calls, "after tool "+name)
			},
		}
	}
	chain := agent.PolicyChain{hooks("outer"), nil, hooks("inner")}
	if err := chain.BeforeModel(t.Context(), &agent.ModelRequest{}); err != nil {
		t.Fatal(err)
	}
	if err := chain.AfterModel(t.Context(), &agent.ModelResult{}); err != nil {
		t.Fatal(err)
	}
	if _, err := chain.BeforeTool(t.Context(), &agent.ToolRequest{}); err != nil {
		t.Fatal(err)
	}
	if err := chain.AfterTool(t.Context(), &agent.ToolResult{}); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"before model outer", "before model inner", "after model inner", "after model outer",
		"before tool outer", "before tool inner", "after tool inner", "after tool outer",
	}
	if !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
}

func TestPolicyChain_BeforeModelStopsOnError(t *testing.T) {
	blocked := errors.New("blocked")
	chain := agent.PolicyChain{
		agent.Hooks{OnBeforeModel: func(context.Context, *agent.ModelRequest) error { return blocked }},
		agent.Hooks{OnBeforeModel: func(context.Context, *agent.ModelRequest) error {
			t.Error("policy ran after a previous policy blocked the request")
			return nil
		}},
	}
	if err := chain.BeforeModel(t.Context(), &agent.ModelRequest{}); !errors.Is(err, blocked) {
		t.Errorf("BeforeModel = %v, want blocked", err)
	}
}
