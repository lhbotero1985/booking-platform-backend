//go:build integration

package app

import (
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	iddomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// TestAccountDeactivationOnPostgres (ADR-0029, migration 00042): the account's pause and return
// in the users table (status, deactivated_at and their CHECKs), and the professionals' query.
func TestAccountDeactivationOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	store := idpg.NewStore(pool, nil)
	identity := idapp.NewService(idapp.Deps{
		Store: store, Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	userID, _ := activeUser(t, pool, "ACTIVE")
	now := clock.System{}.Now()
	err := store.WithinTx(ctx, func(tx idapp.Tx) error { return tx.DeactivateUser(ctx, userID, now) })
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND status = 'DEACTIVATED' AND deactivated_at IS NOT NULL`, userID); n != 1 {
		t.Fatalf("stored: %d", n)
	}
	if err := store.WithinTx(ctx, func(tx idapp.Tx) error { return tx.DeactivateUser(ctx, userID, now) }); !errors.Is(err, idapp.ErrNotDeactivatable) {
		t.Errorf("deactivate twice: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET deactivated_at = NULL WHERE id = $1`, userID); err == nil {
		t.Error("a DEACTIVATED account without deactivated_at was accepted")
	}
	if u, err := identity.Me(ctx, identitycontract.Principal{UserID: userID}); err != nil || u.Status() != iddomain.UserDeactivated {
		t.Errorf("read back: %v %v", u, err)
	}
	if err := store.WithinTx(ctx, func(tx idapp.Tx) error { return tx.ReopenUser(ctx, userID, now) }); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND status = 'ACTIVE' AND deactivated_at IS NULL`, userID); n != 1 {
		t.Errorf("reopened: %d", n)
	}
	if err := store.WithinTx(ctx, func(tx idapp.Tx) error { return tx.ReopenUser(ctx, userID, now) }); !errors.Is(err, iddomain.ErrUserNotDeactivated) {
		t.Errorf("reopen an active account: %v", err)
	}

	// The professionals' side: every ACTIVE profile of the account, in any business.
	w := newBookingWorld(t)
	var profUser uuid.UUID
	if err := w.pool.QueryRow(ctx, `SELECT user_id FROM professionals WHERE id = $1`, w.pro).Scan(&profUser); err != nil {
		t.Fatal(err)
	}
	if n, err := w.profs.DeactivateProfilesOf(ctx, profUser); err != nil || n != 1 {
		t.Fatalf("deactivate profiles: %d %v", n, err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM professionals WHERE id = $1 AND status = 'INACTIVE'`, w.pro); n != 1 {
		t.Error("the profile is still active")
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_log WHERE action = 'professional.deactivated_by_account' AND resource_id = $1`, w.pro.String()); n != 1 {
		t.Errorf("audit rows = %d", n)
	}
	if n, _ := w.profs.DeactivateProfilesOf(ctx, profUser); n != 0 {
		t.Errorf("repeat: %d", n)
	}
}
