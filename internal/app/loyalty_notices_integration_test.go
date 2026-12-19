//go:build integration

package app

import (
	"testing"

	"github.com/google/uuid"

	loyaltyapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	notifdomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
)

// TestLoyaltyNoticesOnPostgres (FID-5, ADR-0043): the appointment that completes the card queues
// the reward's notice by WhatsApp and email in its own transaction; the one before it, none.
func TestLoyaltyNoticesOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newNotifWorld(t)
	loyalty := NewLoyaltyService(w.pool, w.identity, w.catalog, w.sched, w.bizSvc)
	LinkLoyalty(w.sched, loyalty)
	LinkLoyaltyNotices(loyalty, w.notif)
	in := loyaltyapp.ProgramInput{StampsRequired: ptrTo(2), Active: ptrTo(true), Earn: loyaltyapp.ServiceSet{Set: true}, Reward: loyaltyapp.ServiceSet{Set: true}}
	if _, err := loyalty.PutProgram(ctx, w.owner, w.biz, in); err != nil {
		t.Fatal(err)
	}
	ana := w.customer(t)
	var ids []uuid.UUID
	for i, h := range []int{9, 10} {
		a, err := w.sched.Book(ctx, ana, w.in(w.at(h, 0), "aviso-premio-000"+string(rune('1'+i))))
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, a.ID)
	}
	w.clk.Advance(w.at(11, 5).Sub(w.clk.Now()))
	for _, id := range ids {
		for _, act := range []schedapp.Action{schedapp.ActionStart, schedapp.ActionComplete} {
			if _, err := w.sched.StaffChange(ctx, w.owner, w.biz, id, act, ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := byKind(w.messages(t, ids[0]), notifdomain.KindLoyaltyReward); len(got) != 0 {
		t.Errorf("first stamp: %d notices", len(got))
	}
	got := byKind(w.messages(t, ids[1]), notifdomain.KindLoyaltyReward)
	if len(got) != 2 {
		t.Fatalf("card completed: %d notices", len(got))
	}
	channels := map[notifdomain.Channel]bool{}
	for _, m := range got {
		channels[m.Channel] = true
		if m.Status != notifdomain.StatusPending || m.RecipientRole != notifdomain.RecipientCustomer {
			t.Errorf("notice %+v", m)
		}
	}
	if !channels[notifdomain.ChannelWhatsApp] || !channels[notifdomain.ChannelEmail] {
		t.Errorf("channels %v", channels)
	}
	// Sending it: the appointment stays completed, so the WhatsApp goes.
	for _, m := range got {
		if m.Channel != notifdomain.ChannelWhatsApp {
			continue
		}
		if err := w.notif.Send(ctx, m.ID, false); err != nil {
			t.Fatal(err)
		}
	}
	if sent := w.sender.Delivered(); len(sent) == 0 || sent[len(sent)-1].Kind != notifdomain.KindLoyaltyReward || sent[len(sent)-1].Content.BusinessSlug != w.slug {
		t.Errorf("sent %+v", sent)
	}
}
