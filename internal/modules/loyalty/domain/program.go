// Package domain holds the loyalty rules (ADR-0043): the stamp card of a business. Every completed
// appointment of a service that earns adds a stamp; StampsRequired of them make one free service.
//
// Rules (enforced by depguard): no infrastructure, HTTP, database or other modules.
package domain

import (
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Program errors.
var (
	ErrInvalidStamps   = errors.New("loyalty: invalid stamps required")
	ErrInvalidServices = errors.New("loyalty: invalid services")
)

// Program limits (match the CHECK constraints of migration 00071).
const (
	MinStamps   = 2
	MaxStamps   = 50
	MaxServices = 50
)

// Program is the stamp card of a business. EarnServiceIDs / RewardServiceIDs nil mean every
// service; otherwise only those (at least one). ActivatedAt is set while the program is active.
type Program struct {
	BusinessID       uuid.UUID
	StampsRequired   int
	EarnServiceIDs   []uuid.UUID
	RewardServiceIDs []uuid.UUID
	Active           bool
	ActivatedAt      *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// ValidateStamps checks the number of stamps of a free service.
func ValidateStamps(n int) error {
	if n < MinStamps || n > MaxStamps {
		return ErrInvalidStamps
	}
	return nil
}

// ValidateServices checks a list of services: nil is every service; otherwise 1–50 distinct ids.
func ValidateServices(ids []uuid.UUID) error {
	if ids == nil {
		return nil
	}
	if len(ids) == 0 || len(ids) > MaxServices {
		return ErrInvalidServices
	}
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			return ErrInvalidServices
		}
		seen[id] = true
	}
	return nil
}

// SetActive switches the program on or off at now; switching it on again restarts ActivatedAt.
func (p *Program) SetActive(active bool, now time.Time) {
	if active == p.Active {
		return
	}
	p.Active = active
	if active {
		t := now
		p.ActivatedAt = &t
		return
	}
	p.ActivatedAt = nil
}

// Earns tells whether a completed appointment of the service adds a stamp (only while active).
func (p Program) Earns(serviceID uuid.UUID) bool {
	return p.Active && (p.EarnServiceIDs == nil || slices.Contains(p.EarnServiceIDs, serviceID))
}

// Rewards tells whether the service can be asked for free. A paused program still honors the
// rewards already earned.
func (p Program) Rewards(serviceID uuid.UUID) bool {
	return p.RewardServiceIDs == nil || slices.Contains(p.RewardServiceIDs, serviceID)
}
