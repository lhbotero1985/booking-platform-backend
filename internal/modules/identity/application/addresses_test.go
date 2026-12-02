package application_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
)

func strp(s string) *string { return &s }
func fp(f float64) *float64 { return &f }
func home() application.AddressInput {
	return application.AddressInput{Kind: strp("HOME"), Line: strp("Calle 170 # 8-50, Bogotá"), Latitude: fp(4.7546), Longitude: fp(-74.0447), PlaceID: strp("ChIJ-home")}
}

func fieldCodes(t *testing.T, err error) map[string]string {
	t.Helper()
	var verr *application.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v, want a ValidationError", err)
	}
	out := map[string]string{}
	for _, f := range verr.Fields {
		out[f.Field] = f.Code
	}
	return out
}

// TestAddresses (ADR-0030): up to 10 per account, one HOME and one WORK, the first one is the
// default, another account's address does not exist for the caller, and the audit carries no
// address content.
func TestAddresses(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	e.svc.SetAddresses(e.store)
	e.verifiedUser(t, "ana@example.com")
	e.verifiedUser(t, "bob@example.com")
	ana := contract.Principal{UserID: e.store.User("ana@example.com").ID()}
	bob := contract.Principal{UserID: e.store.User("bob@example.com").ID()}

	if list, err := e.svc.Addresses(ctx, ana); err != nil || len(list) != 0 {
		t.Fatalf("no addresses yet: %v %v", list, err)
	}
	h, err := e.svc.CreateAddress(ctx, ana, home())
	if err != nil || !h.IsDefault || h.Kind != domain.AddressHome || h.PlaceID != "ChIJ-home" {
		t.Fatalf("first address: %+v %v", h, err)
	}
	// A label on HOME is dropped; OTHER needs one.
	w, err := e.svc.CreateAddress(ctx, ana, application.AddressInput{Kind: strp("work"), Label: strp("Oficina"), Line: strp(" Av. 19 # 100 "), Details: strp("Piso 3"), Latitude: fp(4.68), Longitude: fp(-74.05)})
	if err != nil || w.IsDefault || w.Label != "" || w.Line != "Av. 19 # 100" || w.Details != "Piso 3" {
		t.Fatalf("work: %+v %v", w, err)
	}
	if _, err := e.svc.CreateAddress(ctx, ana, home()); !errors.Is(err, application.ErrAddressKindTaken) {
		t.Errorf("second HOME: %v", err)
	}
	codes := fieldCodes(t, func() error {
		_, err := e.svc.CreateAddress(ctx, ana, application.AddressInput{Kind: strp("OTHER"), Line: strp("x"), Latitude: fp(4), Longitude: fp(-74)})
		return err
	}())
	if codes["label"] != application.CodeInvalidLabel {
		t.Errorf("OTHER without a label: %v", codes)
	}
	codes = fieldCodes(t, func() error {
		_, err := e.svc.CreateAddress(ctx, ana, application.AddressInput{})
		return err
	}())
	if want := map[string]string{"kind": application.CodeRequired, "addressLine": application.CodeRequired, "coordinates": application.CodeRequired}; fmt.Sprint(codes) != fmt.Sprint(want) {
		t.Errorf("empty: %v, want %v", codes, want)
	}
	// P-23: a missing field and an invalid one in the same response.
	codes = fieldCodes(t, func() error {
		_, err := e.svc.CreateAddress(ctx, ana, application.AddressInput{Line: strp(strings.Repeat("a", 201)), Latitude: fp(4), Longitude: fp(-74)})
		return err
	}())
	if want := map[string]string{"kind": application.CodeRequired, "addressLine": application.CodeInvalidAddressLine}; fmt.Sprint(codes) != fmt.Sprint(want) {
		t.Errorf("missing kind and long line: %v, want %v", codes, want)
	}
	codes = fieldCodes(t, func() error {
		_, err := e.svc.CreateAddress(ctx, ana, application.AddressInput{Kind: strp("CASA"), Line: strp(strings.Repeat("a", 201)),
			Details: strp("a\nb"), Latitude: fp(91), Longitude: fp(0), PlaceID: strp("con espacio")})
		return err
	}())
	// P-23: an unknown kind no longer hides the other invalid fields.
	if want := map[string]string{"kind": application.CodeInvalidKind, "addressLine": application.CodeInvalidAddressLine, "details": application.CodeInvalidDetails,
		"coordinates": application.CodeInvalidCoordinates, "placeId": application.CodeInvalidPlaceID}; fmt.Sprint(codes) != fmt.Sprint(want) {
		t.Errorf("unknown kind: %v, want %v", codes, want)
	}
	codes = fieldCodes(t, func() error {
		_, err := e.svc.CreateAddress(ctx, ana, application.AddressInput{Kind: strp("OTHER"), Label: strp(strings.Repeat("l", 41)), Line: strp(strings.Repeat("a", 201)),
			Details: strp("a\nb"), Latitude: fp(91), Longitude: fp(0), PlaceID: strp("con espacio")})
		return err
	}())
	want := map[string]string{"label": application.CodeInvalidLabel, "addressLine": application.CodeInvalidAddressLine, "details": application.CodeInvalidDetails,
		"coordinates": application.CodeInvalidCoordinates, "placeId": application.CodeInvalidPlaceID}
	if fmt.Sprint(codes) != fmt.Sprint(want) {
		t.Errorf("invalid fields = %v, want %v", codes, want)
	}

	// Up to 10: 8 OTHER more fit, the 11th does not.
	var others []domain.Address
	for i := range 8 {
		a, err := e.svc.CreateAddress(ctx, ana, application.AddressInput{Kind: strp("OTHER"), Label: strp(fmt.Sprintf("Lugar %d", i)), Line: strp("Calle"), Latitude: fp(4), Longitude: fp(-74)})
		if err != nil {
			t.Fatalf("other %d: %v", i, err)
		}
		others = append(others, a)
	}
	if _, err := e.svc.CreateAddress(ctx, ana, application.AddressInput{Kind: strp("OTHER"), Label: strp("Once"), Line: strp("Calle"), Latitude: fp(4), Longitude: fp(-74)}); !errors.Is(err, application.ErrAddressLimit) {
		t.Errorf("11th: %v", err)
	}

	// Another account sees none of them and cannot touch them.
	if list, _ := e.svc.Addresses(ctx, bob); len(list) != 0 {
		t.Errorf("bob sees %d addresses", len(list))
	}
	if _, err := e.svc.UpdateAddress(ctx, bob, h.ID, application.AddressInput{Line: strp("mía")}); !errors.Is(err, application.ErrNotFound) {
		t.Errorf("bob updates ana's: %v", err)
	}
	if err := e.svc.DeleteAddress(ctx, bob, h.ID); !errors.Is(err, application.ErrNotFound) {
		t.Errorf("bob deletes ana's: %v", err)
	}
	if _, err := e.svc.SetDefaultAddress(ctx, bob, h.ID); !errors.Is(err, application.ErrNotFound) {
		t.Errorf("bob sets ana's default: %v", err)
	}

	// Changing the kind: WORK → HOME collides; WORK → OTHER needs a label.
	if _, err := e.svc.UpdateAddress(ctx, ana, w.ID, application.AddressInput{Kind: strp("HOME")}); !errors.Is(err, application.ErrAddressKindTaken) {
		t.Errorf("WORK to HOME: %v", err)
	}
	if codes := fieldCodes(t, func() error {
		_, err := e.svc.UpdateAddress(ctx, ana, w.ID, application.AddressInput{Kind: strp("OTHER")})
		return err
	}()); codes["label"] != application.CodeInvalidLabel {
		t.Errorf("WORK to OTHER without a label: %v", codes)
	}
	if u, err := e.svc.UpdateAddress(ctx, ana, w.ID, application.AddressInput{Details: strp(""), PlaceID: strp("ChIJ-work")}); err != nil || u.Details != "" || u.PlaceID != "ChIJ-work" || u.Line != "Av. 19 # 100" {
		t.Errorf("partial update: %+v %v", u, err)
	}

	// The default moves; deleting it promotes the oldest left.
	if d, err := e.svc.SetDefaultAddress(ctx, ana, others[3].ID); err != nil || !d.IsDefault {
		t.Fatalf("set default: %+v %v", d, err)
	}
	list, _ := e.svc.Addresses(ctx, ana)
	if list[0].ID != others[3].ID || countDefaults(list) != 1 {
		t.Errorf("after set default: first %v, %d defaults", list[0].ID, countDefaults(list))
	}
	if err := e.svc.DeleteAddress(ctx, ana, others[3].ID); err != nil {
		t.Fatal(err)
	}
	list, _ = e.svc.Addresses(ctx, ana)
	if len(list) != 9 || list[0].ID != h.ID || countDefaults(list) != 1 {
		t.Errorf("after deleting the default: %d left, first %v (want the HOME, the oldest)", len(list), list[0].ID)
	}
	if err := e.svc.DeleteAddress(ctx, ana, others[3].ID); !errors.Is(err, application.ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
	if err := e.svc.DeleteAddress(ctx, ana, uuid.Must(uuid.NewV7())); !errors.Is(err, application.ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}

	// Audited without the address.
	var n int
	for _, a := range e.store.Audit {
		if strings.HasPrefix(a.Action, "address.") {
			n++
			for k, v := range a.Metadata {
				if strings.Contains(v, "Calle") || strings.Contains(v, "ChIJ") || k == "address" {
					t.Errorf("audit %s carries address data: %v", a.Action, a.Metadata)
				}
			}
		}
	}
	if n != 13 { // 10 created, 1 updated, 1 default changed, 1 deleted (the promotion is part of the deletion)
		t.Errorf("address audits = %d", n)
	}
}

// TestAddressesUnavailable: a service built without the store refuses instead of panicking.
func TestAddressesUnavailable(t *testing.T) {
	e := newEnv()
	if _, err := e.svc.Addresses(context.Background(), contract.Principal{UserID: uuid.Must(uuid.NewV7())}); !errors.Is(err, application.ErrAddressesUnavailable) {
		t.Errorf("err = %v", err)
	}
}

func countDefaults(list []domain.Address) int {
	n := 0
	for _, a := range list {
		if a.IsDefault {
			n++
		}
	}
	return n
}
