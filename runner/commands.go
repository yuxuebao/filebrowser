// Copyright 2015 Light Code Labs, LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package runner

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unicode"
)

const (
	osWindows = "windows"
	osLinux   = "linux"
)

var runtimeGoos = runtime.GOOS

// SplitCommandAndArgs takes a command string and parses it shell-style into the
// command and its separate arguments.
func SplitCommandAndArgs(command string) (cmd string, args []string, err error) {
	var parts []string

	if runtimeGoos == osWindows {
		parts = parseWindowsCommand(command) // parse it Windows-style
	} else {
		parts, err = parseUnixCommand(command) // parse it Unix-style
		if err != nil {
			err = errors.New("error parsing command: " + err.Error())
			return
		}
	}

	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
		err = errors.New("no command contained in '" + command + "'")
		return
	}

	cmd = parts[0]
	if len(parts) > 1 {
		args = parts[1:]
	}

	return
}

// parseUnixCommand splits a POSIX-style command line into words using shell
// quoting rules: whitespace separates words, single quotes preserve everything
// literally, double quotes preserve whitespace (with backslash escaping only
// for ", \, $, and `), and a backslash outside quotes escapes the next rune.
// An unclosed quote is an error rather than being silently accepted.
//
// This replaces the archived github.com/flynn/go-shlex dependency with a small,
// self-contained parser so hook command parsing has no abandoned third-party
// code in its path.
func parseUnixCommand(cmd string) ([]string, error) {
	var parts []string
	var word []rune
	var hasWord bool

	runes := []rune(cmd)
	flush := func() {
		if hasWord {
			parts = append(parts, string(word))
			word = word[:0]
			hasWord = false
		}
	}

	for i := 0; i < len(runes); i++ {
		ch := runes[i]
		switch {
		case unicode.IsSpace(ch):
			flush()

		case ch == '\'':
			// Single quotes: everything until the next quote is literal.
			hasWord = true
			closed := false
			for i++; i < len(runes); i++ {
				if runes[i] == '\'' {
					closed = true
					break
				}
				word = append(word, runes[i])
			}
			if !closed {
				return nil, fmt.Errorf("unclosed single quote in %q", cmd)
			}

		case ch == '"':
			// Double quotes: whitespace is literal; backslash escapes only
			// the characters that are special inside double quotes.
			hasWord = true
			closed := false
			for i++; i < len(runes); i++ {
				c := runes[i]
				if c == '"' {
					closed = true
					break
				}
				if c == '\\' && i+1 < len(runes) {
					next := runes[i+1]
					switch next {
					case '"', '\\', '$', '`':
						word = append(word, next)
						i++
						continue
					case '\n':
						// Line continuation inside double quotes.
						i++
						continue
					}
				}
				word = append(word, c)
			}
			if !closed {
				return nil, fmt.Errorf("unclosed double quote in %q", cmd)
			}

		case ch == '\\':
			// Outside quotes a backslash escapes any following rune.
			hasWord = true
			if i+1 >= len(runes) {
				// Trailing backslash is a literal backslash (matches shlex).
				word = append(word, '\\')
				continue
			}
			i++
			word = append(word, runes[i])

		default:
			hasWord = true
			word = append(word, ch)
		}
	}
	flush()

	return parts, nil
}

// parseWindowsCommand parses a Windows command line into an argument list,
// following CommandLineToArgvW conventions for the common cases:
//   - spaces inside double quotes are not token delimiters
//   - a literal quote is written as "" (doubled) inside a quoted section
//   - backslashes are path separators except when immediately before a quote
//
// Escaping a quote with a backslash (\") is accepted for compatibility with
// legacy hook strings, but the doubled-quote form ("") is the safe canonical
// spelling and is what new configurations should use: backslash-escaping is
// ambiguous at the end of a word and is a classic source of parser differentials.
//
// A POSIX shlex splitter cannot be used here because it treats backslashes as
// escape characters everywhere, which would corrupt Windows paths such as
// C:\Program Files\tool.exe.
func parseWindowsCommand(cmd string) []string {
	const backslash = '\\'
	const quote = '"'

	var parts []string
	var part string
	var inQuotes bool
	// started tracks whether the current word has begun, which is not the same
	// as part != "": a quoted empty argument ("") is a real, empty word, and
	// leading whitespace must not be folded into the first word.
	var started bool
	var lastRune rune

	for i, ch := range cmd {
		if i != 0 {
			lastRune = rune(cmd[i-1])
		}

		if ch == backslash {
			// put it in the part - for now we don't know if it's an
			// escaping char or path separator
			part += string(ch)
			started = true
			continue
		}

		if ch == quote {
			if lastRune == backslash {
				// remove the backslash from the part and add the escaped quote instead
				part = part[:len(part)-1]
				part += string(ch)
				started = true
				continue
			}

			if lastRune == quote {
				// revert the last change of the inQuotes state
				// it was an escaping quote
				inQuotes = !inQuotes
				part += string(ch)
				started = true
				continue
			}

			// normal escaping quotes
			inQuotes = !inQuotes
			started = true
			continue
		}

		if unicode.IsSpace(ch) && !inQuotes {
			if !started {
				// separator before the word starts: skip it rather than
				// turning it into a one-space argument
				continue
			}
			parts = append(parts, part)
			part = ""
			started = false
			continue
		}

		part += string(ch)
		started = true
	}

	// A quoted empty word is still a word (CommandLineToArgvW yields "" for
	// input `"`), so the presence of a started word decides, not part's length.
	if started {
		parts = append(parts, part)
	}

	return parts
}
