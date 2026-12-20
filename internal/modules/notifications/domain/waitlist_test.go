package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
)

// TestAfterQuietHours (D5): no WhatsApp from 21:00 to 07:00 of the business; held until 07:00.
func TestAfterQuietHours(t *testing.T) {
	bog, _ := time.LoadLocation("America/Bogota") // UTC-5
	at := func(h, m int) time.Time { return time.Date(2030, 3, 1, h, m, 0, 0, bog) }
	seven := func(day int) time.Time { return time.Date(2030, 3, day, 7, 0, 0, 0, bog).UTC() }
	for _, c := range []struct {
		in   time.Time
		want time.Time
	}{
		{at(7, 0), at(7, 0).UTC()},
		{at(14, 30), at(14, 30).UTC()},
		{at(20, 59), at(20, 59).UTC()},
		{at(21, 0), seven(2)},
		{at(23, 45), seven(2)},
		{at(0, 10), seven(1)},
		{at(6, 59), seven(1)},
	} {
		if got := domain.AfterQuietHours(c.in.UTC(), bog); !got.Equal(c.want) {
			t.Errorf("%s: %s, want %s", c.in.Format(time.Kitchen), got, c.want)
		}
	}
}

func TestPlanWaitlistOffer(t *testing.T) {
	bog, _ := time.LoadLocation("America/Bogota")
	night := time.Date(2030, 3, 1, 22, 0, 0, 0, bog).UTC()
	o := domain.WaitlistOffer{OfferID: uuid.New(), BusinessID: uuid.New(), ProfessionalID: uuid.New(), Start: night.Add(12 * time.Hour),
		Phone: "+573001234567", Location: bog, At: night}
	n := 0
	msgs := domain.PlanWaitlistOffer(o, func() uuid.UUID { n++; return uuid.New() })
	if len(msgs) != 2 || n != 2 {
		t.Fatalf("messages %+v", msgs)
	}
	wa, em := msgs[0], msgs[1]
	if wa.Channel != domain.ChannelWhatsApp || wa.Recipient != o.Phone || !wa.SendAt.Equal(time.Date(2030, 3, 2, 7, 0, 0, 0, bog)) {
		t.Errorf("WhatsApp %+v", wa)
	}
	if em.Channel != domain.ChannelEmail || em.Recipient != "" || !em.SendAt.Equal(night) {
		t.Errorf("email %+v", em)
	}
	for _, m := range msgs {
		if m.Kind != domain.KindWaitlistSlot || m.WaitlistOfferID != o.OfferID || m.AppointmentID != uuid.Nil || m.EventID != uuid.Nil ||
			m.RecipientRole != domain.RecipientCustomer || m.Status != domain.StatusPending || !m.Start.Equal(o.Start) {
			t.Errorf("message %+v", m)
		}
	}
	o.Phone = ""
	if msgs := domain.PlanWaitlistOffer(o, uuid.New); len(msgs) != 1 || msgs[0].Channel != domain.ChannelEmail {
		t.Errorf("without phone: %+v", msgs)
	}
}

func TestBookingPage(t *testing.T) {
	bog, _ := time.LoadLocation("America/Bogota")
	svc, pro := uuid.MustParse("01900000-0000-7000-8000-000000000001"), uuid.MustParse("01900000-0000-7000-8000-000000000002")
	c := domain.Content{BusinessSlug: "barberia centro", Start: time.Date(2030, 3, 2, 3, 0, 0, 0, time.UTC), Location: bog}
	if got := c.BookingPage("https://booka.com.co/"); got != "https://booka.com.co/barberia%20centro" {
		t.Errorf("page %q", got)
	}
	c.ServiceID, c.ProfessionalID = svc, pro
	want := "https://booka.com.co/barberia%20centro?date=2030-03-01&professionalId=" + pro.String() + "&serviceId=" + svc.String()
	if got := c.BookingPage("https://booka.com.co"); got != want {
		t.Errorf("offer %q", got)
	}
	if c.BookingPage("") != "" || (domain.Content{}).BookingPage("https://booka.com.co") != "" {
		t.Error("no base or slug: no link")
	}
}
