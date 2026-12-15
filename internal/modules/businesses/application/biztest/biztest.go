// Package biztest provides in-memory test doubles for the businesses use cases.
package biztest

import (
	"bytes"
	"context"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	geography "github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/contract"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// Store is an in-memory application.Store: a transaction works on a copy committed only when
// fn succeeds. Businesses are stored by pointer copies so callers cannot mutate them.
type Store struct {
	mu         sync.Mutex
	businesses map[uuid.UUID]domain.Business
	keys       map[creationKey]keyRow
	typeKeys   map[uuid.UUID][]string
	types      map[string]domain.BusinessType
	setups     map[uuid.UUID]time.Time   // the stamped setups (task M3)
	favorites  map[favoriteKey]time.Time // ADR-0031
	Audit      []audit.Entry
}

type favoriteKey struct{ user, business uuid.UUID }

type creationKey struct {
	user uuid.UUID
	key  string
}

type keyRow struct {
	fingerprint string
	business    uuid.UUID
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{businesses: map[uuid.UUID]domain.Business{}, keys: map[creationKey]keyRow{}, typeKeys: map[uuid.UUID][]string{}, types: SeedTypes(),
		setups: map[uuid.UUID]time.Time{}, favorites: map[favoriteKey]time.Time{}}
}

// Count returns the number of stored businesses.
func (s *Store) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.businesses)
}

// AuditActions lists the audited actions in order.
func (s *Store) AuditActions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, len(s.Audit))
	for i, e := range s.Audit {
		out[i] = e.Action
	}
	return out
}

// WithinTx implements application.Store.
func (s *Store) WithinTx(ctx context.Context, fn func(context.Context, application.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := &tx{businesses: maps.Clone(s.businesses), keys: maps.Clone(s.keys), typeKeys: maps.Clone(s.typeKeys), types: maps.Clone(s.types),
		setups: maps.Clone(s.setups), favorites: maps.Clone(s.favorites)}
	if err := fn(ctx, t); err != nil {
		return err
	}
	s.businesses, s.keys, s.typeKeys, s.types, s.setups = t.businesses, t.keys, t.typeKeys, t.types, t.setups
	s.favorites = t.favorites
	s.Audit = append(s.Audit, t.audit...)
	return nil
}

type tx struct {
	businesses map[uuid.UUID]domain.Business
	keys       map[creationKey]keyRow
	typeKeys   map[uuid.UUID][]string
	types      map[string]domain.BusinessType
	setups     map[uuid.UUID]time.Time
	favorites  map[favoriteKey]time.Time
	audit      []audit.Entry
}

// LockFavorites implements application.Tx (the store's mutex already serializes).
func (t *tx) LockFavorites(context.Context, uuid.UUID) error { return nil }

// IsFavorite implements application.Tx.
func (t *tx) IsFavorite(_ context.Context, userID, businessID uuid.UUID) (bool, error) {
	_, ok := t.favorites[favoriteKey{userID, businessID}]
	return ok, nil
}

// CountFavorites implements application.Tx.
func (t *tx) CountFavorites(_ context.Context, userID uuid.UUID) (int, error) {
	n := 0
	for k := range t.favorites {
		if k.user == userID {
			n++
		}
	}
	return n, nil
}

// InsertFavorite implements application.Tx.
func (t *tx) InsertFavorite(_ context.Context, userID, businessID uuid.UUID, now time.Time) error {
	if _, ok := t.businesses[businessID]; !ok {
		return application.ErrNotFound // the foreign key
	}
	if _, ok := t.favorites[favoriteKey{userID, businessID}]; !ok {
		t.favorites[favoriteKey{userID, businessID}] = now
	}
	return nil
}

// DeleteFavorite implements application.Tx.
func (t *tx) DeleteFavorite(_ context.Context, userID, businessID uuid.UUID) error {
	delete(t.favorites, favoriteKey{userID, businessID})
	return nil
}

// Favorites implements application.Tx: newest first, then by business id.
func (t *tx) Favorites(_ context.Context, userID uuid.UUID, limit int) ([]application.FavoriteRow, error) {
	var out []application.FavoriteRow
	for k, at := range t.favorites {
		if b, ok := t.businesses[k.business]; ok && k.user == userID {
			out = append(out, application.FavoriteRow{Business: t.view(b), FavoritedAt: at})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].FavoritedAt.Equal(out[j].FavoritedAt) {
			return out[i].FavoritedAt.After(out[j].FavoritedAt)
		}
		return less(out[i].Business.ID(), out[j].Business.ID())
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// CountFavoritesOfBusiness implements application.Tx.
func (t *tx) CountFavoritesOfBusiness(_ context.Context, businessID uuid.UUID) (int, error) {
	n := 0
	for k := range t.favorites {
		if k.business == businessID {
			n++
		}
	}
	return n, nil
}

func (t *tx) LockImages(_ context.Context, id uuid.UUID) (domain.Images, error) {
	b, ok := t.businesses[id]
	if !ok {
		return domain.Images{}, application.ErrNotFound
	}
	return b.Images(), nil
}

func (t *tx) SetImages(_ context.Context, id uuid.UUID, img domain.Images, now time.Time) error {
	b := t.businesses[id]
	b.SetImages(img, now)
	t.businesses[id] = b
	return nil
}

func (t *tx) ClaimCreationKey(_ context.Context, userID uuid.UUID, key, fingerprint string, _ time.Time) (bool, error) {
	k := creationKey{userID, key}
	if _, ok := t.keys[k]; ok {
		return false, nil
	}
	t.keys[k] = keyRow{fingerprint: fingerprint}
	return true, nil
}

func (t *tx) CreationKeyOf(_ context.Context, userID uuid.UUID, key string) (string, uuid.UUID, error) {
	r, ok := t.keys[creationKey{userID, key}]
	if !ok {
		return "", uuid.Nil, application.ErrNotFound
	}
	return r.fingerprint, r.business, nil
}

func (t *tx) SetCreationKeyBusiness(_ context.Context, userID uuid.UUID, key string, businessID uuid.UUID) error {
	k := creationKey{userID, key}
	r := t.keys[k]
	r.business = businessID
	t.keys[k] = r
	return nil
}

func (t *tx) InsertBusiness(_ context.Context, b *domain.Business) error {
	for _, o := range t.businesses {
		if o.Slug() == b.Slug() {
			return application.ErrSlugTaken
		}
	}
	t.businesses[b.ID()] = *b
	t.typeKeys[b.ID()] = b.TypeKeys()
	return nil
}

func (t *tx) UpdateBusiness(_ context.Context, b *domain.Business) error {
	t.businesses[b.ID()] = *b
	return nil
}

func (t *tx) BusinessByID(_ context.Context, id uuid.UUID) (*domain.Business, error) {
	b, ok := t.businesses[id]
	if !ok {
		return nil, application.ErrNotFound
	}
	return t.view(b), nil
}

func (t *tx) BusinessBySlug(_ context.Context, slug domain.Slug) (*domain.Business, error) {
	for _, b := range t.businesses {
		if b.Slug() == slug {
			return t.view(b), nil
		}
	}
	return nil, application.ErrNotFound
}

func (t *tx) SlugTaken(_ context.Context, slug domain.Slug) (bool, error) {
	for _, b := range t.businesses {
		if b.Slug() == slug {
			return true, nil
		}
	}
	return false, nil
}

func (t *tx) ListBusinesses(_ context.Context, f application.ListFilter) ([]*domain.Business, error) {
	var out []*domain.Business
	for _, b := range t.businesses {
		if (f.Status == "" || b.Status() == f.Status) && (f.CityID == uuid.Nil || b.Location().CityID == f.CityID) &&
			(f.After == uuid.Nil || less(f.After, b.ID())) {
			out = append(out, t.view(b))
		}
	}
	sort.Slice(out, func(i, j int) bool { return less(out[i].ID(), out[j].ID()) })
	if len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

func (t *tx) SearchActive(_ context.Context, f application.SearchFilter) ([]application.SearchHit, error) {
	if f.Near {
		return t.searchNear(f), nil
	}
	var out []application.SearchHit
	for _, b := range t.businesses {
		key := strings.ToLower(b.Name())
		if b.Status() != domain.StatusActive || b.Location().CityID != f.CityID {
			continue
		}
		if f.NameLike != "" && !strings.Contains(key, strings.ToLower(unescapeLike(strings.Trim(f.NameLike, "%")))) {
			continue
		}
		if f.TypeKey != "" && (!slices.Contains(t.typeKeys[b.ID()], f.TypeKey) || !t.types[f.TypeKey].Active) {
			continue
		}
		if f.AfterName != "" && (key < f.AfterName || (key == f.AfterName && !less(f.AfterID, b.ID()))) {
			continue
		}
		out = append(out, application.SearchHit{Business: t.view(b), SortName: key})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortName != out[j].SortName {
			return out[i].SortName < out[j].SortName
		}
		return less(out[i].Business.ID(), out[j].Business.ID())
	})
	if len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}

// searchNear is the near search (ADR-0030) with the haversine distance (PostGIS uses the
// spheroid: close enough for the fake).
func (t *tx) searchNear(f application.SearchFilter) []application.SearchHit {
	var out []application.SearchHit
	for _, b := range t.businesses {
		c := b.Location().Coordinates
		if b.Status() != domain.StatusActive || c == nil || (f.CityID != uuid.Nil && b.Location().CityID != f.CityID) {
			continue
		}
		if f.NameLike != "" && !strings.Contains(strings.ToLower(b.Name()), strings.ToLower(unescapeLike(strings.Trim(f.NameLike, "%")))) {
			continue
		}
		if f.TypeKey != "" && (!slices.Contains(t.typeKeys[b.ID()], f.TypeKey) || !t.types[f.TypeKey].Active) {
			continue
		}
		d := Haversine(f.Latitude, f.Longitude, c.Lat, c.Lng)
		if d > f.RadiusMeters {
			continue
		}
		if f.AfterID != uuid.Nil && (d < f.AfterDistance || (d == f.AfterDistance && !less(f.AfterID, b.ID()))) {
			continue
		}
		out = append(out, application.SearchHit{Business: t.view(b), SortName: strings.ToLower(b.Name()), Distance: d})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Distance != out[j].Distance {
			return out[i].Distance < out[j].Distance
		}
		return less(out[i].Business.ID(), out[j].Business.ID())
	})
	if len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out
}

// Haversine is the great-circle distance in meters between two points.
func Haversine(lat1, lng1, lat2, lng2 float64) float64 {
	const earth = 6371008.8
	rad := math.Pi / 180
	dLat, dLng := (lat2-lat1)*rad, (lng2-lng1)*rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earth * math.Asin(math.Sqrt(a))
}

func unescapeLike(s string) string {
	return strings.NewReplacer(`\\`, `\`, `\%`, `%`, `\_`, `_`).Replace(s)
}

// Entitlements answers from a set of entitled businesses (everything entitled when All).
type Entitlements struct {
	All bool
	IDs map[uuid.UUID]bool
}

// Entitled implements subscriptions contract Entitlements.
func (e Entitlements) Entitled(_ context.Context, id uuid.UUID) (bool, error) {
	return e.All || e.IDs[id], nil
}

// EntitledAmong implements subscriptions contract Entitlements.
func (e Entitlements) EntitledAmong(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		if e.All || e.IDs[id] {
			out[id] = true
		}
	}
	return out, nil
}

func less(a, b uuid.UUID) bool { return bytes.Compare(a[:], b[:]) < 0 }

func (t *tx) AppendAudit(_ context.Context, e *audit.Entry) error {
	t.audit = append(t.audit, *e)
	return nil
}

// Places resolves cities from a map (geography contract).
type Places map[uuid.UUID]geography.Place

// PlaceOfCity implements geography.Places.
func (p Places) PlaceOfCity(_ context.Context, id uuid.UUID) (geography.Place, error) {
	pl, ok := p[id]
	if !ok {
		return geography.Place{}, geography.ErrCityNotFound
	}
	return pl, nil
}

// Members records AddMember calls; Err makes them fail.
type Members struct {
	Err   error
	Added []identity.Membership
}

// AddMember implements identity.MemberAdder.
func (m *Members) AddMember(_ context.Context, _ identity.Principal, businessID uuid.UUID, _ string, role identity.Role) (uuid.UUID, error) {
	if m.Err != nil {
		return uuid.Nil, m.Err
	}
	m.Added = append(m.Added, identity.Membership{BusinessID: businessID, Role: role})
	return uuid.Must(uuid.NewV7()), nil
}

// Authorizer allows principals flagged IsPlatformAdmin, and business roles from Memberships
// (user → memberships), mirroring the identity authorizer.
type Authorizer struct {
	Memberships map[uuid.UUID][]identity.Membership
}

// RequirePlatformAdmin implements application.Authorizer.
func (Authorizer) RequirePlatformAdmin(_ context.Context, p identity.Principal) error {
	return identity.CheckPlatformAdmin(p)
}

// RequireBusinessRole implements application.Authorizer.
func (a Authorizer) RequireBusinessRole(_ context.Context, p identity.Principal, businessID uuid.UUID, allowed ...identity.Role) (identity.Role, error) {
	if identity.CheckPlatformAdmin(p) == nil && businessID != uuid.Nil {
		return identity.RoleOwner, nil
	}
	return identity.CheckBusinessRole(a.Memberships[p.UserID], businessID, allowed...)
}

// Summaries returns a fixed subscription summary for every business.
type Summaries struct {
	Summary subscriptions.Summary
	Err     error
}

// SummaryOf implements subscriptions contract Summaries.
func (s Summaries) SummaryOf(context.Context, uuid.UUID) (subscriptions.Summary, error) {
	return s.Summary, s.Err
}

// Owners records self-service ownership claims; Err makes every claim fail.
type Owners struct {
	Err error
}

// ClaimOwnership implements identity.OwnershipClaimer.
func (o *Owners) ClaimOwnership(context.Context, identity.Principal, uuid.UUID) error {
	return o.Err
}

// Trials records opened subscriptions (one demo per owner and no new business while one is
// pending payment, like the real module); Err makes StartSubscription fail.
type Trials struct {
	Err     error
	Started []uuid.UUID // every business, demo or not
	Owners  []uuid.UUID // the owner of each business in Started
	Pending []uuid.UUID // the businesses opened PENDING_PAYMENT
}

// StartSubscription implements subscriptions contract Trials.
func (t *Trials) StartSubscription(_ context.Context, businessID, ownerID uuid.UUID) (bool, error) {
	if t.Err != nil {
		return false, t.Err
	}
	trial := !slices.Contains(t.Owners, ownerID)
	t.Started, t.Owners = append(t.Started, businessID), append(t.Owners, ownerID)
	if !trial {
		t.Pending = append(t.Pending, businessID)
	}
	return trial, nil
}

// CheckNewBusiness implements subscriptions contract Trials.
func (t *Trials) CheckNewBusiness(_ context.Context, ownerID uuid.UUID) error {
	if t.Err != nil {
		return t.Err
	}
	for _, id := range t.Pending {
		if t.Owners[slices.Index(t.Started, id)] == ownerID {
			return subscriptions.ErrUnpaidBusinessPending
		}
	}
	return nil
}

// Pay marks the pending business businessID as paid.
func (t *Trials) Pay(businessID uuid.UUID) {
	t.Pending = slices.DeleteFunc(t.Pending, func(id uuid.UUID) bool { return id == businessID })
}

// SeedTypes are the types of migration 00031.
func SeedTypes() map[string]domain.BusinessType {
	out := map[string]domain.BusinessType{}
	for i, kn := range [][2]string{{"barberia", "Barbería"}, {"peluqueria", "Peluquería y salón de belleza"}, {"unas", "Uñas (manos y pies)"},
		{"spa", "Spa"}, {"estetica", "Estética facial y corporal"}, {"cejas-pestanas", "Cejas y pestañas"}, {"maquillaje", "Maquillaje"},
		{"masajes", "Masajes"}, {"depilacion", "Depilación"}, {"tatuajes-piercing", "Tatuajes y piercing"}} {
		out[kn[0]] = domain.BusinessType{Key: kn[0], Name: kn[1], SortOrder: 10 * (i + 1), Active: true}
	}
	est := out["estetica"] // brings Booka Clinical as an aesthetic center (CL3), as in the database
	est.Clinical, est.ClinicalProfession = domain.ClinicalAesthetic, domain.ClinicalAesthetics
	out["estetica"] = est
	return out
}

// view is the business as the queries return it: with its active types, in order.
func (t *tx) view(b domain.Business) *domain.Business {
	var refs []domain.TypeRef
	for _, k := range t.typeKeys[b.ID()] {
		if bt, ok := t.types[k]; ok && bt.Active {
			refs = append(refs, domain.TypeRef{Key: k, Name: bt.Name})
		}
	}
	b.SetTypes(refs, b.UpdatedAt())
	return &b
}

func (t *tx) SetTypes(_ context.Context, id uuid.UUID, keys []string, now time.Time) error {
	b, ok := t.businesses[id]
	if !ok {
		return nil
	}
	t.typeKeys[id] = append([]string(nil), keys...)
	b.SetImages(b.Images(), now) // updated_at
	t.businesses[id] = b
	return nil
}

func (t *tx) BusinessTypes(_ context.Context, onlyActive bool) ([]domain.BusinessType, error) {
	var out []domain.BusinessType
	for _, bt := range t.types {
		if bt.Active || !onlyActive {
			out = append(out, bt)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func (t *tx) BusinessTypesByKeys(_ context.Context, keys []string) ([]domain.BusinessType, error) {
	var out []domain.BusinessType
	for _, k := range keys {
		if bt, ok := t.types[k]; ok {
			out = append(out, bt)
		}
	}
	return out, nil
}

// ClinicalProfile implements application.Tx: a health type first, then the business's order.
func (t *tx) ClinicalProfile(_ context.Context, id uuid.UUID) (string, string, error) {
	var kind, profession string
	for _, k := range t.typeKeys[id] {
		bt := t.types[k]
		if bt.Clinical != "" && (kind == "" || kind != domain.ClinicalHealth && bt.Clinical == domain.ClinicalHealth) {
			kind, profession = bt.Clinical, bt.ClinicalProfession
		}
	}
	return kind, profession, nil
}

func (t *tx) nameTaken(key, name string) bool {
	for _, bt := range t.types {
		if bt.Key != key && strings.EqualFold(bt.Name, name) {
			return true
		}
	}
	return false
}

func (t *tx) InsertBusinessType(_ context.Context, bt domain.BusinessType) error {
	if _, ok := t.types[bt.Key]; ok || t.nameTaken(bt.Key, bt.Name) {
		return application.ErrTypeExists
	}
	t.types[bt.Key] = bt
	return nil
}

func (t *tx) LockBusinessType(_ context.Context, key string) (domain.BusinessType, error) {
	bt, ok := t.types[key]
	if !ok {
		return domain.BusinessType{}, application.ErrNotFound
	}
	return bt, nil
}

func (t *tx) UpdateBusinessType(_ context.Context, bt domain.BusinessType) error {
	if t.nameTaken(bt.Key, bt.Name) {
		return application.ErrTypeExists
	}
	t.types[bt.Key] = bt
	return nil
}

// ActiveBusinessCities implements application.PublicCitiesTx.
func (t *tx) ActiveBusinessCities(context.Context) ([]application.BusinessCity, error) {
	var out []application.BusinessCity
	for id, b := range t.businesses {
		if b.Status() == domain.StatusActive {
			out = append(out, application.BusinessCity{BusinessID: id, CityID: b.Location().CityID})
		}
	}
	return out, nil
}

// BusinessCounts implements application.MetricsTx.
func (t *tx) BusinessCounts(context.Context) (application.BusinessCounts, error) {
	out := application.BusinessCounts{ByStatus: map[domain.Status]int{}}
	cities := map[uuid.UUID]*application.CityCount{}
	for _, b := range t.businesses {
		out.ByStatus[b.Status()]++
		loc := b.Location()
		c, ok := cities[loc.CityID]
		if !ok {
			c = &application.CityCount{CountryCode: loc.CountryCode, CityID: loc.CityID}
			cities[loc.CityID] = c
		}
		c.Businesses++
		if b.Status() == domain.StatusActive {
			c.Active++
		}
	}
	types := make([]domain.BusinessType, 0, len(t.types))
	for _, ty := range t.types {
		types = append(types, ty)
	}
	sort.Slice(types, func(i, j int) bool { return types[i].SortOrder < types[j].SortOrder })
	for _, ty := range types {
		n := 0
		for id := range t.businesses {
			if slices.Contains(t.typeKeys[id], ty.Key) {
				n++
			}
		}
		out.ByType = append(out.ByType, application.TypeCount{Key: ty.Key, Name: ty.Name, Active: ty.Active, Businesses: n})
	}
	for _, c := range cities {
		out.ByCity = append(out.ByCity, *c)
	}
	sort.Slice(out.ByCity, func(i, j int) bool {
		x, y := out.ByCity[i], out.ByCity[j]
		return x.Businesses > y.Businesses || (x.Businesses == y.Businesses && x.CityID.String() < y.CityID.String())
	})
	return out, nil
}

// SetupOf returns when the setup of a business was stamped (task M3).
func (s *Store) SetupOf(id uuid.UUID) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	at, ok := s.setups[id]
	return at, ok
}

// PendingSetups implements application.SetupTx.
func (t *tx) PendingSetups(_ context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for id := range t.businesses {
		b := t.businesses[id]
		if _, done := t.setups[id]; !done && b.Location().Coordinates != nil && bytes.Compare(id[:], after[:]) > 0 {
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return bytes.Compare(out[i][:], out[j][:]) < 0 })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// MarkSetupCompleted implements application.SetupTx.
func (t *tx) MarkSetupCompleted(_ context.Context, ids []uuid.UUID, at time.Time) (int, error) {
	n := 0
	for _, id := range ids {
		if _, done := t.setups[id]; !done {
			t.setups[id] = at
			n++
		}
	}
	return n, nil
}

// SetupCounts implements application.SetupTx.
func (t *tx) SetupCounts(context.Context) (total, completed int, err error) {
	return len(t.businesses), len(t.setups), nil
}

// SetupCompletedByPeriod implements application.SetupTx.
func (t *tx) SetupCompletedByPeriod(_ context.Context, r period.Range) ([]application.SetupPeriodRow, error) {
	by := map[string]*application.SetupPeriodRow{}
	for id, at := range t.setups {
		if at.Before(r.Start()) || !at.Before(r.End()) {
			continue
		}
		l := r.Label(at)
		if by[l] == nil {
			by[l] = &application.SetupPeriodRow{Period: l}
		}
		by[l].Completed++
		b := t.businesses[id]
		by[l].Seconds += int64(at.Sub(b.CreatedAt()).Seconds())
	}
	out := []application.SetupPeriodRow{}
	for _, v := range by {
		out = append(out, *v)
	}
	return out, nil
}

// SetupCohortsByPeriod implements application.SetupTx.
func (t *tx) SetupCohortsByPeriod(_ context.Context, r period.Range) ([]application.SetupCohortRow, error) {
	by := map[string]*application.SetupCohortRow{}
	for id := range t.businesses {
		b := t.businesses[id]
		at := b.CreatedAt()
		if at.Before(r.Start()) || !at.Before(r.End()) {
			continue
		}
		l := r.Label(at)
		if by[l] == nil {
			by[l] = &application.SetupCohortRow{Period: l}
		}
		by[l].Registered++
		if _, done := t.setups[id]; done {
			by[l].Completed++
		}
	}
	out := []application.SetupCohortRow{}
	for _, v := range by {
		out = append(out, *v)
	}
	return out, nil
}
