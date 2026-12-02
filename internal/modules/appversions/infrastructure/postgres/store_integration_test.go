//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/application/appversionstest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/migrate"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	ctx := context.Background()
	c, err := pgtest.Start(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := func() int {
		defer c.Terminate()
		p, err := pgxpool.New(ctx, c.URL)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer p.Close()
		sqlDB := stdlib.OpenDBFromPool(p)
		defer sqlDB.Close()
		mg, err := migrate.New(sqlDB)
		if err == nil {
			_, err = mg.Up(ctx)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		pool = p
		return m.Run()
	}()
	os.Exit(code)
}

const (
	playURL  = "https://play.google.com/store/apps/details?id=com.booka.customer"
	appleURL = "https://apps.apple.com/co/app/booka/id1234567890"
)

var admin = contract.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}

func TestAppVersionsOnPostgres(t *testing.T) {
	ctx := context.Background()
	clk := clock.NewFixed(time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC))
	svc := application.NewService(postgres.NewStore(pool), appversionstest.Authorizer{}, clk)

	if ps, err := svc.AdminListPolicies(ctx, admin); err != nil || len(ps) != 0 {
		t.Fatalf("the table starts empty: %v, %v", ps, err)
	}
	if _, err := svc.SetPolicy(ctx, admin, "customer", "android", application.PolicyInput{LatestVersion: "1.9.0", StoreURL: playURL}); err != nil {
		t.Fatal(err)
	}
	// 1.10.0 > 1.9.0 numerically (also for the CHECK min <= latest).
	p, err := svc.SetPolicy(ctx, admin, "customer", "android", application.PolicyInput{LatestVersion: "1.10.0", StoreURL: playURL})
	if err != nil || p.Min.String() != "1.10.0" {
		t.Fatalf("SetPolicy 1.10.0 = %+v, %v", p, err)
	}
	if _, err := svc.SetPolicy(ctx, admin, "customer", "ios", application.PolicyInput{LatestVersion: "2.0.0", StoreURL: appleURL, Required: new(bool)}); err != nil {
		t.Fatal(err)
	}
	ps, err := svc.AdminListPolicies(ctx, admin)
	if err != nil || len(ps) != 2 {
		t.Fatalf("list = %+v, %v", ps, err)
	}
	got := ps[0]
	if got.App != "customer" || got.Platform != "android" || got.Min.String() != "1.10.0" || got.Latest.String() != "1.10.0" ||
		got.StoreURL != playURL || !got.UpdatedAt.Equal(clk.Now()) || got.UpdatedBy == nil || *got.UpdatedBy != admin.UserID {
		t.Errorf("android = %+v", got)
	}
	if ps[1].Platform != "ios" || ps[1].Min.String() != "0.0.0" || ps[1].Latest.String() != "2.0.0" {
		t.Errorf("ios = %+v", ps[1])
	}
	if r, err := svc.Check(ctx, "customer", "android", "1.9.9"); err != nil || !r.Required {
		t.Errorf("Check 1.9.9 = %+v, %v", r, err)
	}
	if _, err := svc.SetPolicy(ctx, admin, "customer", "android", application.PolicyInput{LatestVersion: "1.9.0", StoreURL: playURL}); !errors.Is(err, application.ErrDowngrade) {
		t.Errorf("downgrade err = %v", err)
	}

	// The change and its audit entry are written together.
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = $1 AND actor_user_id = $2`,
		application.AuditAppVersionChanged, admin.UserID).Scan(&n); err != nil || n != 3 {
		t.Errorf("audit entries = %d, %v; want 3", n, err)
	}
}

func TestAppVersionsConcurrentReleases(t *testing.T) {
	ctx := context.Background()
	svc := application.NewService(postgres.NewStore(pool), appversionstest.Authorizer{}, nil)
	// Concurrent registrations of the same app and platform apply one after the other (row
	// lock): the result is the newest version and none fails except as a refused downgrade.
	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for i := range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.SetPolicy(ctx, admin, "specialist", "android", application.PolicyInput{
				LatestVersion: fmt.Sprintf("3.0.%d", i), StoreURL: "https://play.google.com/store/apps/details?id=com.booka.specialist",
			})
			if err != nil && !errors.Is(err, application.ErrDowngrade) {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	ps, err := svc.AdminListPolicies(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.App == "specialist" && p.Platform == "android" && (p.Min.String() != "3.0.9" || p.Latest.String() != "3.0.9") {
			t.Errorf("after concurrent releases = %+v, want 3.0.9", p)
		}
	}
}

func TestAppVersionsConstraints(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	for name, row := range map[string][]any{
		"unknown app":         {"admin", "ios", "1.0.0", "1.0.0", playURL},
		"unknown platform":    {"specialist", "web", "1.0.0", "1.0.0", playURL},
		"bad min format":      {"specialist", "ios", "1.0", "1.0.0", playURL},
		"leading zero":        {"specialist", "ios", "1.0.0", "01.0.0", playURL},
		"min above latest":    {"specialist", "ios", "1.10.0", "1.9.0", playURL},
		"store url not https": {"specialist", "ios", "1.0.0", "1.0.0", "http://play.google.com/x"},
	} {
		_, err := pool.Exec(ctx, `INSERT INTO app_versions (app, platform, min_version, latest_version, store_url, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6)`, append(row, now)...)
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
