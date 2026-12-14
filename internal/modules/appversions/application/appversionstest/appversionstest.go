// Package appversionstest provides in-memory test doubles for the app versions use cases.
package appversionstest

import (
	"context"
	"sort"
	"sync"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

type key struct {
	app      domain.App
	platform domain.Platform
}

// Store is an in-memory application.Store. A transaction works on a copy that is committed
// only when fn succeeds, like the real store.
type Store struct {
	mu       sync.Mutex
	policies map[key]domain.Policy
	Audit    []audit.Entry
	// Reads counts ListPolicies calls (to test the cache); Fail makes every transaction fail.
	Reads int
	Fail  error
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{policies: map[key]domain.Policy{}}
}

// Put stores a policy directly (test setup).
func (s *Store) Put(p domain.Policy) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.policies[key{p.App, p.Platform}] = p
}

// WithinTx implements application.Store.
func (s *Store) WithinTx(_ context.Context, fn func(application.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Fail != nil {
		return s.Fail
	}
	t := &tx{s: s, policies: make(map[key]domain.Policy, len(s.policies))}
	for k, v := range s.policies {
		t.policies[k] = v
	}
	if err := fn(t); err != nil {
		return err
	}
	s.policies = t.policies
	s.Audit = append(s.Audit, t.audit...)
	return nil
}

type tx struct {
	s        *Store
	policies map[key]domain.Policy
	audit    []audit.Entry
}

func (t *tx) ListPolicies(context.Context) ([]domain.Policy, error) {
	t.s.Reads++
	out := make([]domain.Policy, 0, len(t.policies))
	for _, p := range t.policies {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].App != out[j].App {
			return out[i].App < out[j].App
		}
		return out[i].Platform < out[j].Platform
	})
	return out, nil
}

func (t *tx) PolicyForUpdate(_ context.Context, app domain.App, platform domain.Platform) (domain.Policy, error) {
	p, ok := t.policies[key{app, platform}]
	if !ok {
		return domain.Policy{}, application.ErrNotFound
	}
	return p, nil
}

func (t *tx) SavePolicy(_ context.Context, p domain.Policy) error {
	t.policies[key{p.App, p.Platform}] = p
	return nil
}

func (t *tx) AppendAudit(_ context.Context, e *audit.Entry) error {
	t.audit = append(t.audit, *e)
	return nil
}

// Authorizer allows principals flagged IsPlatformAdmin, mirroring contract.CheckPlatformAdmin.
type Authorizer struct{}

// RequirePlatformAdmin implements application.Authorizer.
func (Authorizer) RequirePlatformAdmin(_ context.Context, p contract.Principal) error {
	return contract.CheckPlatformAdmin(p)
}
