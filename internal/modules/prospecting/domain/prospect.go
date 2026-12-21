// Package domain holds the prospecting model (ADR-0045): the businesses found on Google Places
// that could use Booka, how good a prospect each one is and what the platform administrator did
// with it.
//
// Rules (enforced by depguard): no imports from application, infrastructure, interfaces or other
// modules.
package domain

import (
	"errors"
	"math"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Status is what the administrator did with a prospect.
type Status string

// Statuses (D9).
const (
	StatusNew          Status = "NEW"
	StatusInteresting  Status = "INTERESTING"
	StatusContacted    Status = "CONTACTED"
	StatusCustomer     Status = "CUSTOMER"
	StatusDiscarded    Status = "DISCARDED"
	StatusDoNotContact Status = "DO_NOT_CONTACT"
)

// ErrInvalidStatus is an unknown status.
var ErrInvalidStatus = errors.New("prospecting: invalid status")

// ParseStatus validates a status.
func ParseStatus(s string) (Status, error) {
	switch st := Status(s); st {
	case StatusNew, StatusInteresting, StatusContacted, StatusCustomer, StatusDiscarded, StatusDoNotContact:
		return st, nil
	}
	return "", ErrInvalidStatus
}

// AIUse is whether the business already answers with an AI agent; Google cannot tell, so the
// administrator marks it after looking (D9).
type AIUse string

// AI uses.
const (
	AIUnknown AIUse = "UNKNOWN"
	AIYes     AIUse = "YES"
	AINo      AIUse = "NO"
)

// ErrInvalidAIUse is an unknown AI use.
var ErrInvalidAIUse = errors.New("prospecting: invalid AI use")

// ParseAIUse validates an AI use.
func ParseAIUse(s string) (AIUse, error) {
	switch a := AIUse(s); a {
	case AIUnknown, AIYes, AINo:
		return a, nil
	}
	return "", ErrInvalidAIUse
}

// WebsiteKind classifies the website Google has for a business.
type WebsiteKind string

// Website kinds.
const (
	WebsiteUnknown    WebsiteKind = "UNKNOWN" // not detailed yet
	WebsiteNone       WebsiteKind = "NONE"
	WebsiteSocial     WebsiteKind = "SOCIAL"     // Instagram, Facebook, TikTok, Linktree
	WebsiteWhatsApp   WebsiteKind = "WHATSAPP"   // a wa.me link
	WebsiteCompetitor WebsiteKind = "COMPETITOR" // a booking system of another company
	WebsiteBooka      WebsiteKind = "BOOKA"      // already a Booka page
	WebsiteOwn        WebsiteKind = "OWN"        // its own website
)

var (
	socialHosts   = []string{"instagram.com", "facebook.com", "fb.com", "fb.me", "tiktok.com", "linktr.ee", "linkin.bio", "beacons.ai", "x.com", "twitter.com"}
	whatsAppHosts = []string{"wa.me", "whatsapp.com", "wa.link"}
	// competitorHosts are booking systems for salons and barbershops; the list grows as the
	// sweeps show new ones.
	competitorHosts = []string{
		"booksy.com", "fresha.com", "agendapro.com", "setmore.com", "simplybook.me", "calendly.com",
		"vagaro.com", "treatwell.com", "reservio.com", "bookla.com", "weibook.co", "goldie.app",
		"squareup.com", "square.site", "timify.com", "appointy.com", "styleseat.com", "zenoti.com",
		"koibox.cloud", "bewe.co", "agendaweb.co", "turnosweb.com", "citaplanner.com",
	}
	bookaHosts = []string{"booka.com.co"}
)

// ClassifyWebsite tells what kind of website a URL is ("" is NONE).
func ClassifyWebsite(raw string) WebsiteKind {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return WebsiteNone
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return WebsiteOwn
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case hostIn(host, bookaHosts):
		return WebsiteBooka
	case hostIn(host, whatsAppHosts):
		return WebsiteWhatsApp
	case hostIn(host, socialHosts):
		return WebsiteSocial
	case hostIn(host, competitorHosts):
		return WebsiteCompetitor
	}
	return WebsiteOwn
}

func hostIn(host string, list []string) bool {
	for _, h := range list {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// GoogleStatus is the business status Google reports.
const (
	GoogleOperational       = "OPERATIONAL"
	GoogleClosedTemporarily = "CLOSED_TEMPORARILY"
	GoogleClosedPermanently = "CLOSED_PERMANENTLY"
)

// Details are the data Google gives of a place (Place Details, Enterprise fields).
type Details struct {
	Name         string
	Address      string
	Phone        string // E.164, "" when Google has none or it is not valid
	Website      string
	Rating       float64 // 0 when it has no rating
	RatingsCount int
	HasHours     bool
	GoogleStatus string
	MapsURL      string
	Lat, Lng     float64
	PrimaryType  string
}

// Prospect is a business found on Google Places.
type Prospect struct {
	ID          uuid.UUID
	PlaceID     string
	City        string // city key (Cali)
	Category    string // category key of the query that found it first
	Details     Details
	WebsiteKind WebsiteKind
	InBooka     bool // the same phone or name and city as a Booka business: hidden
	Score       int
	Reasons     []string
	Status      Status
	AIUse       AIUse
	FirstSeenAt time.Time
	LastSeenAt  time.Time
	DetailsAt   *time.Time
	UpdatedAt   time.Time
	UpdatedBy   *uuid.UUID
}

// Detailed reports whether the Google details were loaded.
func (p Prospect) Detailed() bool { return p.DetailsAt != nil }

// Closed reports whether Google says the business closed for good (hidden from the list).
func (p Prospect) Closed() bool { return p.Details.GoogleStatus == GoogleClosedPermanently }

// Reasons of the score, shown to the administrator (stable codes).
const (
	ReasonNoWebsite         = "NO_WEBSITE"
	ReasonSocialWebsite     = "SOCIAL_WEBSITE"
	ReasonWhatsAppWebsite   = "WHATSAPP_WEBSITE"
	ReasonOwnWebsite        = "OWN_WEBSITE"
	ReasonCompetitor        = "USES_COMPETITOR"
	ReasonReviews           = "MANY_REVIEWS"
	ReasonGoodRating        = "GOOD_RATING"
	ReasonHours             = "PUBLISHED_HOURS"
	ReasonNoPhone           = "NO_PHONE"
	ReasonClosedTemporarily = "CLOSED_TEMPORARILY"
)

// Score rates how good a prospect a business is (0–100) and says why (D7 of the plan):
// no website or only a social network or WhatsApp link (customers but no booking system),
// many reviews (customers), a good rating and published hours raise it; a competitor's booking
// system, no phone or a temporary closure lower it.
func Score(d Details, kind WebsiteKind) (int, []string) {
	score := 0
	var why []string
	switch kind {
	case WebsiteNone:
		score += 35
		why = append(why, ReasonNoWebsite)
	case WebsiteSocial:
		score += 25
		why = append(why, ReasonSocialWebsite)
	case WebsiteWhatsApp:
		score += 25
		why = append(why, ReasonWhatsAppWebsite)
	case WebsiteOwn:
		score += 10
		why = append(why, ReasonOwnWebsite)
	case WebsiteCompetitor, WebsiteBooka:
		score -= 40
		why = append(why, ReasonCompetitor)
	case WebsiteUnknown:
	}
	if d.RatingsCount > 0 {
		// 10 reviews ≈ 8, 100 ≈ 17, 300+ = 25.
		pts := int(math.Round(25 * math.Log10(float64(d.RatingsCount)+1) / math.Log10(301)))
		score += min(pts, 25)
		if d.RatingsCount >= 30 {
			why = append(why, ReasonReviews)
		}
	}
	if d.Rating >= 4.3 {
		score += 10
		why = append(why, ReasonGoodRating)
	}
	if d.HasHours {
		score += 5
		why = append(why, ReasonHours)
	}
	if d.Phone == "" {
		score -= 20
		why = append(why, ReasonNoPhone)
	} else {
		score += 25
	}
	if d.GoogleStatus == GoogleClosedTemporarily {
		score -= 30
		why = append(why, ReasonClosedTemporarily)
	}
	return max(0, min(score, 100)), why
}

// Apply stores the details of Google on the prospect and scores it.
func (p *Prospect) Apply(d Details, inBooka bool, now time.Time) {
	p.Details = d
	p.WebsiteKind = ClassifyWebsite(d.Website)
	p.InBooka = inBooka || p.WebsiteKind == WebsiteBooka
	p.Score, p.Reasons = Score(d, p.WebsiteKind)
	t := now
	p.DetailsAt = &t
}

// NormalizePhone turns a phone Google gives ("+57 315 1234567", "315 1234567") into E.164 for
// Colombia; "" when it is not a plausible number.
func NormalizePhone(international, national string) string {
	digits := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			if r >= '0' && r <= '9' {
				b.WriteRune(r)
			}
		}
		return b.String()
	}
	if d := digits(international); strings.HasPrefix(strings.TrimSpace(international), "+") && len(d) >= 8 && len(d) <= 15 {
		return "+" + d
	}
	if d := strings.TrimPrefix(digits(national), "0"); len(d) == 10 || len(d) == 7 {
		if len(d) == 7 { // an old landline without the area code: not dialable from a mobile
			return ""
		}
		return "+57" + d
	}
	return ""
}

// TelLink is the link that dials the phone.
func TelLink(phone string) string {
	if phone == "" {
		return ""
	}
	return "tel:" + phone
}

// WhatsAppLink opens an empty chat with the phone in the administrator's own WhatsApp (D4: Booka
// sends nothing). Only mobiles (+57 3…) have WhatsApp in Colombia; other countries are offered
// as they are.
func WhatsAppLink(phone string) string {
	if phone == "" || (strings.HasPrefix(phone, "+57") && !strings.HasPrefix(phone, "+573")) {
		return ""
	}
	return "https://wa.me/" + strings.TrimPrefix(phone, "+")
}

// NormalizeName folds a business name for comparing it with the Booka businesses: lowercase,
// without accents, punctuation or the words every salon uses.
func NormalizeName(s string) string {
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	folded, _, err := transform.String(t, strings.ToLower(s))
	if err != nil {
		folded = strings.ToLower(s)
	}
	var words []string
	for _, w := range strings.FieldsFunc(folded, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		switch w {
		case "barberia", "barber", "barbershop", "shop", "peluqueria", "salon", "spa", "de", "la", "el", "y", "&":
			continue
		}
		words = append(words, w)
	}
	return strings.Join(words, " ")
}
