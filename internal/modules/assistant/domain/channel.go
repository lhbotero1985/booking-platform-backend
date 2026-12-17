// Package domain holds the rules of the WhatsApp assistant (ADR-0039, ADR-0040): the WhatsApp
// number of each business (its channel), the conversations with its customers and the menu the
// assistant answers with (BOT1, without AI).
//
// Rules (enforced by depguard): the domain is pure; it imports no other module, no HTTP and no
// database.
package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// ChannelStatus is the state of a business's WhatsApp number. A business without a channel row
// is "not linked".
type ChannelStatus string

// Channel states (ADR-0040 §2).
const (
	ChannelLinking      ChannelStatus = "LINKING"      // waiting for the owner to scan the QR or type the code
	ChannelConnected    ChannelStatus = "CONNECTED"    // the phone is linked
	ChannelDisconnected ChannelStatus = "DISCONNECTED" // it was linked and dropped: relink
	ChannelRemoved      ChannelStatus = "REMOVED"      // the owner unlinked it; the instance is deleted
)

// TermsVersion is the version of the terms the owner accepts to link the number
// (assistant-plan.md §8).
const TermsVersion = "v1"

// Channel is the WhatsApp number of a business, served by its own Evolution instance.
type Channel struct {
	BusinessID uuid.UUID
	Instance   string
	Status     ChannelStatus
	Phone      string // E.164; "" until linked
	Enabled    bool   // the owner's switch: off, the assistant does not answer
	LinkedAt   time.Time
	// The terms the owner accepted when linking.
	TermsVersion    string
	TermsAcceptedBy uuid.UUID
	TermsAcceptedAt time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// instancePrefix starts the name of every business's instance; the Booka number's instance
// (reminders) never has it.
const instancePrefix = "biz-"

// InstanceName is the Evolution instance of a business: derived from its id, so an event names
// its business without a lookup table that could be tampered with.
func InstanceName(businessID uuid.UUID) string { return instancePrefix + businessID.String() }

// BusinessOfInstance is the business of an instance name; false for any other name.
func BusinessOfInstance(name string) (uuid.UUID, bool) {
	rest, ok := strings.CutPrefix(name, instancePrefix)
	if !ok {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(rest)
	if err != nil || id == uuid.Nil || id.String() != rest {
		return uuid.Nil, false
	}
	return id, true
}

// IsBusinessInstance reports whether name is the instance of some business.
func IsBusinessInstance(name string) bool {
	_, ok := BusinessOfInstance(name)
	return ok
}

// Active reports whether the channel holds an instance (anything but REMOVED).
func (c Channel) Active() bool { return c.Status != ChannelRemoved }

// Serves reports whether the assistant answers through the channel.
func (c Channel) Serves() bool { return c.Status == ChannelConnected && c.Enabled }

// Gateway connection states (Evolution).
const (
	GatewayOpen       = "open"
	GatewayConnecting = "connecting"
	GatewayClose      = "close"
)

// Observe returns the channel after the gateway reported state (and, when open, the linked
// phone). A REMOVED channel never changes. While LINKING, only "open" moves it (the QR may not
// have been scanned yet); once linked, anything but "open" is DISCONNECTED. The bool reports a
// change of status or phone.
func (c Channel) Observe(state, phone string, now time.Time) (Channel, bool) {
	if c.Status == ChannelRemoved {
		return c, false
	}
	next := c
	switch {
	case state == GatewayOpen:
		next.Status = ChannelConnected
		if phone != "" {
			next.Phone = phone
		}
		if c.Status != ChannelConnected {
			next.LinkedAt = now
		}
	case c.Status == ChannelLinking:
		return c, false
	default:
		next.Status = ChannelDisconnected
	}
	if next.Status == c.Status && next.Phone == c.Phone {
		return c, false
	}
	next.UpdatedAt = now
	return next, true
}
