package runner

import (
	"errors"
	"os"
	"os/exec"
	"slices"
)

// passthroughEnv is the allowlist of host environment variables that hook
// commands may inherit. Anything else — database passwords, API tokens, cloud
// credentials — stays in the server process and is never handed to a
// user-defined command.
var passthroughEnv = []string{
	"PATH",
	"LANG",
	"LC_ALL",
	"LANGUAGE",
	"TZ",
	"HOME",
	"TMP",
	"TEMP",
	"TMPDIR",
	"COMSPEC",
	"SystemRoot",
	"PATHEXT",
}

// SafeEnv builds a minimal child environment from the allowlist plus
// caller-provided values. Use it for every externally spawned command so the
// command runner and the authentication hook share the same isolation level.
func SafeEnv(extra ...string) []string {
	env := make([]string, 0, len(passthroughEnv)+len(extra))
	for _, key := range passthroughEnv {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}

	return append(env, extra...)
}

// IsEnvAllowed reports whether a host variable may be referenced by a hook
// command via $VAR expansion.
func IsEnvAllowed(key string) bool {
	return slices.Contains(passthroughEnv, key)
}

// Command builds an exec.Cmd from a command string using the shared shlex
// parser. Both the command runner and the authentication hook use this entry
// point, so command strings are tokenized identically and credentials are
// never injected by string concatenation.
func Command(raw string, env []string) (*exec.Cmd, error) {
	name, args, err := SplitCommandAndArgs(raw)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, errors.New("runner: empty command")
	}

	cmd := exec.Command(name, args...)
	cmd.Env = env
	return cmd, nil
}
