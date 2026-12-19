package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
)

// TestLoyaltyRewardNotice (FID-5): the reward a completed appointment earned is told by WhatsApp
// and email, once per event; the WhatsApp follows the plan's cap (Booka Gratis: email only) and
// both follow the customer's preferences.
func TestLoyaltyRewardNotice(t *testing.T) {
	ctx := context.Background()
	sendReward := func(w emailWorld) map[domain.Channel]domain.Message {
		t.Helper()
		w.appts.state.Status, w.appts.state.BusinessSlug = "COMPLETED", "barberia-centro"
		e := event("COMPLETED", "BUSINESS")
		e.Start = now.Add(-time.Hour)
		for range 2 { // a retried transaction queues nothing twice
			if err := w.svc.LoyaltyRewardEarned(ctx, e); err != nil {
				t.Fatal(err)
			}
		}
		out := map[domain.Channel]domain.Message{}
		for _, m := range w.st.Messages() {
			if m.EventID != e.ID {
				continue
			}
			if m.Kind != domain.KindLoyaltyReward {
				t.Fatalf("kind %s", m.Kind)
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
	got := sendReward(w)
	if skipped(got[domain.ChannelWhatsApp]) != "sent:SENT" || skipped(got[domain.ChannelEmail]) != "sent:SENT" {
		t.Errorf("both channels: %s, %s", skipped(got[domain.ChannelWhatsApp]), skipped(got[domain.ChannelEmail]))
	}
	if len(w.mails.sent) != 1 || w.mails.sent[0].Content.BusinessSlug != "barberia-centro" || len(w.mails.sent[0].Links) != 0 {
		t.Errorf("email %+v", w.mails.sent)
	}

	// Booka Gratis (no WhatsApp in the plan): only the email.
	w = prefsWorld(application.Policy{WhatsAppMonthlyLimit: 500})
	w.svc.SetPlanFeatures(planCaps{biz: 0})
	got = sendReward(w)
	if skipped(got[domain.ChannelWhatsApp]) != domain.SkipMonthlyLimit || skipped(got[domain.ChannelEmail]) != "sent:SENT" {
		t.Errorf("free plan: %s, %s", skipped(got[domain.ChannelWhatsApp]), skipped(got[domain.ChannelEmail]))
	}

	// The customer turned the emails off.
	w = prefsWorld(application.Policy{})
	_ = w.st.SetCustomerPreferences(ctx, customerAccount, domain.CustomerPreferences{WhatsApp: true, Reminders: true}, now)
	got = sendReward(w)
	if skipped(got[domain.ChannelWhatsApp]) != "sent:SENT" || skipped(got[domain.ChannelEmail]) != domain.SkipCustomerOptedOut {
		t.Errorf("emails off: %s, %s", skipped(got[domain.ChannelWhatsApp]), skipped(got[domain.ChannelEmail]))
	}
}
