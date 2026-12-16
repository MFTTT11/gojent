package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ijaidev/gojent/core/tool"
)

func Example_nonStreaming() {
	if err := runNonStreaming(context.Background()); err != nil {
		panic(err)
	}
	// Output:
	// === Demo 1: Autonomous tool loop (non-streaming) ===
	// User: What is 42 multiplied by 7?
	//   [tool] calculator(multiply, 42, 7) = 294
	// Agent: 42 multiplied by 7 is 294.
	// [usage] 95 total tokens
	//
	// --- trajectory ---
	//   1 system -> You are a math assistant with access to a calculator.
	//   2 user -> What is 42 multiplied by 7?
	//   3 assistant -> calculator({"operation":"multiply","a":42,"b":7})
	//   4 tool calculator -> {"operation":"multiply","result":294}
	//   5 assistant -> 42 multiplied by 7 is 294.
}

func TestStreamedWeatherDemo(t *testing.T) {
	if err := runStreaming(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestCalculator(t *testing.T) {
	calc := calculatorTool()
	for _, tc := range []struct {
		op      string
		b, want float64
		wantErr string
	}{
		{"add", 2, 9, ""},
		{"subtract", 2, 5, ""},
		{"multiply", 2, 14, ""},
		{"divide", 2, 3.5, ""},
		{"divide", 0, 0, "division by zero"},
		{"unknown", 2, 0, "unsupported operation"},
	} {
		args, err := json.Marshal(CalculatorInput{Operation: tc.op, A: 7, B: tc.b})
		if err != nil {
			t.Fatal(err)
		}
		result, err := calc.Execute(t.Context(), tool.Call{Arguments: args})
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("%s: got %v, want %q", tc.op, err, tc.wantErr)
			}
			continue
		}
		if err != nil || result.Data != (CalculatorOutput{Operation: tc.op, Result: tc.want}) {
			t.Errorf("%s: got %v, %v, want %v", tc.op, result.Data, err, tc.want)
		}
	}
}
