//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	bizpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/postgres"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	notifpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/postgres"
	profpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/infrastructure/postgres"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	schedpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/postgres"
	waitpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/media"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestAccountDeletionOnPostgres (ADR-0029, T3): 30 days after the request, a customer, a
// professional and an owner are anonymized in every module in one transaction: nothing of the
// person remains, the business keeps its history, the business the owner had alone is deleted,
// another customer is untouched, and an account that came back is not touched.
func TestAccountDeletionOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newNotifWorld(t)
	ana, bob := w.customer(t), w.customer(t)
	a, err := w.sched.Book(ctx, ana, w.in(w.at(9, 0), "borrar-ana-00900"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.sched.Book(ctx, bob, w.in(w.at(10, 0), "borrar-bob-01000")); err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(w.at(9, 5).Sub(w.clk.Now()))
	for _, act := range []schedapp.Action{schedapp.ActionStart, schedapp.ActionComplete} {
		if _, err := w.sched.StaffChange(ctx, w.owner, w.biz, a.ID, act, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := w.sched.SubmitReview(ctx, ana, a.ID, schedapp.ReviewInput{BusinessRating: 5, ProfessionalRating: 4, Comment: "Excelente"}); err != nil {
		t.Fatal(err)
	}
	store := idpg.NewStore(w.pool, nil)
	w.identity.SetAddresses(store)
	s := func(v string) *string { return &v }
	f := func(v float64) *float64 { return &v }
	if _, err := w.identity.CreateAddress(ctx, ana, idapp.AddressInput{Kind: s("HOME"), Line: s("Calle de Ana"), Latitude: f(3.45), Longitude: f(-76.53)}); err != nil {
		t.Fatal(err)
	}
	// The barber has a photo; the owner of another business has it alone.
	if _, err := w.pool.Exec(ctx, `UPDATE professionals SET photo_key = 'photos/' || business_id || '/01a2b3c4-0000-7000-8000-000000000001.jpg' WHERE id = $1`, w.pro); err != nil {
		t.Fatal(err)
	}
	soloID, _ := activeUser(t, w.pool, "ACTIVE")
	solo, err := w.bizSvc.CreateOwnBusiness(ctx, identitycontract.Principal{UserID: soloID}, bizapp.BusinessInput{
		Types: []string{"spa"}, Name: "Spa Que Se Va", ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 9"})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM notification_messages m JOIN appointments a ON a.id = m.appointment_id WHERE a.customer_user_id = $1 AND m.recipient_role = 'CUSTOMER'`, ana.UserID); n == 0 {
		t.Fatal("ana must have messages before the deletion")
	}

	// The wiring of the worker.
	files, err := media.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	subs := NewSubscriptionsService(w.pool, w.identity)
	subs.SetPurger(businessPurger{steps: []interface {
		PurgeBusiness(ctx context.Context, businessID uuid.UUID) error
	}{notifpg.NewStore(w.pool, nil), schedpg.NewStore(w.pool), idpg.NewStore(w.pool, nil), bizpg.NewStore(w.pool)}, files: files})
	w.identity.SetAccountPurger(accountPurger{pool: w.pool, identity: store, notif: notifpg.NewStore(w.pool, nil),
		scheduling: schedpg.NewStore(w.pool), profs: profpg.NewStore(w.pool), businesses: bizpg.NewStore(w.pool), waitlist: waitpg.NewStore(w.pool, nil), files: files, owned: subs,
		logger: slog.New(slog.NewTextHandler(io.Discard, nil))})

	// Ana, the barber and the solo owner asked 31 days ago; Bob asked yesterday.
	barberID := w.barber.UserID
	for _, id := range []uuid.UUID{ana.UserID, barberID, soloID} {
		if _, err := w.pool.Exec(ctx, `UPDATE users SET status = 'PENDING_DELETION', deletion_requested_at = now() - interval '31 days' WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.pool.Exec(ctx, `UPDATE users SET status = 'PENDING_DELETION', deletion_requested_at = now() - interval '1 day' WHERE id = $1`, bob.UserID); err != nil {
		t.Fatal(err)
	}
	if err := w.identity.PurgeDueAccounts(ctx); err != nil {
		t.Fatal(err)
	}

	check := func(what string, n, want int) {
		t.Helper()
		if n != want {
			t.Errorf("%s = %d, want %d", what, n, want)
		}
	}
	// Ana: nothing identifies her any more.
	check("ana anonymized", count(t, w.pool, `SELECT count(*) FROM users WHERE id = $1 AND status = 'DELETED' AND full_name = 'Cuenta eliminada'
		AND email LIKE 'deleted-%@deleted.invalid' AND phone IS NULL AND deletion_requested_at IS NULL`, ana.UserID), 1)
	check("ana's addresses", count(t, w.pool, `SELECT count(*) FROM customer_addresses WHERE user_id = $1`, ana.UserID), 0)
	check("ana's customer records", count(t, w.pool, `SELECT count(*) FROM customers WHERE user_id = $1`, ana.UserID), 0)
	check("ana's appointments linked", count(t, w.pool, `SELECT count(*) FROM appointments WHERE customer_user_id = $1`, ana.UserID), 0)
	check("ana's appointment kept, without her", count(t, w.pool, `SELECT count(*) FROM appointments WHERE id = $1 AND customer_name = 'Cliente eliminado'
		AND customer_phone LIKE '+999%' AND status = 'COMPLETED'`, a.ID), 1)
	check("an anonymous customer record", count(t, w.pool, `SELECT count(*) FROM customers WHERE business_id = $1 AND full_name = 'Cliente eliminado'
		AND phone LIKE '+999%' AND email IS NULL`, w.biz), 1)
	check("her review, anonymous with its rating", count(t, w.pool, `SELECT count(*) FROM appointment_reviews WHERE appointment_id = $1
		AND author_name = 'Cliente de Booka' AND professional_rating = 4`, a.ID), 1)
	check("messages to ana", count(t, w.pool, `SELECT count(*) FROM notification_messages WHERE appointment_id = $1 AND recipient_role = 'CUSTOMER'`, a.ID), 0)
	// The barber: his profile stays for the history, without him.
	check("the barber's profile", count(t, w.pool, `SELECT count(*) FROM professionals WHERE id = $1 AND display_name = 'Profesional anterior'
		AND photo_key IS NULL AND bio = '' AND status = 'INACTIVE'`, w.pro), 1)
	check("his schedule", count(t, w.pool, `SELECT count(*) FROM professional_working_hours WHERE professional_id = $1`, w.pro), 0)
	check("his memberships", count(t, w.pool, `SELECT count(*) FROM memberships WHERE user_id = $1 AND status = 'ACTIVE'`, barberID), 0)
	// The solo owner: the business is gone, the other one stays.
	check("the solo owner's business", count(t, w.pool, `SELECT count(*) FROM businesses WHERE id = $1`, solo.ID()), 0)
	check("the other business", count(t, w.pool, `SELECT count(*) FROM businesses WHERE id = $1`, w.biz), 1)
	check("account.deleted audits", count(t, w.pool, `SELECT count(*) FROM audit_log WHERE action = 'account.deleted'`), 3)
	// Bob: within his 30 days, untouched.
	check("bob untouched", count(t, w.pool, `SELECT count(*) FROM users WHERE id = $1 AND status = 'PENDING_DELETION' AND full_name <> 'Cuenta eliminada'`, bob.UserID), 1)
	check("bob's appointment", count(t, w.pool, `SELECT count(*) FROM appointments WHERE customer_user_id = $1`, bob.UserID), 1)
	// A second run finds nothing more to do.
	if err := w.identity.PurgeDueAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	check("account.deleted audits after a second run", count(t, w.pool, `SELECT count(*) FROM audit_log WHERE action = 'account.deleted'`), 3)
}

// TestInactiveAccountsOnPostgres (ADR-0029, T4): the accounts deactivated for 24 months start
// their 30 days (PENDING_DELETION, warned); the recent ones stay deactivated.
func TestInactiveAccountsOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newBookingWorld(t)
	old, _ := activeUser(t, w.pool, "ACTIVE")
	recent, _ := activeUser(t, w.pool, "ACTIVE")
	for id, ago := range map[uuid.UUID]string{old: "25 months", recent: "1 month"} {
		if _, err := w.pool.Exec(ctx, `UPDATE users SET status = 'DEACTIVATED', deactivated_at = now() - $2::interval WHERE id = $1`, id, ago); err != nil {
			t.Fatal(err)
		}
	}
	// The worker's identity service enqueues the warning emails.
	inserter, err := jobs.NewInsertClient(w.pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(w.pool, inserter), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err := identity.PurgeDueAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM river_job WHERE kind = 'identity.send_account_notice' AND args->>'user_id' = $1`, old.String()); n != 1 {
		t.Errorf("warning email jobs: %d", n)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM users WHERE id = $1 AND status = 'PENDING_DELETION' AND deactivated_at IS NULL
		AND deletion_requested_at > now() - interval '1 minute'`, old); n != 1 {
		t.Errorf("the old one: %d", n)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM users WHERE id = $1 AND status = 'DEACTIVATED'`, recent); n != 1 {
		t.Errorf("the recent one: %d", n)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_log WHERE action = 'account.deletion_scheduled' AND resource_id = $1`, old.String()); n != 1 {
		t.Errorf("audit: %d", n)
	}
}
