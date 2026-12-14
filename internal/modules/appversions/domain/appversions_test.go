package domain

import (
	"errors"
	"testing"
)

func TestParseVersion(t *testing.T) {
	for raw, want := range map[string]Version{
		"0.0.0": {0, 0, 0}, "1.4.2": {1, 4, 2}, "10.0.9999": {10, 0, 9999},
	} {
		got, err := ParseVersion(raw)
		if err != nil || got != want {
			t.Errorf("ParseVersion(%q) = %v, %v; want %v", raw, got, err, want)
		}
		if got.String() != raw {
			t.Errorf("String() = %q, want %q", got.String(), raw)
		}
	}
	for _, raw := range []string{"", "1", "1.2", "1.2.3.4", "01.2.3", "1.02.3", "v1.2.3", "1.2.3-beta", " 1.2.3", "1.2.10000", "-1.2.3", "1.2.3\n"} {
		if _, err := ParseVersion(raw); !errors.Is(err, ErrInvalidVersion) {
			t.Errorf("ParseVersion(%q) err = %v, want ErrInvalidVersion", raw, err)
		}
	}
}

func TestVersionCompare(t *testing.T) {
	v := func(s string) Version {
		x, err := ParseVersion(s)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	cases := []struct {
		a, b string
		want int
	}{
		{"1.10.0", "1.9.9", 1}, {"1.9.9", "1.10.0", -1}, {"2.0.0", "1.99.99", 1},
		{"1.2.3", "1.2.3", 0}, {"1.2.3", "1.2.4", -1}, {"0.0.1", "0.0.0", 1},
	}
	for _, c := range cases {
		if got := v(c.a).Compare(v(c.b)); got != c.want {
			t.Errorf("%s vs %s = %d, want %d", c.a, c.b, got, c.want)
		}
		if got := v(c.a).Less(v(c.b)); got != (c.want < 0) {
			t.Errorf("%s < %s = %v", c.a, c.b, got)
		}
	}
}

func TestStatusOf(t *testing.T) {
	p := Policy{Min: Version{1, 4, 0}, Latest: Version{1, 5, 0}}
	for v, want := range map[Version]Status{
		{1, 3, 9}: StatusUpdateRequired, {0, 9, 0}: StatusUpdateRequired,
		{1, 4, 0}: StatusUpdateAvailable, {1, 4, 9}: StatusUpdateAvailable,
		{1, 5, 0}: StatusUpToDate, {2, 0, 0}: StatusUpToDate, // a build newer than the store (review)
	} {
		if got := p.StatusOf(v); got != want {
			t.Errorf("StatusOf(%v) = %s, want %s", v, got, want)
		}
	}
}

func TestParseAppAndPlatform(t *testing.T) {
	for _, ok := range []string{"customer", "specialist"} {
		if _, err := ParseApp(ok); err != nil {
			t.Errorf("ParseApp(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"", "Customer", "admin", "web"} {
		if _, err := ParseApp(bad); !errors.Is(err, ErrInvalidApp) {
			t.Errorf("ParseApp(%q) err = %v", bad, err)
		}
	}
	for _, ok := range []string{"android", "ios"} {
		if _, err := ParsePlatform(ok); err != nil {
			t.Errorf("ParsePlatform(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"", "iOS", "web", "windows"} {
		if _, err := ParsePlatform(bad); !errors.Is(err, ErrInvalidPlatform) {
			t.Errorf("ParsePlatform(%q) err = %v", bad, err)
		}
	}
}

func TestValidStoreURL(t *testing.T) {
	ok := map[Platform]string{
		PlatformAndroid: "https://play.google.com/store/apps/details?id=com.booka.customer",
		PlatformIOS:     "https://apps.apple.com/co/app/booka/id1234567890",
	}
	for p, u := range ok {
		if !ValidStoreURL(p, u) {
			t.Errorf("ValidStoreURL(%s, %q) = false", p, u)
		}
	}
	bad := []struct {
		p Platform
		u string
	}{
		{PlatformAndroid, "http://play.google.com/store/apps/details?id=x"}, // not https
		{PlatformAndroid, "https://apps.apple.com/co/app/booka/id1"},        // the other store
		{PlatformIOS, "https://play.google.com/store/apps/details?id=x"},    // the other store
		{PlatformAndroid, "https://play.google.com.evil.test/x"},            // look-alike host
		{PlatformAndroid, "https://user@play.google.com/x"},                 // credentials
		{PlatformAndroid, "https://play.google.com:8443/x"},                 // port
		{PlatformAndroid, " https://play.google.com/x"},                     // spaces
		{PlatformAndroid, ""}, // empty
		{PlatformAndroid, "https://play.google.com/" + string(make([]byte, 500))}, // too long
	}
	for _, c := range bad {
		if ValidStoreURL(c.p, c.u) {
			t.Errorf("ValidStoreURL(%s, %q) = true", c.p, c.u)
		}
	}
}
