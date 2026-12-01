package application

import (
	"context"
	"encoding/base64"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	bizcontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	catalog "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/contract"
)

// Public search limits (T4.6).
const (
	MaxPublicLimit     = 50
	DefaultPublicLimit = 20
	minQueryLength     = 2
	maxQueryLength     = 60
	// maxScanRounds bounds how many candidate batches one page may examine when many active
	// businesses are not entitled (expired demos); the page then ends early with a cursor.
	maxScanRounds = 5
	// Near search (ADR-0030): radius in kilometers.
	DefaultRadiusKm = 10
	MaxRadiusKm     = 50
)

// Search field codes.
const (
	CodeInvalidQuery  = "INVALID_QUERY"
	CodeInvalidCursor = "INVALID_CURSOR"
	CodeInvalidLimit  = "INVALID_LIMIT"
	// CodeInvalidRadius: radiusKm out of 1..50, or without lat and lng.
	CodeInvalidRadius = "INVALID_RADIUS"
)

// SearchFilter selects candidate businesses for the public search: ACTIVE, of one city by name,
// or (Near, ADR-0030) within RadiusMeters of a point, nearest first, in any city unless CityID
// is set.
type SearchFilter struct {
	CityID    uuid.UUID // uuid.Nil = any (near search only)
	NameLike  string    // LIKE pattern with wildcards escaped; "" = any
	TypeKey   string    // only businesses of this active type; "" = any
	AfterName string    // keyset by name: lower(name) of the last item seen ("" = from the start)
	AfterID   uuid.UUID
	Limit     int

	Near          bool
	Latitude      float64
	Longitude     float64
	RadiusMeters  float64
	AfterDistance float64 // keyset by distance (with AfterID; AfterID == uuid.Nil = from the start)
}

// SearchHit is a candidate with its keyset sort key: lower(name) as PostgreSQL computes it, or
// its distance in meters to the point of a near search.
type SearchHit struct {
	Business *domain.Business
	SortName string
	Distance float64
}

// SearchQuery is a public search request.
type SearchQuery struct {
	CityID uuid.UUID
	Text   string
	// Type is the key of a business type ("" = any; 2026-11-28); an unknown or inactive one
	// finds nothing.
	Type   string
	Cursor string
	Limit  int
	// Latitude and Longitude (both or neither, ADR-0030) search near that point instead of by
	// city, within RadiusKm (0 = DefaultRadiusKm); CityID then only narrows it.
	Latitude, Longitude *float64
	RadiusKm            int
}

// SearchPublic lists the businesses customers can book in a city: ACTIVE, entitled (demo
// running or paid, ADR-0018) and with something to book (T5.7: an ACTIVE service performed by a
// bookable professional), ordered by name. next is the cursor of the following page ("" when
// there are no more). A city without such businesses (or unknown) gives an empty list.
func (s *Service) SearchPublic(ctx context.Context, q SearchQuery) (items []*domain.Business, next string, err error) {
	hits, next, err := s.SearchHits(ctx, q)
	return businesses(hits), next, err
}

// SearchHits is SearchPublic with each business's sort key; in a near search (ADR-0030) the
// businesses come nearest first, with their distance in meters.
func (s *Service) SearchHits(ctx context.Context, q SearchQuery) (hits []SearchHit, next string, err error) {
	var verr ValidationError
	f := SearchFilter{CityID: q.CityID, Limit: q.Limit}
	switch {
	case q.Latitude != nil || q.Longitude != nil:
		if q.Latitude == nil || q.Longitude == nil || !validCoordinates(*q.Latitude, *q.Longitude) {
			verr.add("coordinates", CodeInvalidCoordinates)
			break
		}
		f.Near, f.Latitude, f.Longitude = true, *q.Latitude, *q.Longitude
		radius := q.RadiusKm
		if radius == 0 {
			radius = DefaultRadiusKm
		}
		if radius < 1 || radius > MaxRadiusKm {
			verr.add("radiusKm", CodeInvalidRadius)
		}
		f.RadiusMeters = float64(radius) * 1000
	case q.RadiusKm != 0:
		verr.add("radiusKm", CodeInvalidRadius)
	case q.CityID == uuid.Nil:
		verr.add("cityId", CodeRequired)
	}
	if text := strings.TrimSpace(q.Text); text != "" {
		if n := utf8.RuneCountInString(text); n < minQueryLength || n > maxQueryLength {
			verr.add("q", CodeInvalidQuery)
		}
		f.NameLike = "%" + escapeLike(text) + "%"
	}
	if q.Type != "" {
		k, err := domain.ParseTypeKey(q.Type)
		if err != nil {
			verr.add("type", CodeInvalidType)
		}
		f.TypeKey = k
	}
	if q.Cursor != "" {
		var ok bool
		if f.Near {
			f.AfterDistance, f.AfterID, ok = decodeNearCursor(q.Cursor)
		} else {
			f.AfterName, f.AfterID, ok = decodeCursor(q.Cursor)
		}
		if !ok {
			verr.add("cursor", CodeInvalidCursor)
		}
	}
	switch {
	case q.Limit == 0:
		f.Limit = DefaultPublicLimit
	case q.Limit < 1 || q.Limit > MaxPublicLimit:
		verr.add("limit", CodeInvalidLimit)
	}
	if err := verr.orNil(); err != nil {
		return nil, "", err
	}

	want := f.Limit
	f.Limit = want + 1 // one extra visible item tells whether there is a next page
	var last SearchHit // last candidate examined (hits: the visible ones, in order)
	for round := 0; round < maxScanRounds && len(hits) <= want; round++ {
		var batch []SearchHit
		err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
			batch, err = tx.SearchActive(ctx, f)
			return err
		})
		if err != nil {
			return nil, "", err
		}
		ids := make([]uuid.UUID, len(batch))
		for i, h := range batch {
			ids[i] = h.Business.ID()
		}
		entitled, err := s.entitlements.EntitledAmong(ctx, ids)
		if err != nil {
			return nil, "", err
		}
		offered, err := s.offered(ctx, ids)
		if err != nil {
			return nil, "", err
		}
		for _, h := range batch {
			last = h
			if entitled[h.Business.ID()] && offered(h.Business.ID()) {
				hits = append(hits, h)
				if len(hits) > want {
					break
				}
			}
		}
		if len(batch) < f.Limit && len(hits) <= want {
			return hits, "", nil // candidates exhausted
		}
		f.AfterName, f.AfterDistance, f.AfterID = last.SortName, last.Distance, last.Business.ID()
	}
	if len(hits) > want {
		hits = hits[:want]
		return hits, encodeCursorOf(hits[want-1], f.Near), nil
	}
	// Scan budget spent with a partial page: continue after the last candidate examined.
	return hits, encodeCursorOf(last, f.Near), nil
}

func validCoordinates(lat, lng float64) bool {
	return !math.IsNaN(lat) && !math.IsNaN(lng) && lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
}

func businesses(hits []SearchHit) []*domain.Business {
	out := make([]*domain.Business, len(hits))
	for i, h := range hits {
		out[i] = h.Business
	}
	return out
}

// GetPublic returns a business customers can see, by slug; ErrNotFound if it does not exist,
// is not ACTIVE or is not entitled (no difference is revealed).
func (s *Service) GetPublic(ctx context.Context, rawSlug string) (*domain.Business, error) {
	slug, err := domain.ParseSlug(strings.ToLower(rawSlug))
	if err != nil {
		return nil, ErrNotFound
	}
	var b *domain.Business
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		b, err = tx.BusinessBySlug(ctx, slug)
		return err
	})
	if err != nil {
		return nil, err
	}
	if b.Status() != domain.StatusActive {
		return nil, ErrNotFound
	}
	ok, err := s.entitlements.Entitled(ctx, b.ID())
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	return b, nil
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func encodeCursorOf(h SearchHit, near bool) string {
	if near {
		return encodeNearCursor(h)
	}
	return encodeCursor(h)
}

// Near cursor: base64url of "@distance\x00id". Each mode parses only its own cursors: a name
// cursor given to a near search fails the number parse (INVALID_CURSOR).
func encodeNearCursor(h SearchHit) string {
	return base64.RawURLEncoding.EncodeToString([]byte("@" + strconv.FormatFloat(h.Distance, 'g', -1, 64) + "\x00" + h.Business.ID().String()))
}

func decodeNearCursor(c string) (distance float64, id uuid.UUID, ok bool) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil || len(raw) > 80 {
		return 0, uuid.Nil, false
	}
	d, rawID, found := strings.Cut(string(raw), "\x00")
	d, isNear := strings.CutPrefix(d, "@")
	if !found || !isNear {
		return 0, uuid.Nil, false
	}
	if distance, err = strconv.ParseFloat(d, 64); err != nil || math.IsNaN(distance) || distance < 0 {
		return 0, uuid.Nil, false
	}
	if id, err = uuid.Parse(rawID); err != nil {
		return 0, uuid.Nil, false
	}
	return distance, id, true
}

// Cursor: base64url of "sort name\x00id". Opaque to clients.
func encodeCursor(h SearchHit) string {
	return base64.RawURLEncoding.EncodeToString([]byte(h.SortName + "\x00" + h.Business.ID().String()))
}

func decodeCursor(c string) (name string, id uuid.UUID, ok bool) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil || len(raw) > 4*domain.MaxNameLength+40 {
		return "", uuid.Nil, false
	}
	name, rawID, found := strings.Cut(string(raw), "\x00")
	if !found || name == "" || !utf8.ValidString(name) {
		return "", uuid.Nil, false
	}
	id, err = uuid.Parse(rawID)
	if err != nil {
		return "", uuid.Nil, false
	}
	return name, id, true
}

// Now is the service's clock (the handlers compute each business's local day with it).
func (s *Service) Now() time.Time { return s.clock.Now() }

// SetOfferings plugs the catalog's Offerings into the public search (composition root only,
// before serving: catalog itself depends on this service). Without it every entitled business
// is listed.
func (s *Service) SetOfferings(o catalog.Offerings) { s.offerings = o }

func (s *Service) offered(ctx context.Context, ids []uuid.UUID) (func(uuid.UUID) bool, error) {
	if s.offerings == nil {
		return func(uuid.UUID) bool { return true }, nil
	}
	m, err := s.offerings.BookableAmong(ctx, ids)
	if err != nil {
		return nil, err
	}
	return func(id uuid.UUID) bool { return m[id] }, nil
}

// PublicBusinessID implements contract.PublicDirectory.
func (s *Service) PublicBusinessID(ctx context.Context, slug string) (uuid.UUID, error) {
	b, err := s.GetPublic(ctx, slug)
	if errors.Is(err, ErrNotFound) {
		return uuid.Nil, bizcontract.ErrBusinessNotFound
	}
	if err != nil {
		return uuid.Nil, err
	}
	return b.ID(), nil
}

// PublicBookingPolicy implements the businesses contract PublicBooking (T6.2): the booking
// policy and time zone of a business customers can see.
func (s *Service) PublicBookingPolicy(ctx context.Context, slug string) (bizcontract.BookingPolicy, error) {
	b, err := s.GetPublic(ctx, slug)
	if errors.Is(err, ErrNotFound) {
		return bizcontract.BookingPolicy{}, bizcontract.ErrBusinessNotFound
	}
	if err != nil {
		return bizcontract.BookingPolicy{}, err
	}
	return bookingPolicyOf(b), nil
}

// PublicBookingPolicyOf implements the businesses contract PublicBooking by id (T6.3): same
// visibility rules as the public detail (ACTIVE and entitled).
func (s *Service) PublicBookingPolicyOf(ctx context.Context, businessID uuid.UUID) (bizcontract.BookingPolicy, error) {
	var b *domain.Business
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		b, err = tx.BusinessByID(ctx, businessID)
		return err
	})
	if err == nil && b.Status() != domain.StatusActive {
		err = ErrNotFound
	}
	if err == nil {
		var ok bool
		if ok, err = s.entitlements.Entitled(ctx, b.ID()); err == nil && !ok {
			err = ErrNotFound
		}
	}
	if errors.Is(err, ErrNotFound) {
		return bizcontract.BookingPolicy{}, bizcontract.ErrBusinessNotFound
	}
	if err != nil {
		return bizcontract.BookingPolicy{}, err
	}
	return bookingPolicyOf(b), nil
}

// BookingPolicyOf implements the businesses contract PublicBooking for the staff (T6.4): any
// existing business, visible or not.
func (s *Service) BookingPolicyOf(ctx context.Context, businessID uuid.UUID) (bizcontract.BookingPolicy, error) {
	var b *domain.Business
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		b, err = tx.BusinessByID(ctx, businessID)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return bizcontract.BookingPolicy{}, bizcontract.ErrBusinessNotFound
	}
	if err != nil {
		return bizcontract.BookingPolicy{}, err
	}
	return bookingPolicyOf(b), nil
}

// BusinessSummaries implements the businesses contract PublicBooking (T6.5).
func (s *Service) BusinessSummaries(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bizcontract.BusinessSummary, error) {
	out := map[uuid.UUID]bizcontract.BusinessSummary{}
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		for _, id := range ids {
			if _, done := out[id]; done {
				continue
			}
			b, err := tx.BusinessByID(ctx, id)
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			sum := bizcontract.BusinessSummary{
				ID: b.ID(), Name: b.Name(), Slug: string(b.Slug()), TimeZone: b.TimeZone(), Status: string(b.Status()),
				AddressLine: b.Location().AddressLine, ContactPhone: b.ContactPhone(), CreatedAt: b.CreatedAt(),
			}
			if c := b.Location().Coordinates; c != nil {
				lat, lng := c.Lat, c.Lng
				sum.Latitude, sum.Longitude = &lat, &lng
			}
			out[id] = sum
		}
		return nil
	})
	return out, err
}

func bookingPolicyOf(b *domain.Business) bizcontract.BookingPolicy {
	p, r := b.Policy(), b.Reminders()
	return bizcontract.BookingPolicy{
		BusinessID: b.ID(), TimeZone: b.TimeZone(), SlotIntervalMinutes: p.SlotIntervalMinutes,
		BufferMinutes: p.BufferMinutes, MinLeadMinutes: p.MinLeadMinutes, MaxAdvanceDays: p.MaxAdvanceDays,
		CancellationCutoffHours: p.CancellationCutoffHours, RescheduleCutoffHours: p.RescheduleCutoffHours,
		MaxCustomerReschedules: p.MaxCustomerReschedules, RemindersEnabled: r.Enabled, ReminderHoursBefore: r.HoursBefore,
		Inactive: b.Status() == domain.StatusInactive,
	}
}
