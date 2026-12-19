package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestValidateStamps(t *testing.T) {
	for n, want := range map[int]error{1: ErrInvalidStamps, 2: nil, 5: nil, 50: nil, 51: ErrInvalidStamps, -3: ErrInvalidStamps} {
		if got := ValidateStamps(n); !errors.Is(got, want) {
			t.Errorf("ValidateStamps(%d) = %v, want %v", n, got, want)
		}
	}
}

func TestValidateServices(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	many := make([]uuid.UUID, MaxServices+1)
	for i := range many {
		many[i] = uuid.New()
	}
	cases := []struct {
		name string
		ids  []uuid.UUID
		want error
	}{
		{"nil is every service", nil, nil},
		{"some", []uuid.UUID{a, b}, nil},
		{"empty", []uuid.UUID{}, ErrInvalidServices},
		{"repeated", []uuid.UUID{a, a}, ErrInvalidServices},
		{"nil id", []uuid.UUID{uuid.Nil}, ErrInvalidServices},
		{"too many", many, ErrInvalidServices},
		{"the maximum", many[:MaxServices], nil},
	}
	for _, c := range cases {
		if got := ValidateServices(c.ids); !errors.Is(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestProgramEarnsAndRewards(t *testing.T) {
	corte, barba := uuid.New(), uuid.New()
	now := time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)
	p := Program{StampsRequired: 5}
	if p.Earns(corte) {
		t.Error("an inactive program does not earn")
	}
	p.SetActive(true, now)
	if !p.Earns(corte) || !p.Earns(barba) || p.ActivatedAt == nil || !p.ActivatedAt.Equal(now) {
		t.Errorf("active, every service: %+v", p)
	}
	p.EarnServiceIDs, p.RewardServiceIDs = []uuid.UUID{corte}, []uuid.UUID{barba}
	if !p.Earns(corte) || p.Earns(barba) || p.Rewards(corte) || !p.Rewards(barba) {
		t.Errorf("lists: %+v", p)
	}
	later := now.Add(time.Hour)
	p.SetActive(true, later) // no change
	if !p.ActivatedAt.Equal(now) {
		t.Error("switching on an active program keeps its activation")
	}
	p.SetActive(false, later)
	if p.Earns(corte) || p.ActivatedAt != nil || !p.Rewards(barba) {
		t.Errorf("paused: no stamps, rewards still honored: %+v", p)
	}
	p.SetActive(true, later)
	if !p.ActivatedAt.Equal(later) {
		t.Error("switching on again restarts the activation")
	}
}
