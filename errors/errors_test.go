package fberrors

import (
	"errors"
	"testing"
)

func TestSentinelErrorsAreDistinct(t *testing.T) {
	sentinels := []error{
		ErrEmptyKey, ErrExist, ErrNotExist, ErrEmptyPassword, ErrEasyPassword,
		ErrEmptyUsername, ErrEmptyRequest, ErrScopeIsRelative, ErrInvalidDataType,
		ErrIsDirectory, ErrInvalidOption, ErrInvalidAuthMethod, ErrPermissionDenied,
		ErrInvalidRequestParams, ErrSourceIsParent, ErrRootUserDeletion,
		ErrCurrentPasswordIncorrect, ErrShareRequiresDownload,
	}
	seen := make(map[error]bool, len(sentinels))
	for _, err := range sentinels {
		if err == nil {
			t.Fatal("sentinel error is nil")
		}
		if seen[err] {
			t.Fatalf("duplicate sentinel error: %v", err)
		}
		seen[err] = true
	}
}

func TestErrShortPasswordMessage(t *testing.T) {
	err := ErrShortPassword{MinimumLength: 12}
	want := "password is too short, minimum length is 12"
	if err.Error() != want {
		t.Fatalf("got %q, want %q", err.Error(), want)
	}
	var target ErrShortPassword
	if !errors.As(error(err), &target) {
		t.Fatal("errors.As failed for ErrShortPassword")
	}
}
