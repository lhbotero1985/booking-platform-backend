package googleplaces_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/infrastructure/googleplaces"
)

// testKey is a synthetic, low-entropy key (gitleaks flags realistic-looking ones).
var testKey = strings.Repeat("k", 24)

func TestSearchIDs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/places:searchText" {
			t.Errorf("request %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Goog-Api-Key") != testKey {
			t.Error("missing key header")
		}
		if fm := r.Header.Get("X-Goog-FieldMask"); fm != "places.id,nextPageToken" {
			t.Errorf("field mask %q: only IDs are free", fm)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["textQuery"] != "barbería" || body["includedType"] != "barber_shop" || body["strictTypeFiltering"] != true ||
			body["pageToken"] != "tok1" || body["pageSize"] != float64(20) || body["regionCode"] != "CO" {
			t.Errorf("body %v", body)
		}
		rect := body["locationRestriction"].(map[string]any)["rectangle"].(map[string]any)
		if rect["low"].(map[string]any)["latitude"] != 3.4 || rect["high"].(map[string]any)["longitude"] != -76.5 {
			t.Errorf("rectangle %v", rect)
		}
		_, _ = w.Write([]byte(`{"places":[{"id":"a"},{"id":"b"}],"nextPageToken":"tok2"}`))
	}))
	defer srv.Close()
	c := googleplaces.New(testKey, srv.URL)
	page, err := c.SearchIDs(context.Background(), application.SearchRequest{
		Query: "barbería", Type: "barber_shop", PageToken: "tok1",
		Area: domain.Rect{Low: domain.LatLng{Lat: 3.4, Lng: -76.6}, High: domain.LatLng{Lat: 3.5, Lng: -76.5}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(page.IDs, ",") != "a,b" || page.NextPageToken != "tok2" {
		t.Errorf("page %+v", page)
	}
}

func TestDetails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/places/ChIJ123" || r.URL.Query().Get("languageCode") != "es" {
			t.Errorf("path %s", r.URL.String())
		}
		if fm := r.Header.Get("X-Goog-FieldMask"); !strings.Contains(fm, "internationalPhoneNumber") || strings.Contains(fm, "reviews") {
			t.Errorf("field mask %q", fm)
		}
		_, _ = w.Write([]byte(`{"displayName":{"text":" Barbería X "},"formattedAddress":"Cra 1, Cali",
			"location":{"latitude":3.45,"longitude":-76.53},"primaryType":"barber_shop","businessStatus":"OPERATIONAL",
			"googleMapsUri":"https://maps.google.com/?cid=1","internationalPhoneNumber":"+57 300 5550901",
			"websiteUri":"https://instagram.com/x","rating":4.6,"userRatingCount":120,
			"regularOpeningHours":{"weekdayDescriptions":["lunes: 9:00–19:00"]}}`))
	}))
	defer srv.Close()
	d, err := googleplaces.New(testKey, srv.URL).Details(context.Background(), "ChIJ123")
	if err != nil {
		t.Fatal(err)
	}
	want := domain.Details{
		Name: "Barbería X", Address: "Cra 1, Cali", Phone: "+573005550901", Website: "https://instagram.com/x",
		Rating: 4.6, RatingsCount: 120, HasHours: true, GoogleStatus: "OPERATIONAL", MapsURL: "https://maps.google.com/?cid=1",
		Lat: 3.45, Lng: -76.53, PrimaryType: "barber_shop",
	}
	if d != want {
		t.Errorf("details\n got %+v\nwant %+v", d, want)
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   error
	}{
		{http.StatusNotFound, `{"error":{"code":404,"status":"NOT_FOUND"}}`, application.ErrPlaceNotFound},
		{http.StatusTooManyRequests, `{"error":{"code":429,"status":"RESOURCE_EXHAUSTED"}}`, application.ErrQuota},
		{http.StatusForbidden, `{"error":{"code":403,"status":"PERMISSION_DENIED","message":"API key not valid"}}`, application.ErrKeyRejected},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(c.body))
		}))
		_, err := googleplaces.New(testKey, srv.URL).Details(context.Background(), "x")
		srv.Close()
		if !errors.Is(err, c.want) {
			t.Errorf("%d: %v, want %v", c.status, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), testKey) {
			t.Errorf("error leaks the key: %v", err)
		}
	}
	if _, err := googleplaces.New(testKey, "http://x").Details(context.Background(), "a/b"); !errors.Is(err, application.ErrPlaceNotFound) {
		t.Errorf("bad id: %v", err)
	}
}

func TestFake(t *testing.T) {
	f := googleplaces.Fake{}
	cali, _ := domain.CityByKey("cali")
	page, err := f.SearchIDs(context.Background(), application.SearchRequest{Type: "barber_shop", Area: cali.Area})
	if err != nil || len(page.IDs) != 4 {
		t.Fatalf("fake barbers %v %v", page.IDs, err)
	}
	d, err := f.Details(context.Background(), page.IDs[0])
	if err != nil || d.Name == "" {
		t.Fatalf("fake details %+v %v", d, err)
	}
	if _, err := f.Details(context.Background(), "nope"); !errors.Is(err, application.ErrPlaceNotFound) {
		t.Errorf("fake unknown: %v", err)
	}
}
