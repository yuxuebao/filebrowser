package users

import (
	"embed"
	"strings"
	"sync"
)

//go:embed assets
var assets embed.FS

var (
	commonPasswords     map[string]struct{}
	commonPasswordsOnce sync.Once
	commonPasswordsErr  error
)

// loadCommonPasswords lazily loads the embedded common-password list. It is
// called from ValidateAndHashPwd so a broken embed surfaces as a returned
// error at the call site instead of a package-init panic.
func loadCommonPasswords() error {
	commonPasswordsOnce.Do(func() {
		// Password list sourced from:
		// https://github.com/danielmiessler/SecLists/blob/master/Passwords/Common-Credentials/100k-most-used-passwords-NCSC.txt
		data, err := assets.ReadFile("assets/common-passwords.txt")
		if err != nil {
			commonPasswordsErr = err
			return
		}

		passwords := strings.Split(strings.TrimSpace(string(data)), "\n")
		commonPasswords = make(map[string]struct{}, len(passwords))
		for _, password := range passwords {
			commonPasswords[strings.TrimSpace(password)] = struct{}{}
		}
	})
	return commonPasswordsErr
}
