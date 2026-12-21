package googleplaces

import (
	"context"
	"strings"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/domain"
)

// Fake answers with synthetic places in Cali, without calling Google (PROSPECTING_GOOGLE_PLACES_KEY
// "fake", development and test only). The phones are reserved test numbers.
type Fake struct{}

var _ application.Places = Fake{}

type fakePlace struct {
	id, typ string
	d       domain.Details
}

var fakePlaces = []fakePlace{
	{"fake-barber-1", "barber_shop", domain.Details{Name: "Barbería El Corte Fino", Address: "Cra. 5 #10-20, Granada, Cali", Phone: "+573005550901", Rating: 4.7, RatingsCount: 212, HasHours: true, GoogleStatus: domain.GoogleOperational, Lat: 3.4570, Lng: -76.5330}},
	{"fake-barber-2", "barber_shop", domain.Details{Name: "Studio 33 Barber", Address: "Cl. 16 #100-30, Cali", Phone: "+573005550902", Website: "https://www.instagram.com/studio33barber", Rating: 4.8, RatingsCount: 90, HasHours: true, GoogleStatus: domain.GoogleOperational, Lat: 3.3770, Lng: -76.5390}},
	{"fake-barber-3", "barber_shop", domain.Details{Name: "Barber Club Pance", Address: "Pance, Cali", Phone: "+573005550903", Website: "https://booksy.com/es-co/barberclub", Rating: 4.9, RatingsCount: 300, HasHours: true, GoogleStatus: domain.GoogleOperational, Lat: 3.3400, Lng: -76.5300}},
	{"fake-barber-4", "barber_shop", domain.Details{Name: "La Barbería del Barrio", Address: "Siloé, Cali", Rating: 4.1, RatingsCount: 8, GoogleStatus: domain.GoogleOperational, Lat: 3.4300, Lng: -76.5600}},
	{"fake-hair-1", "hair_salon", domain.Details{Name: "Peluquería Estilos", Address: "Av. 6N #20-10, Cali", Phone: "+573005550904", Website: "https://wa.me/573005550904", Rating: 4.5, RatingsCount: 97, HasHours: true, GoogleStatus: domain.GoogleOperational, Lat: 3.4700, Lng: -76.5280}},
	{"fake-beauty-1", "beauty_salon", domain.Details{Name: "Salón Bella Cali", Address: "San Fernando, Cali", Phone: "+573005550905", Website: "https://salonbella.example.test", Rating: 4.4, RatingsCount: 60, HasHours: true, GoogleStatus: domain.GoogleOperational, Lat: 3.4370, Lng: -76.5420}},
	{"fake-nails-1", "nail_salon", domain.Details{Name: "Uñas Divinas", Address: "Ciudad Jardín, Cali", Phone: "+573005550906", Rating: 4.8, RatingsCount: 150, HasHours: true, GoogleStatus: domain.GoogleOperational, Lat: 3.3650, Lng: -76.5330}},
	{"fake-spa-1", "spa", domain.Details{Name: "Spa Cerrado", Address: "Cali", Phone: "+573005550907", Rating: 4.0, RatingsCount: 20, GoogleStatus: domain.GoogleClosedPermanently, Lat: 3.4500, Lng: -76.5200}},
	{"fake-aesthetics-1", "skin_care_clinic", domain.Details{Name: "Centro de Estética Piel", Address: "Tequendama, Cali", Phone: "+573005550908", Website: "https://www.facebook.com/esteticapiel", Rating: 4.6, RatingsCount: 45, GoogleStatus: domain.GoogleOperational, Lat: 3.4200, Lng: -76.5400}},
}

// SearchIDs implements application.Places.
func (Fake) SearchIDs(_ context.Context, req application.SearchRequest) (application.SearchPage, error) {
	var out application.SearchPage
	for _, p := range fakePlaces {
		if p.typ == req.Type && p.d.Lat >= req.Area.Low.Lat && p.d.Lat < req.Area.High.Lat &&
			p.d.Lng >= req.Area.Low.Lng && p.d.Lng < req.Area.High.Lng {
			out.IDs = append(out.IDs, p.id)
		}
	}
	return out, nil
}

// Details implements application.Places.
func (Fake) Details(_ context.Context, placeID string) (domain.Details, error) {
	for _, p := range fakePlaces {
		if p.id == placeID {
			d := p.d
			d.MapsURL = "https://maps.google.com/?cid=" + strings.TrimPrefix(p.id, "fake-")
			d.PrimaryType = p.typ
			return d, nil
		}
	}
	return domain.Details{}, application.ErrPlaceNotFound
}
