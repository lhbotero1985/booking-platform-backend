// Package domain holds the rules of the mobile app versions (G-17): which apps and platforms
// exist, how versions compare and which store links are accepted.
package domain

import (
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Errors of the domain.
var (
	ErrInvalidApp      = errors.New("appversions: unknown app")
	ErrInvalidPlatform = errors.New("appversions: unknown platform")
	ErrInvalidVersion  = errors.New("appversions: invalid version")
)

// App is a mobile app of the platform.
type App string

// Apps.
const (
	AppCustomer   App = "customer"   // customer-mobile (com.booka.customer)
	AppSpecialist App = "specialist" // specialist-mobile (com.booka.specialist)
)

// ParseApp validates an app name (lower case, as sent in X-App-Name).
func ParseApp(raw string) (App, error) {
	switch a := App(raw); a {
	case AppCustomer, AppSpecialist:
		return a, nil
	default:
		return "", ErrInvalidApp
	}
}

// Platform is a mobile operating system.
type Platform string

// Platforms.
const (
	PlatformAndroid Platform = "android"
	PlatformIOS     Platform = "ios"
)

// ParsePlatform validates a platform (lower case, as sent in X-App-Platform).
func ParsePlatform(raw string) (Platform, error) {
	switch p := Platform(raw); p {
	case PlatformAndroid, PlatformIOS:
		return p, nil
	default:
		return "", ErrInvalidPlatform
	}
}

// storeHosts are the official store of each platform.
var storeHosts = map[Platform]string{
	PlatformAndroid: "play.google.com",
	PlatformIOS:     "apps.apple.com",
}

// maxStoreURL bounds a store link (the CHECK of app_versions.store_url).
const maxStoreURL = 500

// ValidStoreURL reports whether raw is an https link to the official store of the platform,
// without credentials or a port.
func ValidStoreURL(p Platform, raw string) bool {
	if len(raw) > maxStoreURL || strings.TrimSpace(raw) != raw {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return u.Scheme == "https" && u.User == nil && u.Host == storeHosts[p] && u.Port() == ""
}

// Version is a MAJOR.MINOR.PATCH version, as in app.config.ts (each part 0–9999, no leading
// zeros: one spelling per version).
type Version struct {
	Major, Minor, Patch int
}

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})$`)

// ParseVersion parses "1.4.2".
func ParseVersion(raw string) (Version, error) {
	m := versionPattern.FindStringSubmatch(raw)
	if m == nil {
		return Version{}, ErrInvalidVersion
	}
	var parts [3]int
	for i := range parts {
		parts[i], _ = strconv.Atoi(m[i+1]) // the pattern guarantees 1–4 digits
	}
	return Version{parts[0], parts[1], parts[2]}, nil
}

// String returns "1.4.2".
func (v Version) String() string {
	return strconv.Itoa(v.Major) + "." + strconv.Itoa(v.Minor) + "." + strconv.Itoa(v.Patch)
}

// Compare returns -1, 0 or +1 as v is older than, equal to or newer than o (numerically:
// 1.10.0 is newer than 1.9.9).
func (v Version) Compare(o Version) int {
	for _, d := range [3]int{v.Major - o.Major, v.Minor - o.Minor, v.Patch - o.Patch} {
		switch {
		case d < 0:
			return -1
		case d > 0:
			return 1
		}
	}
	return 0
}

// Less reports whether v is older than o.
func (v Version) Less(o Version) bool { return v.Compare(o) < 0 }

// Status is what an installed version must do.
type Status string

// Statuses.
const (
	StatusUpToDate        Status = "UP_TO_DATE"
	StatusUpdateAvailable Status = "UPDATE_AVAILABLE" // optional: the app may show a notice
	StatusUpdateRequired  Status = "UPDATE_REQUIRED"  // below the minimum: the API answers 426
)

// Policy is the version policy of one app on one platform.
type Policy struct {
	App       App
	Platform  Platform
	Min       Version // below it the app is blocked
	Latest    Version // the version published in the store
	StoreURL  string
	UpdatedAt time.Time
	UpdatedBy *uuid.UUID
}

// StatusOf says what an app at version v must do.
func (p Policy) StatusOf(v Version) Status {
	switch {
	case v.Less(p.Min):
		return StatusUpdateRequired
	case v.Less(p.Latest):
		return StatusUpdateAvailable
	default:
		return StatusUpToDate
	}
}
