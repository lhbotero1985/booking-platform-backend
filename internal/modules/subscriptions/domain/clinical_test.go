package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestClinicalProduct(t *testing.T) {
	biz, by := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	day := 24 * time.Hour
	for name, end := range map[string]time.Time{"now": t0, "past": t0.Add(-time.Hour), "too far": t0.Add(MaxClinicalTerm + time.Second)} {
		if _, err := NewClinicalProduct(biz, end, t0, by); !errors.Is(err, ErrInvalidClinicalEnd) {
			t.Errorf("new, %s: %v", name, err)
		}
	}
	c, err := NewClinicalProduct(biz, t0.Add(30*day), t0, by)
	if err != nil || !c.Since.Equal(t0) || *c.UpdatedBy != by {
		t.Fatalf("new = %+v, %v", c, err)
	}
	if c.Status(t0, false) != ClinicalActive || c.Status(t0.Add(30*day-time.Second), false) != ClinicalActive || c.Status(t0.Add(30*day), false) != ClinicalReadOnly {
		t.Error("ACTIVE until the end, READ_ONLY from it")
	}

	// Ended at once, then reopened; never too far.
	now := t0.Add(10 * day)
	if changed, err := c.SetEnd(now, now, by); !changed || err != nil || c.Status(now, false) != ClinicalReadOnly {
		t.Fatalf("end now = %v %v %+v", changed, err, c)
	}
	if changed, err := c.SetEnd(now, now, by); changed || err != nil {
		t.Errorf("same end = %v %v", changed, err)
	}
	// An end before it started (whole seconds, the second it was turned on) ends it at its start.
	if changed, err := c.SetEnd(t0.Add(-time.Second), now, by); !changed || err != nil || !c.EndsAt.Equal(c.Since) || c.Status(now, false) != ClinicalReadOnly {
		t.Errorf("before it started = %v %v %+v", changed, err, c)
	}
	if _, err := c.SetEnd(now.Add(MaxClinicalTerm+time.Second), now, by); !errors.Is(err, ErrInvalidClinicalEnd) {
		t.Errorf("too far: %v", err)
	}
	if changed, err := c.SetEnd(now.Add(365*day), now, by); !changed || err != nil || c.Status(now, false) != ClinicalActive {
		t.Errorf("reopen = %v %v", changed, err)
	}
}

// TestClinicalStatusOf (CL3): the manual activation and the product included by type, combined.
func TestClinicalStatusOf(t *testing.T) {
	biz, by := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	manual, _ := NewClinicalProduct(biz, t0.Add(time.Hour), t0, by)
	ended := manual
	ended.EndsAt = &t0
	included := ClinicalProduct{BusinessID: biz, Since: t0, Included: true}
	for name, c := range map[string]struct {
		row              *ClinicalProduct
		byType, entitled bool
		want             ClinicalStatus
		ok               bool
	}{
		"nothing":                         {nil, false, true, "", false},
		"by type, entitled":               {nil, true, true, ClinicalActive, true},
		"by type, not entitled":           {nil, true, false, ClinicalReadOnly, true},
		"included, entitled":              {&included, false, true, ClinicalActive, true},
		"included, not entitled":          {&included, false, false, ClinicalReadOnly, true},
		"manual, not entitled":            {&manual, false, false, ClinicalActive, true},
		"manual ended, entitled":          {&ended, false, true, ClinicalReadOnly, true},
		"manual ended, by type, entitled": {&ended, true, true, ClinicalActive, true},
	} {
		got, ok := ClinicalStatusOf(c.row, c.byType, c.entitled, t0.Add(time.Minute))
		if got != c.want || ok != c.ok {
			t.Errorf("%s = %q %v, want %q %v", name, got, ok, c.want, c.ok)
		}
	}
}

func TestClinicalBusinessIsRetained(t *testing.T) {
	s := NewPendingPayment(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), t0)
	if s.RetentionDeadline() == nil {
		t.Fatal("a business never paid has a retention deadline")
	}
	s.ClinicalRetained = true
	if s.RetentionDeadline() != nil {
		t.Error("a business that had Booka Clínica is never deleted")
	}
	if _, ok := purgeCandidate(s, t0.Add(60*24*time.Hour)); ok {
		t.Error("nor listed among the businesses about to be deleted")
	}
}
