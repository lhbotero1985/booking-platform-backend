package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
)

// metaNumberID is a synthetic phone number id of Meta's Cloud API.
const metaNumberID = "100000000000001"

// toMeta turns the business's channel into one served by Meta (BOT7 M1: Meta's numbers are not
// linked yet; the channel is written as M5's administrator link will).
func (e *env) toMeta(t *testing.T) {
	t.Helper()
	c := e.store.Channels[e.biz]
	c.Provider, c.Instance, c.PhoneNumberID, c.WABAID = domain.ProviderMeta, "", metaNumberID, "200000000000002"
	e.store.Channels[e.biz] = c
}

// reply queues the menu for a customer of the business and leaves the sending to the caller.
func (e *env) reply(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if err := e.svc.ReceiveMessage(ctx, domain.Inbound{Instance: domain.InstanceName(e.biz), WAMessageID: "wa-1", From: customer, Kind: domain.KindText, Text: "hola"}); err != nil {
		t.Fatal(err)
	}
	for _, j := range e.store.TakeJobs() {
		if j.Kind == "process" {
			if err := e.svc.ProcessConversation(ctx, j.BusinessID, j.ConversationID); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// A Meta channel's messages go through the Meta messenger, addressed by its phone number id;
// Evolution is not used (ADR-0041 §2).
func TestMetaChannelSendsThroughMeta(t *testing.T) {
	meta := assistanttest.NewGateway()
	e := newEnvWithMeta(t, nil, meta)
	e.connect(t, e.biz)
	e.reply(t)
	e.toMeta(t)
	e.runJobs(t)
	if n := len(e.gw.Messages()); n != 0 {
		t.Fatalf("Evolution sent %d messages of a Meta channel", n)
	}
	sent := meta.Messages()
	if len(sent) == 0 {
		t.Fatal("nothing sent through Meta")
	}
	for _, m := range sent {
		if m.Instance != metaNumberID || m.To != customer {
			t.Fatalf("sent to %q from %q", m.To, m.Instance)
		}
	}
	for _, m := range e.store.Outbound(e.biz) {
		if m.Status != domain.StatusSent {
			t.Fatalf("outbound %s: %s %s", m.Kind, m.Status, m.ErrorCode)
		}
	}
}

// Meta's permanent errors fail the message with the code of the Meta messenger.
func TestMetaChannelPermanentFailure(t *testing.T) {
	meta := assistanttest.NewGateway()
	e := newEnvWithMeta(t, nil, meta)
	e.connect(t, e.biz)
	e.reply(t)
	e.toMeta(t)
	meta.Fail["text"] = &assistanttest.GatewayError{Code: "RECIPIENT_UNAVAILABLE", Permanent: true}
	meta.Fail["buttons"] = meta.Fail["text"]
	e.runJobs(t)
	for _, m := range e.store.Outbound(e.biz) {
		if m.Status != domain.StatusFailed || m.ErrorCode != "RECIPIENT_UNAVAILABLE" {
			t.Fatalf("permanent Meta failure: %s %s", m.Status, m.ErrorCode)
		}
	}
}

// Without Meta configured, a Meta channel's messages fail (PROVIDER_OFF) instead of going out
// through Evolution.
func TestMetaChannelWithoutMetaFails(t *testing.T) {
	e := newEnv(t, nil)
	e.connect(t, e.biz)
	e.reply(t)
	e.toMeta(t)
	e.runJobs(t)
	if n := len(e.gw.Messages()); n != 0 {
		t.Fatalf("Evolution sent %d messages of a Meta channel", n)
	}
	out := e.store.Outbound(e.biz)
	if len(out) == 0 {
		t.Fatal("no outbound messages")
	}
	for _, m := range out {
		if m.Status != domain.StatusFailed || m.ErrorCode != application.CodeProviderOff {
			t.Fatalf("outbound %s: %s %s", m.Kind, m.Status, m.ErrorCode)
		}
	}
}

// With ASSISTANT_PROVIDER=meta the owner cannot link a number (the administrator does, M5); a
// business with a Meta number cannot link another by Evolution; the monitor and the unlink leave
// Evolution alone; and the cap counts Evolution numbers only.
func TestProviderLinkMonitorUnlinkAndCapacity(t *testing.T) {
	ctx := context.Background()
	m := newEnv(t, func(c *application.Config) { c.Provider = domain.ProviderMeta })
	if _, err := m.svc.Link(ctx, m.owner, m.biz, terms); !errors.Is(err, application.ErrLinkUnavailable) {
		t.Fatalf("link with meta: %v", err)
	}
	if len(m.store.Channels) != 0 || len(m.gw.Instances) != 0 {
		t.Fatal("a refused link left a channel or an instance")
	}

	e := newEnv(t, func(c *application.Config) { c.MaxInstances = 1 })
	e.connect(t, e.biz)
	e.toMeta(t)
	c := e.store.Channels[e.biz]
	c.Status = domain.ChannelDisconnected
	e.store.Channels[e.biz] = c
	if _, err := e.svc.Link(ctx, e.owner, e.biz, terms); !errors.Is(err, application.ErrAlreadyLinked) {
		t.Fatalf("Evolution link over a Meta number: %v", err)
	}
	// The Meta number does not take the only instance of the server.
	if _, err := e.svc.Link(ctx, e.owner, e.other, terms); err != nil {
		t.Fatalf("the cap must count Evolution numbers only: %v", err)
	}
	// The monitor never asks Evolution about a Meta channel nor deletes "its" instance.
	delete(e.gw.Instances, domain.InstanceName(e.biz))
	if err := e.svc.MonitorChannels(ctx); err != nil {
		t.Fatal(err)
	}
	if got := e.store.Channels[e.biz]; got.Provider != domain.ProviderMeta || got.Status != domain.ChannelDisconnected {
		t.Fatalf("Meta channel changed by the monitor: %+v", got)
	}
	// Unlinking a Meta number removes the channel and calls no Evolution instance.
	deleted, logouts := len(e.gw.Deleted), len(e.gw.Logouts)
	if err := e.svc.Unlink(ctx, e.owner, e.biz); err != nil {
		t.Fatal(err)
	}
	if e.store.Channels[e.biz].Status != domain.ChannelRemoved {
		t.Fatalf("status = %s", e.store.Channels[e.biz].Status)
	}
	if len(e.gw.Deleted) != deleted || len(e.gw.Logouts) != logouts {
		t.Fatal("unlinking a Meta number touched Evolution")
	}
}
