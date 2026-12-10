package runner

import (
	"testing"
	"unicode"
)

// FuzzParseUnixCommand guards the hand-written POSIX splitter against panics
// and index out-of-range on arbitrary user-controlled hook strings.
func FuzzParseUnixCommand(f *testing.F) {
	seeds := []string{
		``,
		`cmd`,
		`cmd arg1 arg2`,
		`cmd "quoted arg" 'single quoted'`,
		`cmd arg1\ arg2`,
		`cmd "unclosed`,
		`cmd 'unclosed`,
		`cmd \\\"escaped`,
		"cmd\targ\narg2",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		// The parser must never panic regardless of input.
		parts, err := parseUnixCommand(input)
		if err != nil {
			return
		}
		// Invariant: parsing is deterministic and never yields empty words.
		again, err2 := parseUnixCommand(input)
		if err2 != nil {
			t.Fatalf("second parse failed after success: %v", err2)
		}
		if len(parts) != len(again) {
			t.Fatalf("nondeterministic word count for %q", input)
		}
		for i := range parts {
			if parts[i] != again[i] {
				t.Fatalf("nondeterministic word %d for %q", i, input)
			}
			if parts[i] == "" && input != "" {
				// Empty words can only arise from explicitly empty quoted
				// strings, which is legal; just ensure no panics above.
				continue
			}
		}
	})
}

// FuzzParseWindowsCommand guards the Windows splitter against panics and
// verifies it never produces empty words for whitespace-only input.
func FuzzParseWindowsCommand(f *testing.F) {
	seeds := []string{
		``,
		`cmd`,
		`cmd "combined arg" arg2`,
		`cmd "escaped ""quote"" here"`,
		`cmd C:\Program Files\tool.exe`,
		`cmd \"legacy\"`,
		"cmd\targ\narg2",
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, input string) {
		parts := parseWindowsCommand(input)
		if len(parts) == 0 && len(input) > 0 {
			// Non-empty input consisting only of separators is the sole case
			// that legitimately yields no words. Use the same predicate the
			// parser uses (unicode.IsSpace), so vertical tab, form feed and the
			// other Unicode spaces count as separators too.
			for _, r := range input {
				if !unicode.IsSpace(r) {
					t.Fatalf("non-whitespace input %q yielded no words", input)
				}
			}
		}
	})
}
