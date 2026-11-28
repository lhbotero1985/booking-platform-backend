//go:build integration

package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	bizpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/postgres"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	notifpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/postgres"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	schedpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/media"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// tenantTables are every table with rows of a business (ADR-0025: the deletion leaves none).
var tenantTables = []string{
	"memberships", "subscriptions", "payments", "professionals", "professional_working_hours", "professional_breaks",
	"professional_absences", "professional_portfolio_images", "professional_notification_preferences",
	"service_categories", "services", "service_professionals", "appointments", "appointment_events",
	"appointment_reviews", "customers", "notification_messages", "appointment_action_tokens",
	"business_whatsapp_limits", "business_creation_keys",
}

// TestPurgeBusinessOnPostgres (ADR-0025): the deletion of a business with data in every module
// (appointments completed and reviewed, notifications, customers, professionals, catalog,
// subscription and payments) in one transaction leaves no row of it, keeps its audit entries,
// removes its images and leaves another business untouched. A failing step rolls everything back.
func TestPurgeBusinessOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newNotifWorld(t)
	ana := w.customer(t)
	a, err := w.sched.Book(ctx, ana, w.in(w.at(9, 0), "purga-postgres-0900"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.sched.Book(ctx, ana, w.in(w.at(10, 0), "purga-postgres-1000")); err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(w.at(9, 5).Sub(w.clk.Now()))
	for _, act := range []schedapp.Action{schedapp.ActionStart, schedapp.ActionComplete} {
		if _, err := w.sched.StaffChange(ctx, w.owner, w.biz, a.ID, act, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := w.sched.SubmitReview(ctx, ana, a.ID, schedapp.ReviewInput{BusinessRating: 5, ProfessionalRating: 5, Comment: "Excelente"}); err != nil {
		t.Fatal(err)
	}
	// Another business that must stay.
	otherOwner, _ := activeUser(t, w.pool, "ACTIVE")
	other, err := w.bizSvc.CreateOwnBusiness(ctx, identitycontract.Principal{UserID: otherOwner}, bizapp.BusinessInput{
		Types: []string{"spa"}, Name: "Spa Que Queda", ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 9",
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := func(biz uuid.UUID) map[string]int {
		out := map[string]int{}
		for _, table := range tenantTables {
			out[table] = count(t, w.pool, `SELECT count(*) FROM `+table+` WHERE business_id = $1`, biz)
		}
		out["businesses"] = count(t, w.pool, `SELECT count(*) FROM businesses WHERE id = $1`, biz)
		return out
	}
	before := rows(w.biz)
	for _, table := range []string{"appointments", "appointment_events", "appointment_reviews", "customers", "notification_messages", "professionals", "services", "memberships", "subscriptions"} {
		if before[table] == 0 {
			t.Fatalf("the business must have %s before the deletion: %v", table, before)
		}
	}
	otherBefore := rows(other.ID())
	auditBefore := count(t, w.pool, `SELECT count(*) FROM audit_log WHERE business_id = $1`, w.biz)

	dir := t.TempDir()
	files, err := media.NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	logo := filepath.Join(dir, media.FolderLogos, w.biz.String(), "x.jpg")
	otherLogo := filepath.Join(dir, media.FolderLogos, other.ID().String(), "y.jpg")
	for _, f := range []string{logo, otherLogo} {
		if err := os.MkdirAll(filepath.Dir(f), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("img"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	steps := []interface {
		PurgeBusiness(ctx context.Context, businessID uuid.UUID) error
	}{notifpg.NewStore(w.pool, nil), schedpg.NewStore(w.pool), idpg.NewStore(w.pool, nil), bizpg.NewStore(w.pool)}
	purge := func(p businessPurger, id uuid.UUID) error {
		return db.WithTx(ctx, w.pool, func(tx pgx.Tx) error { return p.PurgeBusiness(db.ContextWithTx(ctx, tx), id) })
	}

	// A step that fails after the others ran: nothing is deleted.
	failing := businessPurger{steps: append(append([]interface {
		PurgeBusiness(ctx context.Context, businessID uuid.UUID) error
	}{}, steps...), failStep{}), files: files}
	if err := purge(failing, w.biz); err == nil {
		t.Fatal("the failing step must fail the deletion")
	}
	if got := rows(w.biz); got["appointments"] != before["appointments"] || got["businesses"] != 1 {
		t.Fatalf("a failed deletion must roll back: %v", got)
	}

	p := businessPurger{steps: steps, files: files}
	if err := purge(p, w.biz); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if err := p.DeleteFiles(ctx, w.biz); err != nil {
		t.Fatal(err)
	}
	for table, n := range rows(w.biz) {
		if n != 0 {
			t.Errorf("%s keeps %d rows of the deleted business", table, n)
		}
	}
	if got := rows(other.ID()); len(got) != len(otherBefore) || got["businesses"] != 1 || got["subscriptions"] != 1 || got["memberships"] != 1 {
		t.Errorf("the other business changed: %v", got)
	}
	if n := count(t, w.pool, `SELECT count(*) FROM audit_log WHERE business_id = $1`, w.biz); n != auditBefore {
		t.Errorf("audit entries = %d, want %d (they stay)", n, auditBefore)
	}
	if _, err := os.Stat(logo); !os.IsNotExist(err) {
		t.Error("the images of the deleted business must be removed")
	}
	if _, err := os.Stat(otherLogo); err != nil {
		t.Error("the images of another business must stay")
	}
	// The accounts stay (a customer or an owner may use other businesses).
	if n := count(t, w.pool, `SELECT count(*) FROM users WHERE id = ANY($1)`, []uuid.UUID{w.owner.UserID, ana.UserID}); n != 2 {
		t.Errorf("accounts = %d, want 2", n)
	}
}

type failStep struct{}

func (failStep) PurgeBusiness(context.Context, uuid.UUID) error { return context.DeadlineExceeded }
