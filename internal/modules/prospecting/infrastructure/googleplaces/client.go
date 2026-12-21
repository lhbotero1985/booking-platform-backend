// Package googleplaces is the server's client of Google Places API (New) for prospecting
// (ADR-0045): Text Search asking only for place IDs (free) and Place Details with the Enterprise
// fields. The key is a secret: it travels in a header and never appears in errors or logs.
package googleplaces

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/domain"
)

// DefaultBaseURL is Google Places API (New).
const DefaultBaseURL = "https://places.googleapis.com/v1"

// Field masks: they decide what Google bills (docs/plan/prospecting-plan.md).
const (
	searchFieldMask  = "places.id,nextPageToken"
	detailsFieldMask = "id,displayName,formattedAddress,location,primaryType,businessStatus,googleMapsUri," +
		"nationalPhoneNumber,internationalPhoneNumber,websiteUri,rating,userRatingCount,regularOpeningHours.weekdayDescriptions"
)

// Client implements application.Places.
type Client struct {
	key     string
	baseURL string
	http    *http.Client
}

var _ application.Places = (*Client)(nil)

// New builds the client; baseURL "" is Google's (tests point it at a fake server).
func New(key, baseURL string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{key: key, baseURL: strings.TrimRight(baseURL, "/"), http: &http.Client{Timeout: 20 * time.Second}}
}

type latLng struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type searchBody struct {
	TextQuery           string `json:"textQuery"`
	IncludedType        string `json:"includedType,omitempty"`
	StrictTypeFiltering bool   `json:"strictTypeFiltering,omitempty"`
	LocationRestriction struct {
		Rectangle struct {
			Low  latLng `json:"low"`
			High latLng `json:"high"`
		} `json:"rectangle"`
	} `json:"locationRestriction"`
	PageSize     int    `json:"pageSize"`
	PageToken    string `json:"pageToken,omitempty"`
	LanguageCode string `json:"languageCode"`
	RegionCode   string `json:"regionCode"`
}

// SearchIDs implements application.Places: one page (up to 20) of the places of a type inside a
// rectangle; only their IDs, which Google does not bill.
func (c *Client) SearchIDs(ctx context.Context, req application.SearchRequest) (application.SearchPage, error) {
	var b searchBody
	b.TextQuery, b.IncludedType, b.StrictTypeFiltering = req.Query, req.Type, req.Type != ""
	b.LocationRestriction.Rectangle.Low = latLng{req.Area.Low.Lat, req.Area.Low.Lng}
	b.LocationRestriction.Rectangle.High = latLng{req.Area.High.Lat, req.Area.High.Lng}
	b.PageSize, b.PageToken, b.LanguageCode, b.RegionCode = 20, req.PageToken, "es", "CO"
	body, err := json.Marshal(b)
	if err != nil {
		return application.SearchPage{}, err
	}
	var out struct {
		Places []struct {
			ID string `json:"id"`
		} `json:"places"`
		NextPageToken string `json:"nextPageToken"`
	}
	if err := c.do(ctx, http.MethodPost, c.baseURL+"/places:searchText", searchFieldMask, body, &out); err != nil {
		return application.SearchPage{}, err
	}
	page := application.SearchPage{NextPageToken: out.NextPageToken, IDs: make([]string, 0, len(out.Places))}
	for _, p := range out.Places {
		if p.ID != "" {
			page.IDs = append(page.IDs, p.ID)
		}
	}
	return page, nil
}

type detailsResponse struct {
	DisplayName struct {
		Text string `json:"text"`
	} `json:"displayName"`
	FormattedAddress         string                                  `json:"formattedAddress"`
	Location                 latLng                                  `json:"location"`
	PrimaryType              string                                  `json:"primaryType"`
	BusinessStatus           string                                  `json:"businessStatus"`
	GoogleMapsURI            string                                  `json:"googleMapsUri"`
	NationalPhoneNumber      string                                  `json:"nationalPhoneNumber"`
	InternationalPhoneNumber string                                  `json:"internationalPhoneNumber"`
	WebsiteURI               string                                  `json:"websiteUri"`
	Rating                   float64                                 `json:"rating"`
	UserRatingCount          int                                     `json:"userRatingCount"`
	RegularOpeningHours      *struct{ WeekdayDescriptions []string } `json:"regularOpeningHours"`
}

// Details implements application.Places: the Enterprise data of a place (billed).
func (c *Client) Details(ctx context.Context, placeID string) (domain.Details, error) {
	if placeID == "" || strings.ContainsAny(placeID, "/?#") {
		return domain.Details{}, application.ErrPlaceNotFound
	}
	var r detailsResponse
	u := c.baseURL + "/places/" + url.PathEscape(placeID) + "?languageCode=es&regionCode=CO"
	if err := c.do(ctx, http.MethodGet, u, detailsFieldMask, nil, &r); err != nil {
		return domain.Details{}, err
	}
	return domain.Details{
		Name:         strings.TrimSpace(r.DisplayName.Text),
		Address:      strings.TrimSpace(r.FormattedAddress),
		Phone:        domain.NormalizePhone(r.InternationalPhoneNumber, r.NationalPhoneNumber),
		Website:      strings.TrimSpace(r.WebsiteURI),
		Rating:       r.Rating,
		RatingsCount: r.UserRatingCount,
		HasHours:     r.RegularOpeningHours != nil && len(r.RegularOpeningHours.WeekdayDescriptions) > 0,
		GoogleStatus: r.BusinessStatus,
		MapsURL:      r.GoogleMapsURI,
		Lat:          r.Location.Latitude,
		Lng:          r.Location.Longitude,
		PrimaryType:  r.PrimaryType,
	}, nil
}

// googleError is Google's error body.
type googleError struct {
	Error struct {
		Code    int    `json:"code"`
		Status  string `json:"status"`
		Message string `json:"message"`
	} `json:"error"`
}

func (c *Client) do(ctx context.Context, method, u, fieldMask string, body []byte, out any) error {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	req.Header.Set("X-Goog-Api-Key", c.key)
	req.Header.Set("X-Goog-FieldMask", fieldMask)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// *url.Error carries the URL, which has no key (it travels in a header).
		return fmt.Errorf("google places: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("google places: read: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var ge googleError
		_ = json.Unmarshal(raw, &ge)
		switch {
		case resp.StatusCode == http.StatusNotFound:
			return application.ErrPlaceNotFound
		case resp.StatusCode == http.StatusTooManyRequests || ge.Error.Status == "RESOURCE_EXHAUSTED":
			return fmt.Errorf("%w: %s", application.ErrQuota, ge.Error.Status)
		case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized:
			return fmt.Errorf("%w: %d %s", application.ErrKeyRejected, resp.StatusCode, ge.Error.Status)
		case resp.StatusCode == http.StatusBadRequest && ge.Error.Status == "INVALID_ARGUMENT" &&
			strings.Contains(strings.ToLower(ge.Error.Message), "not found"):
			return application.ErrPlaceNotFound
		}
		return fmt.Errorf("google places: %d %s", resp.StatusCode, ge.Error.Status)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("google places: decode: %w", err)
	}
	return nil
}
