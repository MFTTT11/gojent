package exec_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ijaidev/gojent/core/tool"
	"github.com/ijaidev/gojent/tools/exec"
)

func TestExecuteCommand_Success(t *testing.T) {
	cmdTool, err := exec.NewExecuteCommandTool()
	if err != nil {
		t.Fatalf("failed to create execute tool: %v", err)
	}

	inputBytes, _ := json.Marshal(exec.CommandInput{
		Command: "echo 'hello from gojent'",
	})

	resAny, err := cmdTool.Execute(context.Background(), tool.Call{Arguments: inputBytes})
	if err != nil {
		t.Fatalf("command failed: %v", err)
	}

	res := resAny.Data.(exec.CommandOutput)
	if res.ExitCode != 0 {
		t.Errorf("expected exit code 0, got %d", res.ExitCode)
	}
	if !strings.Contains(res.Stdout, "hello from gojent") {
		t.Errorf("unexpected stdout: %q", res.Stdout)
	}
}

func TestExecuteCommand_Failure(t *testing.T) {
	cmdTool, err := exec.NewExecuteCommandTool()
	if err != nil {
		t.Fatalf("failed to create execute tool: %v", err)
	}

	inputBytes, _ := json.Marshal(exec.CommandInput{
		Command: "nonexistent_command_12345",
	})

	resAny, err := cmdTool.Execute(context.Background(), tool.Call{Arguments: inputBytes})
	if err != nil {
		t.Fatalf("expected non-nil result even on exit failure, got error: %v", err)
	}

	res := resAny.Data.(exec.CommandOutput)
	if res.ExitCode == 0 {
		t.Errorf("expected non-zero exit code for invalid command, got %d", res.ExitCode)
	}
}

func TestExecuteCommand_Timeout(t *testing.T) {
	cmdTool, err := exec.NewExecuteCommandTool(exec.Config{
		DefaultTimeout: 200 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("failed to create execute tool: %v", err)
	}

	inputBytes, _ := json.Marshal(exec.CommandInput{
		Command:        "sleep 2",
		TimeoutSeconds: 1, // Will timeout with 1s sleep vs 2s
	})

	start := time.Now()
	resAny, err := cmdTool.Execute(context.Background(), tool.Call{Arguments: inputBytes})
	duration := time.Since(start)

	if err != nil {
		t.Fatalf("expected timed out CommandOutput, got error: %v", err)
	}

	res := resAny.Data.(exec.CommandOutput)
	if !res.TimedOut {
		t.Errorf("expected TimedOut to be true, got false (duration: %v)", duration)
	}
}

func TestExecuteCommand_TimeoutKillsChildProcesses(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test relies on POSIX shell background jobs")
	}

	cmdTool, err := exec.NewExecuteCommandTool()
	if err != nil {
		t.Fatalf("failed to create execute tool: %v", err)
	}

	// The background sleep inherits the output pipes. Killing only the shell
	// leaves it running and blocks Wait until WaitDelay expires.
	inputBytes, _ := json.Marshal(exec.CommandInput{
		Command:        "sleep 10 & sleep 10",
		TimeoutSeconds: 1,
	})

	start := time.Now()
	resAny, err := cmdTool.Execute(context.Background(), tool.Call{Arguments: inputBytes})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("expected timed out CommandOutput, got error: %v", err)
	}

	res := resAny.Data.(exec.CommandOutput)
	if !res.TimedOut {
		t.Errorf("expected TimedOut to be true after %v", elapsed)
	}
	if elapsed > 4*time.Second {
		t.Errorf("timeout took %v; child processes kept the output pipes open", elapsed)
	}
}

func TestExecuteCommand_AnnotationsAndExecutionMode(t *testing.T) {
	cmdTool, err := exec.NewExecuteCommandTool()
	if err != nil {
		t.Fatalf("NewExecuteCommandTool: %v", err)
	}

	spec := cmdTool.Spec()
	wantAnnotations := tool.Annotations{Destructive: true, OpenWorld: true}
	if spec.Annotations != wantAnnotations {
		t.Errorf("Annotations = %+v, want %+v", spec.Annotations, wantAnnotations)
	}
	if spec.ExecutionMode != tool.ExecutionSequential {
		t.Errorf("ExecutionMode = %q, want %q", spec.ExecutionMode, tool.ExecutionSequential)
	}
}

func TestExecuteCommand_BaseDirContainment(t *testing.T) {
	pwdCmd := "pwd"
	if runtime.GOOS == "windows" {
		pwdCmd = "cd"
	}

	baseDir := t.TempDir()
	subDir := filepath.Join(baseDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}
	outsideDir := t.TempDir()
	escapeLink := filepath.Join(baseDir, "escape")
	if err := os.Symlink(outsideDir, escapeLink); err != nil {
		t.Fatalf("symlink escape: %v", err)
	}

	resolvedBase, err := filepath.EvalSymlinks(baseDir)
	if err != nil {
		t.Fatalf("EvalSymlinks(baseDir): %v", err)
	}
	resolvedSub, err := filepath.EvalSymlinks(subDir)
	if err != nil {
		t.Fatalf("EvalSymlinks(subDir): %v", err)
	}
	resolvedOutside, err := filepath.EvalSymlinks(outsideDir)
	if err != nil {
		t.Fatalf("EvalSymlinks(outsideDir): %v", err)
	}

	runPwd := func(t *testing.T, cmdTool tool.Tool, workingDir string) (string, error) {
		t.Helper()
		inputBytes, err := json.Marshal(exec.CommandInput{
			Command:    pwdCmd,
			WorkingDir: workingDir,
		})
		if err != nil {
			t.Fatalf("marshal input: %v", err)
		}
		resAny, err := cmdTool.Execute(context.Background(), tool.Call{Arguments: inputBytes})
		if err != nil {
			return "", err
		}
		out := resAny.Data.(exec.CommandOutput)
		if out.ExitCode != 0 {
			t.Fatalf("pwd exit code = %d, stderr = %q", out.ExitCode, out.Stderr)
		}
		gotDir := strings.TrimSpace(out.Stdout)
		resolvedGot, err := filepath.EvalSymlinks(gotDir)
		if err != nil {
			return gotDir, nil
		}
		return resolvedGot, nil
	}

	// Pass an uncleaned path to verify BaseDir normalization.
	confined, err := exec.NewExecuteCommandTool(exec.Config{
		BaseDir: filepath.Join(baseDir, "sub", ".."),
	})
	if err != nil {
		t.Fatalf("NewExecuteCommandTool(BaseDir): %v", err)
	}

	t.Run("default runs in BaseDir", func(t *testing.T) {
		got, err := runPwd(t, confined, "")
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if got != resolvedBase {
			t.Errorf("pwd = %q, want %q", got, resolvedBase)
		}
	})

	t.Run("relative subdir inside BaseDir allowed", func(t *testing.T) {
		got, err := runPwd(t, confined, "sub")
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if got != resolvedSub {
			t.Errorf("pwd = %q, want %q", got, resolvedSub)
		}
	})

	t.Run("absolute subdir inside BaseDir allowed", func(t *testing.T) {
		got, err := runPwd(t, confined, subDir)
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		if got != resolvedSub {
			t.Errorf("pwd = %q, want %q", got, resolvedSub)
		}
	})

	for _, tc := range []struct {
		name       string
		workingDir string
	}{
		{name: "absolute path outside BaseDir", workingDir: outsideDir},
		{name: "relative traversal outside BaseDir", workingDir: filepath.Join("..", filepath.Base(outsideDir))},
		{name: "escaping symlink inside BaseDir", workingDir: "escape"},
	} {
		t.Run("rejects "+tc.name, func(t *testing.T) {
			if _, err := runPwd(t, confined, tc.workingDir); !errors.Is(err, exec.ErrWorkingDirOutsideBase) {
				t.Fatalf("Execute(%q) err = %v, want ErrWorkingDirOutsideBase", tc.workingDir, err)
			}
		})
	}

	t.Run("empty BaseDir preserves unsandboxed behavior", func(t *testing.T) {
		unsandboxed, err := exec.NewExecuteCommandTool()
		if err != nil {
			t.Fatalf("NewExecuteCommandTool(): %v", err)
		}
		got, err := runPwd(t, unsandboxed, outsideDir)
		if err != nil {
			t.Fatalf("Execute(outsideDir): %v", err)
		}
		if got != resolvedOutside {
			t.Errorf("pwd = %q, want %q", got, resolvedOutside)
		}
	})
}
