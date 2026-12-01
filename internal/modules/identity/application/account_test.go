package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// TestUpdateMe (P-3): the account changes its display name; nothing else.
func TestUpdateMe(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	e.verifiedUser(t, "ana@example.com")
	id := e.store.User("ana@example.com").ID()
	p := contract.Principal{UserID: id}
	name := func(s string) application.UpdateMeInput { return application.UpdateMeInput{FullName: &s} }

	var verr *application.ValidationError
	if _, err := e.svc.UpdateMe(ctx, p, application.UpdateMeInput{}); !errors.As(err, &verr) || verr.Fields[0] != (application.FieldError{Field: "fullName", Code: application.CodeRequired}) {
		t.Errorf("no field: %v", err)
	}
	for _, bad := range []string{"", "   ", "Ana\x00", strings.Repeat("a", 121)} {
		if _, err := e.svc.UpdateMe(ctx, p, name(bad)); !errors.As(err, &verr) || verr.Fields[0] != (application.FieldError{Field: "fullName", Code: application.CodeInvalidFullName}) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	before := len(e.store.AuditActions())
	u, err := e.svc.UpdateMe(ctx, p, name("  Ana   María  López "))
	if err != nil || u.FullName() != "Ana María López" || e.store.User("ana@example.com").FullName() != "Ana María López" {
		t.Fatalf("rename: %v %v", u, err)
	}
	if _, err := e.svc.UpdateMe(ctx, p, name("Ana María López")); err != nil { // same name: no new audit
		t.Fatal(err)
	}
	if got := e.store.AuditActions()[before:]; len(got) != 1 || got[0] != application.AuditAccountUpdated+":SUCCESS" {
		t.Errorf("audit = %v", got)
	}
	if _, err := e.svc.UpdateMe(ctx, contract.Principal{UserID: uuid.Must(uuid.NewV7())}, name("Otro")); err == nil {
		t.Error("unknown account")
	}
}
