package gateway_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/gateway"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/evolution"
)

// fakeEvolution answers like Evolution: fetchInstances gives the saved state, connectionState
// the live one, and a deleted name stays in use for a few create attempts.
type fakeEvolution struct {
	mu          sync.Mutex
	saved, live map[string]string
	busyCreates int // creates answered "already in use" after a delete
	calls       []string
}

func (f *fakeEvolution) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, _ = io.Copy(io.Discard, r.Body)
	path := r.URL.Path
	f.calls = append(f.calls, r.Method+" "+path)
	name := path[strings.LastIndex(path, "/")+1:]
	switch {
	case strings.HasPrefix(path, "/instance/fetchInstances"):
		name = r.URL.Query().Get("instanceName")
		st, ok := f.saved[name]
		if !ok {
			_, _ = io.WriteString(w, `[]`)
			return
		}
		_, _ = io.WriteString(w, `[{"name":"`+name+`","connectionStatus":"`+st+`","ownerJid":"573009998877@s.whatsapp.net"}]`) //nolint:gosec // G705: test server answering JSON with the test's own instance names
	case strings.HasPrefix(path, "/instance/connectionState/"):
		st, ok := f.live[name]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.WriteString(w, `{"instance":{"instanceName":"`+name+`","state":"`+st+`"}}`) //nolint:gosec // G705: test server answering JSON with the test's own instance names
	case strings.HasPrefix(path, "/instance/delete/"):
		delete(f.saved, name)
		delete(f.live, name)
		_, _ = io.WriteString(w, `{}`)
	case path == "/instance/create":
		if f.busyCreates > 0 {
			f.busyCreates--
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `{"response":{"message":["This name is already in use."]}}`)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{}`)
	default:
		w.WriteHeader(http.StatusTeapot)
	}
}

func newGateway(t *testing.T, f *fakeEvolution) *gateway.Gateway {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return gateway.New(evolution.New(evolution.Config{BaseURL: srv.URL, APIKey: "k"}), gateway.Config{})
}

func TestFetchInstanceUsesTheLiveState(t *testing.T) {
	ctx := context.Background()
	f := &fakeEvolution{
		saved: map[string]string{"biz-stuck": "connecting", "biz-open": "open", "biz-closed": "open"},
		live:  map[string]string{"biz-stuck": "close", "biz-open": "open", "biz-closed": "close"},
	}
	g := newGateway(t, f)
	for name, want := range map[string]application.GatewayInstance{
		"biz-stuck":  {Name: "biz-stuck", State: domain.GatewayClose},
		"biz-open":   {Name: "biz-open", State: domain.GatewayOpen, Phone: "+573009998877"},
		"biz-closed": {Name: "biz-closed", State: domain.GatewayClose},
	} {
		if got, err := g.FetchInstance(ctx, name); err != nil || got != want {
			t.Errorf("%s: %+v %v, want %+v", name, got, err, want)
		}
	}
	if _, err := g.FetchInstance(ctx, "biz-missing"); !errors.Is(err, application.ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
}

func TestResetInstanceWaitsForTheName(t *testing.T) {
	wait, attempts := gateway.ResetWait, gateway.ResetAttempts
	gateway.ResetWait, gateway.ResetAttempts = time.Millisecond, 5
	t.Cleanup(func() { gateway.ResetWait, gateway.ResetAttempts = wait, attempts })
	ctx := context.Background()

	f := &fakeEvolution{saved: map[string]string{"biz-1": "connecting"}, live: map[string]string{"biz-1": "connecting"}, busyCreates: 3}
	g := newGateway(t, f)
	if err := g.ResetInstance(ctx, "biz-1"); err != nil {
		t.Fatal(err)
	}
	want := []string{"DELETE /instance/delete/biz-1", "POST /instance/create", "POST /instance/create", "POST /instance/create", "POST /instance/create"}
	if strings.Join(f.calls, ",") != strings.Join(want, ",") {
		t.Fatalf("calls %v", f.calls)
	}

	// The name never frees: the reset fails after ResetAttempts creates.
	f2 := &fakeEvolution{saved: map[string]string{}, live: map[string]string{}, busyCreates: 100}
	g2 := newGateway(t, f2)
	if err := g2.ResetInstance(ctx, "biz-1"); !evolution.IsCode(err, evolution.CodeAlreadyExists) {
		t.Fatalf("name never freed: %v", err)
	}
	if n := len(f2.calls); n != 1+gateway.ResetAttempts {
		t.Fatalf("%d calls, want %d", n, 1+gateway.ResetAttempts)
	}
}
