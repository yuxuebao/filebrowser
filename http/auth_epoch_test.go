package fbhttp

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/storage"
	"github.com/filebrowser/filebrowser/v2/storage/bolt"
	"github.com/filebrowser/filebrowser/v2/users"
)

var epochTestKey = []byte("epoch-test-signing-key")

func epochTestStorage(t *testing.T) *storage.Storage {
	t.Helper()

	db, err := bolt.Open(filepath.Join(t.TempDir(), "db"), 0600)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	st, err := bolt.NewStorage(db)
	if err != nil {
		t.Fatalf("failed to get storage: %v", err)
	}

	pwd, err := users.ValidateAndHashPwd("pw12345678", 1)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}
	if err := st.Users.Save(&users.User{Username: "u", Password: pwd, Perm: users.Permissions{Admin: true}}); err != nil {
		t.Fatalf("failed to save user: %v", err)
	}
	if err := st.Settings.Save(&settings.Settings{Key: epochTestKey, AuthMethod: auth.MethodJSONAuth}); err != nil {
		t.Fatalf("failed to save settings: %v", err)
	}
	return st
}

func signEpochToken(t *testing.T, epoch uint64) string {
	t.Helper()
	claims := &authToken{
		User:  userInfo{ID: 1, Username: "u", Perm: users.Permissions{Admin: true}},
		Epoch: epoch,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			Issuer:    "File Browser",
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(epochTestKey)
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}
	return signed
}

func epochProtectedStatus(t *testing.T, st *storage.Storage, token string) int {
	t.Helper()
	protected := withUser(func(w http.ResponseWriter, _ *http.Request, _ *data) (int, error) {
		_, err := w.Write([]byte("protected"))
		return 0, err
	})
	req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	req.Header.Set("X-Auth", token)
	rec := httptest.NewRecorder()
	handle(protected, "", st, &settings.Server{}).ServeHTTP(rec, req)
	return rec.Code
}

func TestTokenWithWrongIssuerIsRejected(t *testing.T) {
	st := epochTestStorage(t)
	claims := &authToken{
		User:  userInfo{ID: 1, Username: "u", Perm: users.Permissions{Admin: true}},
		Epoch: 0,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "different issuer",
			IssuedAt:  jwt.NewNumericDate(time.Now().Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(epochTestKey)
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}
	if code := epochProtectedStatus(t, st, signed); code != http.StatusUnauthorized {
		t.Fatalf("token with wrong issuer: got %d, want %d", code, http.StatusUnauthorized)
	}
}

func TestRejectedTokenDoesNotAdvertiseRenewal(t *testing.T) {
	st := epochTestStorage(t)
	if err := st.Users.BumpTokenEpoch(1); err != nil {
		t.Fatalf("failed to bump epoch: %v", err)
	}

	protected := withUser(func(w http.ResponseWriter, _ *http.Request, _ *data) (int, error) {
		_, err := w.Write([]byte("protected"))
		return 0, err
	})
	req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	req.Header.Set("X-Auth", signEpochToken(t, 0))
	rec := httptest.NewRecorder()
	handle(protected, "", st, &settings.Server{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("stale token status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if got := rec.Header().Get("X-Renew-Token"); got != "" {
		t.Errorf("rejected token advertised renewal: X-Renew-Token=%q", got)
	}
}

func TestTokenEpochRevokesOldTokens(t *testing.T) {
	st := epochTestStorage(t)
	old := signEpochToken(t, 0)
	if code := epochProtectedStatus(t, st, old); code != http.StatusOK {
		t.Fatalf("token at current epoch = %d, want 200", code)
	}

	if err := st.Users.BumpTokenEpoch(1); err != nil {
		t.Fatalf("failed to bump epoch: %v", err)
	}
	if code := epochProtectedStatus(t, st, old); code != http.StatusUnauthorized {
		t.Errorf("VULNERABLE: stale token after epoch bump = %d, want 401", code)
	}
	if code := epochProtectedStatus(t, st, signEpochToken(t, 1)); code != http.StatusOK {
		t.Errorf("token at new epoch = %d, want 200", code)
	}
}

func TestPasswordChangeBumpsEpochAndFullUpdatePreservesIt(t *testing.T) {
	st := epochTestStorage(t)
	old := signEpochToken(t, 0)

	u, err := st.Users.Get("", false, uint(1))
	if err != nil {
		t.Fatalf("failed to get user: %v", err)
	}
	u.Password, err = users.ValidateAndHashPwd("newpassword123", 1)
	if err != nil {
		t.Fatalf("failed to hash new password: %v", err)
	}
	if err := st.Users.Update(u, "Password"); err != nil {
		t.Fatalf("failed to update password: %v", err)
	}

	u, err = st.Users.Get("", false, uint(1))
	if err != nil {
		t.Fatalf("failed to re-read user: %v", err)
	}
	if u.TokenEpoch != 1 {
		t.Fatalf("TokenEpoch after password change = %d, want 1", u.TokenEpoch)
	}
	if code := epochProtectedStatus(t, st, old); code != http.StatusUnauthorized {
		t.Errorf("VULNERABLE: pre-change token = %d, want 401", code)
	}

	// A full user save (as sent by the settings UI) must not reset the epoch.
	full := &users.User{ID: 1, Username: "u", Password: u.Password, Locale: "en"}
	if err := st.Users.Update(full); err != nil {
		t.Fatalf("failed full update: %v", err)
	}
	u, err = st.Users.Get("", false, uint(1))
	if err != nil {
		t.Fatalf("failed to re-read user after full update: %v", err)
	}
	if u.TokenEpoch != 1 {
		t.Errorf("TokenEpoch after full update = %d, want 1", u.TokenEpoch)
	}
}

func TestClientCannotSetTokenEpoch(t *testing.T) {
	st := epochTestStorage(t)
	err := st.Users.Update(&users.User{ID: 1}, "TokenEpoch")
	if err == nil {
		t.Fatal("VULNERABLE: client-supplied TokenEpoch field was accepted")
	}
}

func TestRevokeEndpointInvalidatesToken(t *testing.T) {
	st := epochTestStorage(t)
	old := signEpochToken(t, 0)

	req := httptest.NewRequest(http.MethodPost, "/api/users/1/revoke", strings.NewReader(`{"current_password":"pw12345678"}`))
	req.Header.Set("X-Auth", old)
	req.SetPathValue("id", "1")
	rec := httptest.NewRecorder()
	handle(userRevokeHandler, "", st, &settings.Server{Root: t.TempDir()}).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke endpoint = %d, body=%q, want 200", rec.Code, rec.Body.String())
	}
	if code := epochProtectedStatus(t, st, old); code != http.StatusUnauthorized {
		t.Errorf("VULNERABLE: token after revoke = %d, want 401", code)
	}
}
