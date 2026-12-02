package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestParseClientType(t *testing.T) {
	for _, ok := range []string{"MOBILE", "WEB"} {
		if _, err := ParseClientType(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "web", "DESKTOP"} {
		if _, err := ParseClientType(bad); !errors.Is(err, ErrInvalidClientType) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSessionLifecycle(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	p := SessionPolicy{Idle: time.Hour, Absolute: 3 * time.Hour}
	s := NewSession(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), ClientWeb, p, now)

	if !s.IsActive(now) || !s.IdleExpiresAt().Equal(now.Add(time.Hour)) || !s.AbsoluteExpiresAt().Equal(now.Add(3*time.Hour)) {
		t.Fatalf("new session: %+v", s)
	}
	if s.Touch(now.Add(time.Minute), p) {
		t.Fatal("touch within TouchInterval must be throttled")
	}
	t1 := now.Add(50 * time.Minute)
	if !s.Touch(t1, p) || !s.IdleExpiresAt().Equal(t1.Add(time.Hour)) || !s.LastSeenAt().Equal(t1) {
		t.Fatalf("touch did not slide idle expiry: %v", s.IdleExpiresAt())
	}
	// Sliding never passes the absolute expiry.
	t2 := now.Add(150 * time.Minute)
	s.Touch(t2, p)
	if !s.IdleExpiresAt().Equal(s.AbsoluteExpiresAt()) {
		t.Fatalf("idle %v beyond absolute %v", s.IdleExpiresAt(), s.AbsoluteExpiresAt())
	}
	if s.IsActive(now.Add(3 * time.Hour)) {
		t.Fatal("active at absolute expiry")
	}
	// Idle expiry.
	s2 := NewSession(uuid.New(), uuid.New(), ClientMobile, p, now)
	if s2.IsActive(now.Add(61 * time.Minute)) {
		t.Fatal("active after idle expiry")
	}
	// Idle longer than absolute is capped.
	s3 := NewSession(uuid.New(), uuid.New(), ClientMobile, SessionPolicy{Idle: 10 * time.Hour, Absolute: time.Hour}, now)
	if !s3.IdleExpiresAt().Equal(s3.AbsoluteExpiresAt()) {
		t.Fatal("idle not capped at creation")
	}
	r := RehydrateSession(s.ID(), s.UserID(), s.ClientType(), s.CreatedAt(), s.LastSeenAt(), s.IdleExpiresAt(), s.AbsoluteExpiresAt())
	if *r != *s {
		t.Fatal("rehydrate mismatch")
	}
}

func TestPolicyFor(t *testing.T) {
	cases := []struct {
		name          string
		c             ClientType
		admin, staff  bool
		idle, absolut time.Duration
	}{
		{"admin web", ClientWeb, true, true, time.Hour, 12 * time.Hour},
		{"admin mobile", ClientMobile, true, false, time.Hour, 12 * time.Hour},
		{"staff web", ClientWeb, false, true, 30 * time.Minute, 12 * time.Hour},
		{"customer web", ClientWeb, false, false, 12 * time.Hour, 7 * 24 * time.Hour},
		{"staff mobile", ClientMobile, false, true, 30 * 24 * time.Hour, 90 * 24 * time.Hour},
		{"customer mobile", ClientMobile, false, false, 30 * 24 * time.Hour, 90 * 24 * time.Hour},
	}
	for _, tc := range cases {
		p := PolicyFor(tc.c, tc.admin, tc.staff)
		if p.Idle != tc.idle || p.Absolute != tc.absolut {
			t.Errorf("%s: %+v", tc.name, p)
		}
	}
	if got := PolicyFor(ClientWeb, false, true).TouchInterval(); got != time.Minute {
		t.Errorf("staff web touch interval %v, want 1m", got)
	}
	if got := PolicyFor(ClientWeb, false, false).TouchInterval(); got != MaxTouchInterval {
		t.Errorf("customer web touch interval %v, want %v", got, MaxTouchInterval)
	}
}

// A staff web session slides every minute and ends 12 hours after login even with steady use.
func TestStaffWebSession(t *testing.T) {
	now := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	p := PolicyFor(ClientWeb, false, true)
	s := NewSession(uuid.New(), uuid.New(), ClientWeb, p, now)
	if s.IsActive(now.Add(31 * time.Minute)) {
		t.Fatal("active after 31 idle minutes")
	}
	at := now
	for range 12 * 60 / 20 { // a request every 20 minutes for 12 hours
		at = at.Add(20 * time.Minute)
		if !s.IsActive(at) && at.Before(now.Add(12*time.Hour)) {
			t.Fatalf("lost the session at %v with steady use", at)
		}
		s.Touch(at, p)
	}
	if s.IsActive(now.Add(12 * time.Hour)) {
		t.Fatal("active at 12 hours")
	}
}

// A session opened under the customer policy by an account that became staff later ends when
// the staff policy says, at the next touch.
func TestTouchAppliesStricterPolicy(t *testing.T) {
	now := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	s := NewSession(uuid.New(), uuid.New(), ClientWeb, PolicyFor(ClientWeb, false, false), now)
	later := now.Add(13 * time.Hour)
	if !s.Touch(later, PolicyFor(ClientWeb, false, true)) {
		t.Fatal("touch skipped")
	}
	if s.IsActive(later.Add(time.Second)) {
		t.Fatalf("still active past the staff absolute window: idle %v", s.IdleExpiresAt())
	}
	s2 := NewSession(uuid.New(), uuid.New(), ClientWeb, PolicyFor(ClientWeb, false, false), now)
	s2.Touch(now.Add(time.Hour), PolicyFor(ClientWeb, false, true))
	if !s2.IdleExpiresAt().Equal(now.Add(90 * time.Minute)) {
		t.Fatalf("idle %v, want 30 minutes after the touch", s2.IdleExpiresAt())
	}
}
