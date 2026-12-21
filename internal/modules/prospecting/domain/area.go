package domain

import (
	"errors"
	"math"
	"strings"
)

// LatLng is a point.
type LatLng struct {
	Lat, Lng float64
}

// Rect is a rectangle of the map (Google's locationRestriction).
type Rect struct {
	Low, High LatLng // south-west and north-east corners
}

// Split cuts the rectangle in 4 equal parts (a cell that hit Google's 60-result cap).
func (r Rect) Split() [4]Rect {
	mid := LatLng{(r.Low.Lat + r.High.Lat) / 2, (r.Low.Lng + r.High.Lng) / 2}
	return [4]Rect{
		{r.Low, mid},
		{LatLng{r.Low.Lat, mid.Lng}, LatLng{mid.Lat, r.High.Lng}},
		{LatLng{mid.Lat, r.Low.Lng}, LatLng{r.High.Lat, mid.Lng}},
		{mid, r.High},
	}
}

// SideDegrees is the longer side of the rectangle in degrees.
func (r Rect) SideDegrees() float64 {
	return math.Max(r.High.Lat-r.Low.Lat, r.High.Lng-r.Low.Lng)
}

// Grid cuts the rectangle in square cells of about side degrees (the last row and column may be
// smaller).
func (r Rect) Grid(side float64) []Rect {
	var out []Rect
	for lat := r.Low.Lat; lat < r.High.Lat-1e-9; lat += side {
		for lng := r.Low.Lng; lng < r.High.Lng-1e-9; lng += side {
			out = append(out, Rect{
				Low:  LatLng{lat, lng},
				High: LatLng{math.Min(lat+side, r.High.Lat), math.Min(lng+side, r.High.Lng)},
			})
		}
	}
	return out
}

// Cell sizes of the sweep: about 2 km to start; a cell with 60 results is split down to ~250 m.
const (
	CellDegrees    = 0.018
	MinCellDegrees = 0.0025
)

// City is a city the sweep covers (D1).
type City struct {
	Key  string
	Name string
	Area Rect
}

// Cities are the cities prospecting knows; PROSPECTING_CITIES chooses which ones are swept (the
// first rollout is only Cali).
var Cities = []City{
	{Key: "cali", Name: "Cali", Area: Rect{LatLng{3.33, -76.60}, LatLng{3.51, -76.46}}},
	{Key: "jamundi", Name: "Jamundí", Area: Rect{LatLng{3.22, -76.57}, LatLng{3.29, -76.51}}},
	{Key: "yumbo", Name: "Yumbo", Area: Rect{LatLng{3.54, -76.52}, LatLng{3.60, -76.47}}},
	{Key: "palmira", Name: "Palmira", Area: Rect{LatLng{3.50, -76.33}, LatLng{3.57, -76.27}}},
}

// ErrUnknownCity is a city key prospecting does not know.
var ErrUnknownCity = errors.New("prospecting: unknown city")

// CityByKey finds a city.
func CityByKey(key string) (City, error) {
	for _, c := range Cities {
		if c.Key == strings.ToLower(strings.TrimSpace(key)) {
			return c, nil
		}
	}
	return City{}, ErrUnknownCity
}

// Category is a kind of business Booka serves (D2) and how Google is asked for it.
type Category struct {
	Key   string
	Name  string
	Query string // Text Search textQuery
	Type  string // Google's place type (Table A), with strict filtering
}

// Categories are the kinds of business the sweep asks for.
var Categories = []Category{
	{Key: "barber", Name: "Barbería", Query: "barbería", Type: "barber_shop"},
	{Key: "hair", Name: "Peluquería", Query: "peluquería", Type: "hair_salon"},
	{Key: "beauty", Name: "Salón de belleza", Query: "salón de belleza", Type: "beauty_salon"},
	{Key: "nails", Name: "Uñas", Query: "uñas manicure", Type: "nail_salon"},
	{Key: "spa", Name: "Spa", Query: "spa", Type: "spa"},
	{Key: "aesthetics", Name: "Estética", Query: "centro de estética", Type: "skin_care_clinic"},
}

// CategoryByKey finds a category.
func CategoryByKey(key string) (Category, bool) {
	for _, c := range Categories {
		if c.Key == key {
			return c, true
		}
	}
	return Category{}, false
}
