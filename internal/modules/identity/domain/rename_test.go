package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestRename (P-3): the same normalization as the registration; no change, no update.
func TestRename(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	email, _ := ParseEmail("ana@example.com")
	u, err := NewUser(uuid.Must(uuid.NewV7()), email, "Ana", "$argon2id$x", now)
	if err != nil {
		t.Fatal(err)
	}
	later := now.Add(time.Hour)
	if changed, err := u.Rename("Ana", later); changed || err != nil || !u.UpdatedAt().Equal(now) {
		t.Errorf("same name: %v %v %v", changed, err, u.UpdatedAt())
	}
	if changed, err := u.Rename(" Ana \t Pérez ", later); !changed || err != nil || u.FullName() != "Ana Pérez" || !u.UpdatedAt().Equal(later) {
		t.Errorf("rename: %v %v %q", changed, err, u.FullName())
	}
	if _, err := u.Rename("\x07", later); !errors.Is(err, ErrInvalidFullName) || u.FullName() != "Ana Pérez" {
		t.Errorf("invalid: %v %q", err, u.FullName())
	}
}
