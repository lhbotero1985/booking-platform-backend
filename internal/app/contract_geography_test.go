package app

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	avapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/application/appversionstest"
	appversionshttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/interfaces/http"
	assistantapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	assistanthttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/interfaces/http"
	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application/biztest"
	businesseshttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/interfaces/http"
	catapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application/catalogtest"
	cataloghttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/interfaces/http"
	geoapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
	geographyhttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/interfaces/http"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identityhttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/interfaces/http"
	loyaltyapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application/loyaltytest"
	loyaltyhttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/interfaces/http"
	notifapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application/notiftest"
	notificationshttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/interfaces/http"
	profapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/application/proftest"
	professionalshttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/interfaces/http"
	prosapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/application/prospectingtest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/infrastructure/googleplaces"
	prospectinghttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/interfaces/http"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application/schedtest"
	schedulinghttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/interfaces/http"
	subapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application/subtest"
	subscriptionshttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/interfaces/http"
	waitapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/application/waitlisttest"
	waitlisthttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/interfaces/http"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/media"
)

type geoEnv struct {
	srv      *httptest.Server
	identity *application.Service
	users    *apptest.Store
	mailer   *apptest.Mailer
	geo      *geotest.Store
	biz      *biztest.Store
	subs     *subtest.Store
	modules  []RouteRegistrar // as wired in cmd/api
	media    *media.Local
	clock    *clock.Fixed
	notif    *notifapp.Service
	outbox   *notiftest.Store
	assistGW *assistanttest.Gateway
	assist   *assistantapp.Service
	versions *appversionstest.Store
	sched    *schedtest.Store
	loyalty  *loyaltytest.Store
	waitlist *waitlisttest.Store
	// PR (ADR-0045): prospecting with the synthetic places of Cali.
	prospects   *prospectingtest.Store
	prospecting *prosapp.Service
}

// newGeoServer wires identity (authentication, authorizer) and geography like cmd/api does.
func newGeoServer(t *testing.T) geoEnv {
	t.Helper()
	cfg, err := config.Load(func(k string) string {
		return map[string]string{"APP_ENV": "test", "DATABASE_URL": "postgres://u:p@localhost:5432/test"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	clk := clock.NewFixed(time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC))
	e := geoEnv{users: apptest.NewStore(), mailer: &apptest.Mailer{}, geo: geotest.NewSeededStore(), clock: clk}
	e.identity = application.NewService(application.Deps{
		Store: e.users, Hasher: &apptest.Hasher{}, Mailer: e.mailer, Clock: clk, Random: &apptest.FixedRandom{},
		Config: application.Config{PublicAppURL: "https://app.example.test"}, Logger: logger,
	})
	e.identity.SetAddresses(e.users)
	idh := identityhttp.New(e.identity, logger, identityhttp.Options{})
	geo := geoapp.NewService(e.geo, e.identity, e.geo, clk)
	e.biz, e.subs = biztest.NewStore(), subtest.NewStore()
	subs := subapp.NewService(e.subs, e.identity, clk)
	biz := bizapp.NewService(bizapp.Deps{Store: e.biz, Authz: e.identity, Members: e.identity, Owners: e.identity, Trials: subs, Summaries: subs, Entitlements: subs, Places: geo, Clock: clk})
	profs := profapp.NewService(proftest.NewStore(), e.identity, clk)
	cat := catapp.NewService(catalogtest.NewStore(), e.identity, biz, profs, clk)
	LinkPublicCatalog(biz, cat, profs, biz)
	e.sched = schedtest.NewStore()
	sched := schedapp.NewService(schedapp.Deps{Store: e.sched, Authz: e.identity, Businesses: biz, Catalog: cat, Professionals: profs, Bookable: profs, Customers: e.identity, Clock: clk,
		Schedules: profs, Currencies: biz, Memberships: e.identity, Admins: e.identity, Users: e.identity, ProfessionalCounts: profs})
	LinkAgendaGuard(profs, sched)
	sched.SetPlanFeatures(subs)                   // phase PG: the online appointments of each plan
	e.identity.SetClinicalAppointments(sched)     // CL6
	LinkPatientCustomers(e.identity, sched, subs) // PC-C17
	LinkPlanLimits(subs, profs)
	e.identity.SetMemberAccess(subs) // phase PG (PG-B6)
	LinkSubscriptionMetrics(subs, biz)
	subs.SetClinicalProfiles(biz)
	e.identity.SetClinicalBusinesses(biz)
	LinkMembershipBusinesses(e.identity, biz, subs)
	biz.SetCityNames(geo)
	if e.media, err = media.NewLocal(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	biz.SetMedia(e.media)
	profs.SetMedia(e.media)
	notif, outbox := notiftest.NewService(sched, biz, clk, func(d *notifapp.Deps) {
		d.Authz, d.Recipients = e.identity, NewEmailRecipients(e.identity, profs)
	})
	e.notif, e.outbox = notif, outbox
	LinkNotifications(sched, notif)
	e.loyalty = loyaltytest.NewStore()
	loyalty := loyaltyapp.NewService(loyaltyapp.Deps{Store: e.loyalty, Identity: e.identity, Services: cat, Customers: sched, Businesses: biz, Clock: clk})
	LinkLoyalty(sched, loyalty)
	e.waitlist = waitlisttest.NewStore()
	waitlist := waitapp.NewService(waitapp.Deps{Store: e.waitlist, Identity: e.identity, Customers: sched,
		Availability: WaitlistAvailability{Businesses: biz, Offer: cat, Scheduling: sched}, Clock: clk})
	LinkWaitlist(sched, waitlist)
	LinkWaitlistNotices(waitlist, notif)
	e.prospects = prospectingtest.NewStore()
	e.prospecting = prosapp.NewService(prosapp.Deps{
		Store: e.prospects, Places: googleplaces.Fake{}, Authz: e.identity, Clock: clk,
		Config: prosapp.Config{Configured: true, Cities: []string{"cali"}, BudgetMicros: 10_000_000, Location: time.UTC},
	})
	LinkPause(biz, e.identity, sched)
	LinkAccountDeactivation(e.identity, sched, profs, biz)
	subs.SetPauses(biz)
	e.versions = appversionstest.NewStore()
	versions := appversionshttp.New(avapp.NewService(e.versions, e.identity, clk), logger, idh.RequireAuth)
	clinicalTokens, err := NewClinicalTokens(cfg, e.identity, subs, nil, idh.RequireAuth, logger)
	if err != nil {
		t.Fatal(err)
	}
	e.assistGW = assistanttest.NewGateway()
	assistant := assistantapp.NewService(assistantapp.Deps{
		Store: assistanttest.NewStore(), Gateway: e.assistGW, Businesses: assistantBusinesses{biz}, Authz: e.identity, Team: e.identity, Clock: clk,
		Config: assistantapp.Config{Enabled: true, MaxInstances: 5, PublicAppURL: "https://app.example.test"},
	})
	e.assist = assistant
	e.modules = []RouteRegistrar{
		idh, clinicalTokens, geographyhttp.New(geo, logger, idh.RequireAuth), versions, businesseshttp.New(biz, logger, idh.RequireAuth, nil).WithRatings(sched).WithDiscounts(cat).WithPlanFeatures(subs).WithOnlineBookings(sched),
		subscriptionshttp.New(subs, logger, idh.RequireAuth),
		NewPaymentsHandler(cfg, subs, logger, idh.RequireAuth),
		professionalshttp.New(profs, logger, idh.RequireAuth),
		cataloghttp.New(cat, logger, idh.RequireAuth).WithRatings(sched),
		loyaltyhttp.New(loyalty, logger, idh.RequireAuth),
		waitlisthttp.New(waitlist, logger, idh.RequireAuth),
		prospectinghttp.New(e.prospecting, logger, idh.RequireAuth),
		schedulinghttp.New(sched, logger, idh.RequireAuth),
		notificationshttp.New(notif, logger, idh.RequireAuth),
		notificationshttp.NewWebhook(notif, notificationshttp.WebhookConfig{AppSecret: testWebhookSecret, VerifyToken: testWebhookVerifyToken}, logger),
		notificationshttp.NewLinks(notif, notificationshttp.LinksConfig{}, nil, logger),
		assistanthttp.New(assistant, logger, idh.RequireAuth),
	}
	e.srv = httptest.NewServer(NewHTTPHandler(cfg, logger, Deps{Modules: e.modules, Media: e.media.Handler(), AppVersionGate: versions.Gate}))
	t.Cleanup(e.srv.Close)
	return e
}

// signIn registers, verifies and logs in email, returning a bearer token.
func (e geoEnv) signIn(t *testing.T, email string) string {
	t.Helper()
	ctx := context.Background()
	pw := "una clave suficientemente larga"
	if err := e.identity.Register(ctx, application.RegisterInput{Email: email, Password: pw, FullName: "QA", Phone: "3001234567"}); err != nil {
		t.Fatal(err)
	}
	if err := e.identity.SendVerificationEmail(ctx, e.users.Enqueued[len(e.users.Enqueued)-1]); err != nil {
		t.Fatal(err)
	}
	raw, _ := url.QueryUnescape(regexp.MustCompile(`token=([^\s]+)`).FindStringSubmatch(e.mailer.Last().Body)[1])
	if err := e.identity.VerifyEmail(ctx, raw); err != nil {
		t.Fatal(err)
	}
	res, err := e.identity.Login(ctx, application.LoginInput{Email: email, Password: pw, ClientType: "MOBILE"})
	if err != nil {
		t.Fatal(err)
	}
	return res.Token.Reveal()
}

func TestContractGeographyEndpoints(t *testing.T) {
	c := loadContract(t)
	e := newGeoServer(t)
	userTok := e.signIn(t, "ana@example.com")
	adminTok := e.signIn(t, "admin@example.com")
	if err := e.identity.SetPlatformAdmin(context.Background(), "admin@example.com", true); err != nil {
		t.Fatal(err)
	}
	valle, cali := geotest.ValleID.String(), geotest.CaliID.String()

	// Public reads.
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/countries", "", "", http.StatusOK)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/countries/CO/divisions", "", "", http.StatusOK)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/countries/ZZ/divisions", "", "", http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/divisions/"+valle+"/cities", "", "", http.StatusOK)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/divisions/not-a-uuid/cities", "", "", http.StatusNotFound)

	// Admin writes.
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/countries", `{"code":"US","name":"Estados Unidos","phoneCode":"+1","defaultCurrency":"USD"}`, adminTok, http.StatusCreated)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/countries", `{"code":"US","name":"Estados Unidos","phoneCode":"+1","defaultCurrency":"USD"}`, adminTok, http.StatusConflict)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/countries", `{"code":"X","name":"","phoneCode":"1","defaultCurrency":"EUR"}`, adminTok, http.StatusBadRequest)
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/countries/US", `{"active":false}`, adminTok, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/countries/PE", `{"active":false}`, adminTok, http.StatusNotFound)

	// P-2: the administrator still sees the inactive country (the public list does not).
	if body := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/countries", "", adminTok, http.StatusOK); !strings.Contains(body, `"code":"US"`) {
		t.Errorf("admin countries = %s, want the inactive US", body)
	}
	if body := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/countries", "", "", http.StatusOK); strings.Contains(body, `"code":"US"`) {
		t.Errorf("public countries = %s, must not list the inactive US", body)
	}
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/countries/US/divisions", "", adminTok, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/countries/PE/divisions", "", adminTok, http.StatusNotFound)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/divisions/"+valle+"/cities", "", adminTok, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/divisions/"+cali+"/cities", "", adminTok, http.StatusNotFound)

	body := c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/divisions", `{"countryCode":"CO","code":"CO-CAU","name":"Cauca","type":"DEPARTMENT"}`, adminTok, http.StatusCreated)
	div := regexp.MustCompile(`"id":"([^"]+)"`).FindStringSubmatch(body)[1]
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/divisions/"+div, `{"code":""}`, adminTok, http.StatusOK)
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/divisions/"+div, `{"name":"Antioquia"}`, adminTok, http.StatusConflict)

	body = c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/cities", `{"divisionId":"`+div+`","name":"Popayán","timeZone":"America/Bogota"}`, adminTok, http.StatusCreated)
	if !strings.Contains(body, `"timeZone":"America/Bogota"`) {
		t.Errorf("city body = %s", body)
	}
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/cities/"+cali, `{"timeZone":"Mars/Olympus"}`, adminTok, http.StatusBadRequest)
	// P-18: the center of a city (set, kept, removed; out of range or incomplete → 400).
	if body := c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/cities/"+cali, `{"center":{"latitude":3.4516,"longitude":-76.532}}`, adminTok, http.StatusOK); !strings.Contains(body, `"center":{"latitude":3.4516,"longitude":-76.532}`) {
		t.Errorf("city with center = %s", body)
	}
	if body := c.callAuth(t, e.srv, http.MethodGet, "/api/v1/divisions/"+valle+"/cities", "", "", http.StatusOK); !strings.Contains(body, `"center":{"latitude":3.4516`) {
		t.Errorf("public cities = %s", body)
	}
	for _, bad := range []string{`{"center":{"latitude":95,"longitude":0}}`, `{"center":{"latitude":3}}`, `{"center":{"latitude":3,"longitude":1,"x":1}}`, `{"center":"x"}`} {
		if body := c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/cities/"+cali, bad, adminTok, http.StatusBadRequest); !strings.Contains(body, "INVALID_COORDINATES") {
			t.Errorf("%s -> %s", bad, body)
		}
	}
	if body := c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/cities/"+cali, `{"center":null}`, adminTok, http.StatusOK); !strings.Contains(body, `"center":null`) {
		t.Errorf("center removed = %s", body)
	}
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/cities/"+cali, `{"center":{"latitude":1,"longitude":1}}`, userTok, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/cities/"+cali, `{"name":"Santiago de Cali"}`, adminTok, http.StatusOK)
	e.geo.ActiveBusinesses[cali] = 1
	e.geo.ActiveBusinesses["CO"] = 1
	if body := c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/cities/"+cali, `{"active":false}`, adminTok, http.StatusConflict); !strings.Contains(body, `"IN_USE"`) {
		t.Errorf("city in use: %s", body)
	}
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/countries/CO", `{"active":false}`, adminTok, http.StatusConflict)

	// Authentication and authorization.
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/cities", `{"divisionId":"`+valle+`","name":"Palmira","timeZone":"America/Bogota"}`, "", http.StatusUnauthorized)
	c.callAuth(t, e.srv, http.MethodPost, "/api/v1/admin/cities", `{"divisionId":"`+valle+`","name":"Palmira","timeZone":"America/Bogota"}`, userTok, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/countries", "", "", http.StatusUnauthorized)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/countries", "", userTok, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/countries/CO/divisions", "", userTok, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodGet, "/api/v1/admin/divisions/"+valle+"/cities", "", userTok, http.StatusForbidden)
	c.callAuth(t, e.srv, http.MethodPatch, "/api/v1/admin/countries/CO", `{"active":false}`, userTok, http.StatusForbidden)

	if got := len(e.geo.Audit); got != 8 {
		t.Errorf("geography audit entries = %d (%v), want 8 successful writes", got, e.geo.AuditActions())
	}
	if n := len(e.users.AuditActions()); n == 0 || e.users.AuditActions()[n-1] != application.AuditAuthzDenied+":DENIED" {
		t.Errorf("denied admin attempts must be audited by identity: %v", e.users.AuditActions())
	}
}

// Webhook secrets of the test servers (built, not literal: they are not credentials).
var (
	testWebhookSecret      = strings.Repeat("ab", 16)
	testWebhookVerifyToken = strings.Repeat("verify", 4)
)
