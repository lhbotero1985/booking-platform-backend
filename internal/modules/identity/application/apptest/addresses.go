package apptest

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
)

// WithinAddressTx implements application.AddressStore: serialized, rolled back on error.
func (s *Store) WithinAddressTx(_ context.Context, fn func(tx application.AddressTx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.FailNext; err != nil {
		s.FailNext = nil
		return err
	}
	snap := make(map[uuid.UUID][]domain.Address, len(s.addresses))
	for k, v := range s.addresses {
		snap[k] = slices.Clone(v)
	}
	tx := &storeTx{s: s}
	if err := fn(tx); err != nil {
		s.addresses = snap
		return err
	}
	s.Audit = append(s.Audit, tx.audit...)
	return nil
}

// Addresses implements application.AddressTx: the default first, then by creation.
func (t *storeTx) Addresses(_ context.Context, userID uuid.UUID) ([]domain.Address, error) {
	out := slices.Clone(t.s.addresses[userID])
	slices.SortStableFunc(out, func(a, b domain.Address) int {
		switch {
		case a.IsDefault != b.IsDefault:
			if a.IsDefault {
				return -1
			}
			return 1
		case !a.CreatedAt.Equal(b.CreatedAt):
			return a.CreatedAt.Compare(b.CreatedAt)
		default:
			return compareIDs(a.ID, b.ID)
		}
	})
	if out == nil {
		out = []domain.Address{}
	}
	return out, nil
}

// AddressByID implements application.AddressTx.
func (t *storeTx) AddressByID(_ context.Context, userID, id uuid.UUID) (domain.Address, error) {
	for _, a := range t.s.addresses[userID] {
		if a.ID == id {
			return a, nil
		}
	}
	return domain.Address{}, application.ErrNotFound
}

// InsertAddress implements application.AddressTx (one HOME and one WORK, like the indexes).
func (t *storeTx) InsertAddress(_ context.Context, a domain.Address) error {
	if t.kindTaken(a) {
		return application.ErrAddressKindTaken
	}
	t.s.addresses[a.UserID] = append(t.s.addresses[a.UserID], a)
	return nil
}

// UpdateAddress implements application.AddressTx.
func (t *storeTx) UpdateAddress(_ context.Context, a domain.Address) error {
	if t.kindTaken(a) {
		return application.ErrAddressKindTaken
	}
	list := t.s.addresses[a.UserID]
	for i := range list {
		if list[i].ID == a.ID {
			a.IsDefault, a.CreatedAt = list[i].IsDefault, list[i].CreatedAt
			list[i] = a
			return nil
		}
	}
	return application.ErrNotFound
}

// DeleteAddress implements application.AddressTx.
func (t *storeTx) DeleteAddress(_ context.Context, userID, id uuid.UUID) error {
	list := t.s.addresses[userID]
	for i := range list {
		if list[i].ID == id {
			t.s.addresses[userID] = slices.Delete(slices.Clone(list), i, i+1)
			return nil
		}
	}
	return application.ErrNotFound
}

// SetDefaultAddress implements application.AddressTx.
func (t *storeTx) SetDefaultAddress(_ context.Context, userID, id uuid.UUID, now time.Time) error {
	list := slices.Clone(t.s.addresses[userID])
	found := false
	for i := range list {
		if list[i].IsDefault {
			list[i].IsDefault, list[i].UpdatedAt = false, now
		}
		if list[i].ID == id {
			list[i].IsDefault, list[i].UpdatedAt, found = true, now, true
		}
	}
	if !found {
		return application.ErrNotFound
	}
	t.s.addresses[userID] = list
	return nil
}

func (t *storeTx) kindTaken(a domain.Address) bool {
	if !a.Kind.Unique() {
		return false
	}
	for _, x := range t.s.addresses[a.UserID] {
		if x.ID != a.ID && x.Kind == a.Kind {
			return true
		}
	}
	return false
}

func compareIDs(a, b uuid.UUID) int {
	switch {
	case a.String() < b.String():
		return -1
	case a.String() > b.String():
		return 1
	default:
		return 0
	}
}

var _ application.AddressStore = (*Store)(nil)
