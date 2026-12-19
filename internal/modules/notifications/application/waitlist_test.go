package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
	waitlist "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/contract"
)

// offers is a fake of the waitlist's offers.
type offers struct {
	state waitlist.OfferState
	err   error
}

func (o *offers) OfferState(context.Context, uuid.UUID, uuid.UUID) (waitlist.OfferState, error) {
	return o.state, o.err
}

// TestWaitlistNotice (LE-3): an offer queues a WhatsApp and an email once, sent while the offer
// holds, with what the notice says; a gone offer, the preferences and the caps skip them.
func TestWaitlistNotice(t *testing.T) {
	ctx := context.Background()
	bogota, _ := time.LoadLocation("America/Bogota")
	svcID := uuid.Must(uuid.NewV7())
	valid := waitlist.OfferState{
		Valid: true, BusinessID: biz, UserID: customerAccount, ServiceID: svcID, ProfessionalID: pro, Start: start,
		CustomerName: "Laura Gómez", CustomerEmail: "laura@negocio.co", BusinessName: "Barbería Centro",
		BusinessSlug: "barberia-centro", ServiceName: "Corte", ProfessionalName: "Andrés", Location: bogota,
	}
	send := func(w emailWorld, o waitlist.Offers) map[domain.Channel]domain.Message {
		t.Helper()
		w.svc.SetWaitlist(o)
		made := waitlist.OfferMade{OfferID: uuid.Must(uuid.NewV7()), BusinessID: biz, ProfessionalID: pro, Start: start, Phone: phone, Location: bogota, At: now}
		for range 2 { // a retried transaction queues nothing twice
			if err := w.svc.WaitlistOfferMade(ctx, made); err != nil {
				t.Fatal(err)
			}
		}
		out := map[domain.Channel]domain.Message{}
		for _, m := range w.st.Messages() {
			if m.WaitlistOfferID != made.OfferID {
				continue
			}
			if m.Kind != domain.KindWaitlistSlot || m.AppointmentID != uuid.Nil || m.EventID != uuid.Nil {
				t.Fatalf("message %+v", m)
			}
			if err := w.svc.Send(ctx, m.ID, false); err != nil {
				t.Fatal(err)
			}
			out[m.Channel] = w.msg(m.ID)
		}
		if len(out) != 2 || len(w.st.Enqueued()) != 2 {
			t.Fatalf("messages %v, jobs %d", out, len(w.st.Enqueued()))
		}
		return out
	}

	w := prefsWorld(application.Policy{})
	got := send(w, &offers{state: valid})
	if skipped(got[domain.ChannelWhatsApp]) != "sent:SENT" || skipped(got[domain.ChannelEmail]) != "sent:SENT" {
		t.Errorf("both channels: %s, %s", skipped(got[domain.ChannelWhatsApp]), skipped(got[domain.ChannelEmail]))
	}
	if e := got[domain.ChannelEmail]; e.Recipient != "laura@negocio.co" {
		t.Errorf("email to %q", e.Recipient)
	}
	if len(w.mails.sent) != 1 || len(w.sender.sent) != 1 {
		t.Fatalf("sent %d emails, %d WhatsApp", len(w.mails.sent), len(w.sender.sent))
	}
	c := w.mails.sent[0].Content
	if c.CustomerName != "Laura Gómez" || c.BusinessSlug != "barberia-centro" || c.ServiceID != svcID || c.ProfessionalID != pro ||
		c.ProfessionalName != "Andrés" || !c.Start.Equal(start) || c.Location != bogota || len(w.mails.sent[0].Links) != 0 {
		t.Errorf("content %+v", w.mails.sent[0])
	}
	if w.sender.sent[0].To != phone {
		t.Errorf("WhatsApp to %q", w.sender.sent[0].To)
	}

	// The time was taken, or the offer is gone with its entry: nothing goes.
	for _, o := range []*offers{{state: waitlist.OfferState{BusinessID: biz}}, {err: waitlist.ErrOfferNotFound}} {
		got = send(prefsWorld(application.Policy{}), o)
		if skipped(got[domain.ChannelWhatsApp]) != domain.SkipOfferGone || skipped(got[domain.ChannelEmail]) != domain.SkipOfferGone {
			t.Errorf("gone: %s, %s", skipped(got[domain.ChannelWhatsApp]), skipped(got[domain.ChannelEmail]))
		}
	}

	// No email anywhere: the account's is used; without an account either, no recipient.
	w = prefsWorld(application.Policy{})
	w.rcpts.accounts[customerAccount] = "laura@cuenta.co"
	noMail := valid
	noMail.CustomerEmail = ""
	got = send(w, &offers{state: noMail})
	if got[domain.ChannelEmail].Recipient != "laura@cuenta.co" {
		t.Errorf("account email: %+v", got[domain.ChannelEmail])
	}
	noMail.UserID = uuid.Nil
	got = send(prefsWorld(application.Policy{}), &offers{state: noMail})
	if skipped(got[domain.ChannelEmail]) != domain.SkipNoRecipient {
		t.Errorf("no email: %s", skipped(got[domain.ChannelEmail]))
	}

	// The customer turned WhatsApp off; the plan has no WhatsApp.
	w = prefsWorld(application.Policy{})
	_ = w.st.SetCustomerPreferences(ctx, customerAccount, domain.CustomerPreferences{Email: true, Reminders: true}, now)
	got = send(w, &offers{state: valid})
	if skipped(got[domain.ChannelWhatsApp]) != domain.SkipCustomerOptedOut || skipped(got[domain.ChannelEmail]) != "sent:SENT" {
		t.Errorf("WhatsApp off: %s, %s", skipped(got[domain.ChannelWhatsApp]), skipped(got[domain.ChannelEmail]))
	}
	w = prefsWorld(application.Policy{WhatsAppMonthlyLimit: 500})
	w.svc.SetPlanFeatures(planCaps{biz: 0})
	got = send(w, &offers{state: valid})
	if skipped(got[domain.ChannelWhatsApp]) != domain.SkipMonthlyLimit || skipped(got[domain.ChannelEmail]) != "sent:SENT" {
		t.Errorf("free plan: %s, %s", skipped(got[domain.ChannelWhatsApp]), skipped(got[domain.ChannelEmail]))
	}

	// Without the waitlist linked nothing is sent.
	w = prefsWorld(application.Policy{})
	made := waitlist.OfferMade{OfferID: uuid.Must(uuid.NewV7()), BusinessID: biz, ProfessionalID: pro, Start: start, At: now}
	if err := w.svc.WaitlistOfferMade(ctx, made); err != nil {
		t.Fatal(err)
	}
	for _, m := range w.st.Messages() {
		if err := w.svc.Send(ctx, m.ID, false); err != nil {
			t.Fatal(err)
		}
		if m.Channel != domain.ChannelEmail || skipped(w.msg(m.ID)) != domain.SkipChannelDisabled {
			t.Errorf("unlinked: %s %s", m.Channel, skipped(w.msg(m.ID)))
		}
	}
}
