package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/media"
)

// TestPhoto (M2): the professional sets its own photo and the OWNER anyone's; another
// professional cannot (before the upload is read); replacing deletes the old file; removing
// deletes the file.
func TestPhoto(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	dir := t.TempDir()
	store, err := media.NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	juan, _ := e.svc.Create(ctx, e.owner, e.biz, application.CreateInput{Email: "barbero@example.com", DisplayName: "Juan"})
	ana, _ := e.svc.Create(ctx, e.owner, e.biz, application.CreateInput{Email: "ana@example.com", DisplayName: "Ana"})
	barber := e.principal("barbero@example.com")

	if _, err := e.svc.SetPhoto(ctx, barber, e.biz, juan.ID, photo(t, 10, "")); !errors.Is(err, application.ErrMediaUnavailable) {
		t.Errorf("without a store: %v", err)
	}
	e.svc.SetMedia(store)
	v, err := e.svc.SetPhoto(ctx, barber, e.biz, juan.ID, photo(t, 1200, ""))
	if err != nil || !strings.HasPrefix(v.PhotoKey, "photos/"+e.biz.String()+"/") || files(t, dir) != 1 {
		t.Fatalf("own photo: %+v %v", v, err)
	}
	read := false
	spy := media.Upload{Read: func() ([]byte, error) { read = true; return nil, nil }, Field: func(string) string { return "" }}
	if _, err := e.svc.SetPhoto(ctx, barber, e.biz, ana.ID, spy); !errors.Is(err, authz.ErrForbidden) || read {
		t.Errorf("barber on Ana's: %v (upload read: %v)", err, read)
	}
	if _, err := e.svc.SetPhoto(ctx, barber, e.biz, juan.ID, media.Bytes([]byte("no es una imagen"), nil)); err == nil || files(t, dir) != 1 {
		t.Errorf("not an image: %v", err)
	}
	// The OWNER replaces it: one file, the new one.
	first := v.PhotoKey
	if v, err = e.svc.SetPhoto(ctx, e.owner, e.biz, juan.ID, photo(t, 50, "")); err != nil || v.PhotoKey == first || files(t, dir) != 1 {
		t.Fatalf("owner replaces: %+v %v (%d files)", v, err, files(t, dir))
	}
	if v, err = e.svc.RemovePhoto(ctx, barber, e.biz, juan.ID); err != nil || v.PhotoKey != "" || files(t, dir) != 0 {
		t.Fatalf("remove: %+v %v", v, err)
	}
	if _, err := e.svc.RemovePhoto(ctx, barber, e.biz, juan.ID); err != nil {
		t.Errorf("removing a missing photo: %v", err)
	}
	if _, err := e.svc.RemovePhoto(ctx, barber, e.biz, ana.ID); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("barber removes Ana's: %v", err)
	}
	actions := e.store.AuditActions()
	if n := strings.Count(strings.Join(actions, ","), application.AuditPhotoUpdated); n != 2 {
		t.Errorf("photo audits = %d (%v)", n, actions)
	}
}

// TestRosterPhoto (P-17): the roster the appointments use carries the photo of a bookable
// professional only, as the catalog shows it; without a photo, inactive or no longer a member it
// is "".
func TestRosterPhoto(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.svc.SetMedia(mustLocal(t))
	juan, _ := e.svc.Create(ctx, e.owner, e.biz, application.CreateInput{Email: "barbero@example.com", DisplayName: "Juan"})
	ana, _ := e.svc.Create(ctx, e.owner, e.biz, application.CreateInput{Email: "ana@example.com", DisplayName: "Ana"})
	otro, _ := e.svc.Create(ctx, e.owner, e.biz, application.CreateInput{Email: "otro@example.com", DisplayName: "Otro"})
	photos := map[uuid.UUID]string{}
	for _, id := range []uuid.UUID{juan.ID, otro.ID} {
		v, err := e.svc.SetPhoto(ctx, e.owner, e.biz, id, photo(t, 20, ""))
		if err != nil {
			t.Fatal(err)
		}
		photos[id] = v.PhotoKey
	}
	roster := func() map[uuid.UUID]string {
		t.Helper()
		list, err := e.svc.Roster(ctx, e.biz)
		if err != nil {
			t.Fatal(err)
		}
		out := map[uuid.UUID]string{}
		for _, r := range list {
			out[r.ID] = r.PhotoKey
		}
		return out
	}
	if got := roster(); got[juan.ID] != photos[juan.ID] || got[otro.ID] != photos[otro.ID] || got[ana.ID] != "" {
		t.Errorf("roster photos = %v, want %v", got, photos)
	}
	if _, err := e.svc.Update(ctx, e.owner, e.biz, juan.ID, application.UpdateInput{Status: ptr("INACTIVE")}); err != nil {
		t.Fatal(err)
	}
	e.identity.Remove(e.biz, e.users["otro@example.com"])
	if got := roster(); got[juan.ID] != "" || got[otro.ID] != "" || len(got) != 3 {
		t.Errorf("not bookable: %v", got)
	}
}

func mustLocal(t *testing.T) media.Store {
	t.Helper()
	s, err := media.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}
