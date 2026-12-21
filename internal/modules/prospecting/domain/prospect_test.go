package domain_test

import (
	"slices"
	"testing"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/domain"
)

func TestClassifyWebsite(t *testing.T) {
	cases := map[string]domain.WebsiteKind{
		"":                                   domain.WebsiteNone,
		"  ":                                 domain.WebsiteNone,
		"https://www.instagram.com/x":        domain.WebsiteSocial,
		"http://m.facebook.com/salon":        domain.WebsiteSocial,
		"linktr.ee/barber":                   domain.WebsiteSocial,
		"https://wa.me/573001112233":         domain.WebsiteWhatsApp,
		"https://api.whatsapp.com/send?p=1":  domain.WebsiteWhatsApp,
		"https://booksy.com/es-co/123":       domain.WebsiteCompetitor,
		"https://app.agendapro.com/salon":    domain.WebsiteCompetitor,
		"https://booka.com.co/mi-barberia":   domain.WebsiteBooka,
		"https://barberiaelcorte.com":        domain.WebsiteOwn,
		"https://notinstagram.com":           domain.WebsiteOwn,
		"https://instagram.com.evil.example": domain.WebsiteOwn,
	}
	for in, want := range cases {
		if got := domain.ClassifyWebsite(in); got != want {
			t.Errorf("ClassifyWebsite(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestScore(t *testing.T) {
	best := domain.Details{Phone: "+573005550901", RatingsCount: 400, Rating: 4.8, HasHours: true, GoogleStatus: domain.GoogleOperational}
	s, why := domain.Score(best, domain.WebsiteNone)
	if s != 100 {
		t.Errorf("best prospect score = %d, want 100", s)
	}
	for _, r := range []string{domain.ReasonNoWebsite, domain.ReasonReviews, domain.ReasonGoodRating, domain.ReasonHours} {
		if !slices.Contains(why, r) {
			t.Errorf("reasons %v lack %s", why, r)
		}
	}
	social, _ := domain.Score(best, domain.WebsiteSocial)
	own, _ := domain.Score(domain.Details{Phone: "+573005550901", RatingsCount: 10, Rating: 4.0}, domain.WebsiteOwn)
	competitor, why := domain.Score(best, domain.WebsiteCompetitor)
	if social >= 100 || own >= social || competitor >= own {
		t.Errorf("order: social %d, own %d, competitor %d", social, own, competitor)
	}
	if !slices.Contains(why, domain.ReasonCompetitor) {
		t.Errorf("competitor reasons %v", why)
	}
	noPhone, why := domain.Score(domain.Details{RatingsCount: 400, Rating: 4.8}, domain.WebsiteNone)
	if noPhone >= s || !slices.Contains(why, domain.ReasonNoPhone) {
		t.Errorf("no phone: %d %v", noPhone, why)
	}
	if z, _ := domain.Score(domain.Details{GoogleStatus: domain.GoogleClosedTemporarily}, domain.WebsiteCompetitor); z != 0 {
		t.Errorf("floor = %d, want 0", z)
	}
}

func TestApplyMarksBookaPages(t *testing.T) {
	var p domain.Prospect
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	p.Apply(domain.Details{Website: "https://booka.com.co/x", Phone: "+573005550901"}, false, now)
	if !p.InBooka || p.WebsiteKind != domain.WebsiteBooka || p.DetailsAt == nil || !p.DetailsAt.Equal(now) {
		t.Errorf("apply: %+v", p)
	}
}

func TestNormalizePhone(t *testing.T) {
	cases := []struct{ intl, nat, want string }{
		{"+57 300 5550901", "300 5550901", "+573005550901"},
		{"", "(602) 555 0101", "+576025550101"},
		{"", "300 555 0901", "+573005550901"},
		{"", "5550101", ""}, // 7 digits: no area code
		{"", "", ""},
		{"+1 415-555-0100", "", "+14155550100"},
	}
	for _, c := range cases {
		if got := domain.NormalizePhone(c.intl, c.nat); got != c.want {
			t.Errorf("NormalizePhone(%q, %q) = %q, want %q", c.intl, c.nat, got, c.want)
		}
	}
}

func TestContactLinks(t *testing.T) {
	if got := domain.WhatsAppLink("+573005550901"); got != "https://wa.me/573005550901" {
		t.Errorf("mobile wa link %q", got)
	}
	if got := domain.WhatsAppLink("+576025550101"); got != "" {
		t.Errorf("landline wa link %q", got)
	}
	if got := domain.TelLink("+576025550101"); got != "tel:+576025550101" {
		t.Errorf("tel %q", got)
	}
	if domain.TelLink("") != "" || domain.WhatsAppLink("") != "" {
		t.Error("empty phone gives links")
	}
}

func TestNormalizeName(t *testing.T) {
	if a, b := domain.NormalizeName("Barbería El Corte Fino"), domain.NormalizeName("EL CORTE FINO barber shop"); a != b || a != "corte fino" {
		t.Errorf("names %q / %q", a, b)
	}
	if domain.NormalizeName("Jamundí") != "jamundi" {
		t.Errorf("accents: %q", domain.NormalizeName("Jamundí"))
	}
}

func TestParse(t *testing.T) {
	if _, err := domain.ParseStatus("CONTACTED"); err != nil {
		t.Error(err)
	}
	if _, err := domain.ParseStatus("contacted"); err == nil {
		t.Error("lowercase status accepted")
	}
	if _, err := domain.ParseAIUse("YES"); err != nil {
		t.Error(err)
	}
	if _, err := domain.ParseAIUse("MAYBE"); err == nil {
		t.Error("bad AI use accepted")
	}
}

func TestGridAndSplit(t *testing.T) {
	cali, err := domain.CityByKey("Cali")
	if err != nil {
		t.Fatal(err)
	}
	cells := cali.Area.Grid(domain.CellDegrees)
	if len(cells) != 80 { // 10 rows × 8 columns
		t.Errorf("cells = %d, want 80", len(cells))
	}
	for _, c := range cells {
		if c.Low.Lat < cali.Area.Low.Lat || c.High.Lat > cali.Area.High.Lat+1e-9 || c.High.Lng > cali.Area.High.Lng+1e-9 {
			t.Fatalf("cell %+v outside the city", c)
		}
	}
	sub := cells[0].Split()
	if got, want := sub[0].SideDegrees(), cells[0].SideDegrees()/2; got-want > 1e-9 || want-got > 1e-9 {
		t.Errorf("split side %v, want %v", got, want)
	}
	if sub[3].High != cells[0].High || sub[0].Low != cells[0].Low {
		t.Errorf("split corners %+v", sub)
	}
	if _, err := domain.CityByKey("bogota"); err == nil {
		t.Error("unknown city accepted")
	}
}

func TestBudget(t *testing.T) {
	ten := int64(10_000_000)
	if got := domain.DetailsAllowed(0, ten); got != 1500 { // 1,000 free + 500 × 0.02 USD
		t.Errorf("allowed from 0 = %d, want 1500", got)
	}
	if got := domain.DetailsAllowed(1200, ten); got != 300 {
		t.Errorf("allowed from 1200 = %d, want 300", got)
	}
	if got := domain.DetailsAllowed(1500, ten); got != 0 {
		t.Errorf("allowed at the cap = %d", got)
	}
	if got := domain.DetailsAllowed(0, 0); got != 1000 {
		t.Errorf("free only = %d, want 1000", got)
	}
	if got := domain.MonthCostMicros(1500); got != ten {
		t.Errorf("cost of 1500 = %d", got)
	}
}

func TestWeeklySlot(t *testing.T) {
	bog := time.FixedZone("Bogota", -5*3600)
	// Sunday 2026-12-20 10:00 → Monday 2026-12-14 06:00.
	if got := domain.WeeklySlot(time.Date(2026, 12, 20, 10, 0, 0, 0, bog), bog); !got.Equal(time.Date(2026, 12, 14, 6, 0, 0, 0, bog)) {
		t.Errorf("sunday slot %v", got)
	}
	// Monday 05:59 is still last week's slot; 06:00 is this week's.
	if got := domain.WeeklySlot(time.Date(2026, 12, 21, 5, 59, 0, 0, bog), bog); !got.Equal(time.Date(2026, 12, 14, 6, 0, 0, 0, bog)) {
		t.Errorf("monday early slot %v", got)
	}
	if got := domain.WeeklySlot(time.Date(2026, 12, 21, 6, 0, 0, 0, bog), bog); !got.Equal(time.Date(2026, 12, 21, 6, 0, 0, 0, bog)) {
		t.Errorf("monday slot %v", got)
	}
}

func TestDailySlot(t *testing.T) {
	loc := time.FixedZone("Bogota", -5*3600)
	for _, c := range []struct{ now, want time.Time }{
		{time.Date(2026, 12, 23, 9, 0, 0, 0, loc), time.Date(2026, 12, 23, 7, 0, 0, 0, loc)},
		{time.Date(2026, 12, 23, 7, 0, 0, 0, loc), time.Date(2026, 12, 23, 7, 0, 0, 0, loc)},
		{time.Date(2026, 12, 23, 6, 59, 0, 0, loc), time.Date(2026, 12, 22, 7, 0, 0, 0, loc)},
		{time.Date(2027, 1, 1, 3, 0, 0, 0, loc), time.Date(2026, 12, 31, 7, 0, 0, 0, loc)},
		{time.Date(2026, 12, 23, 13, 30, 0, 0, time.UTC), time.Date(2026, 12, 23, 7, 0, 0, 0, loc)}, // 08:30 in Bogota
	} {
		if got := domain.DailySlot(c.now, loc); !got.Equal(c.want) {
			t.Errorf("DailySlot(%v) = %v, want %v", c.now, got, c.want)
		}
	}
}
