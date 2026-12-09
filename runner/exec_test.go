package runner

import (
	"runtime"
	"strings"
	"testing"
)

func TestSafeEnvAllowsOnlyAllowlistedHostVariables(t *testing.T) {
	t.Setenv("FB_TEST_SECRET", "super-secret")
	t.Setenv("PATH", "/usr/bin:/bin")

	env := SafeEnv("USERNAME=alice", "PASSWORD=pw")
	joined := strings.Join(env, "\n")

	if !strings.Contains(joined, "PATH=/usr/bin:/bin") {
		t.Errorf("PATH should be inherited, got %q", joined)
	}
	if !strings.Contains(joined, "USERNAME=alice") || !strings.Contains(joined, "PASSWORD=pw") {
		t.Errorf("explicit variables missing: %q", joined)
	}
	if strings.Contains(joined, "FB_TEST_SECRET") {
		t.Fatalf("non-allowlisted host secret leaked into child env: %q", joined)
	}
}

func TestIsEnvAllowed(t *testing.T) {
	if !IsEnvAllowed("PATH") {
		t.Error("PATH should be allowed")
	}
	if IsEnvAllowed("AWS_SECRET_ACCESS_KEY") {
		t.Error("secret variables must not be allowed")
	}
}

func TestCommandParsesQuotedArguments(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shlex quoting is POSIX-specific")
	}

	cmd, err := Command("/bin/echo", []string{"PATH=/usr/bin:/bin"})
	if err != nil {
		t.Fatalf("Command: %v", err)
	}
	if cmd.Env == nil || len(cmd.Env) != 1 {
		t.Fatalf("env not applied: %v", cmd.Env)
	}

	cmd, err = Command(`/bin/echo "two words"`, nil)
	if err != nil {
		t.Fatalf("Command with quotes: %v", err)
	}
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("Output: %v", err)
	}
	if strings.TrimSpace(string(out)) != "two words" {
		t.Errorf("expected quoted argument to stay intact, got %q", out)
	}
}

func TestCommandRejectsEmpty(t *testing.T) {
	if _, err := Command("   ", nil); err == nil {
		t.Fatal("expected error for empty command")
	}
}

func TestSafeEnvDoesNotMutateCaller(t *testing.T) {
	extra := []string{"FILE=/tmp/a"}
	env := SafeEnv(extra...)
	env[0] = "CHANGED"
	if extra[0] != "FILE=/tmp/a" {
		t.Fatal("SafeEnv mutated caller-provided slice")
	}
}
