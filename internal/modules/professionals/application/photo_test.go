package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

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
