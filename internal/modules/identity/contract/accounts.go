package contract

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Accounts reads what other modules may know about an account to write to it (T7.6: the
// appointment emails of a professional or a customer with an account).
type Accounts interface {
	// AccountEmail returns the email of an account that can sign in, or "" when the account does
	// not exist or is disabled. No authorization (background jobs).
	AccountEmail(ctx context.Context, userID uuid.UUID) (string, error)
}

// Passwords confirms the password of the signed-in account before a sensitive change of another
// module (ADR-0029: inactivating a business; deactivating or deleting the account).
type Passwords interface {
	// ConfirmPassword returns ErrWrongPassword when the password does not match, and a
	// *ThrottledError after repeated failures (the backoff of changing the password).
	ConfirmPassword(ctx context.Context, p Principal, password string) error
}

// ErrWrongPassword means the password given to confirm a change does not match.
var ErrWrongPassword = errors.New("identity: wrong password")

// ThrottledError means too many wrong passwords; retry after RetryAfter.
type ThrottledError struct{ RetryAfter time.Duration }

func (e *ThrottledError) Error() string {
	return fmt.Sprintf("identity: too many attempts (retry after %s)", e.RetryAfter)
}
