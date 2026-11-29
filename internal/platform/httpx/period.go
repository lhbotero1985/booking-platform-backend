package httpx

import (
	"errors"
	"net/http"

	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// CodeInvalidRange is a metrics range with to before from or longer than its grouping allows.
const CodeInvalidRange = "INVALID_RANGE"

// WritePeriodProblem maps the errors of period.Parse to 400 problems and reports whether err was
// one of them (the platform metrics, ADR-0027).
func WritePeriodProblem(w http.ResponseWriter, r *http.Request, err error) bool {
	var inv *period.InvalidError
	switch {
	case errors.As(err, &inv):
		p := NewProblem(http.StatusBadRequest, CodeInvalidRequest, "one or more fields are invalid")
		for _, f := range inv.Fields {
			p.Errors = append(p.Errors, FieldError{Field: f.Field, Message: f.Code})
		}
		WriteProblem(w, r, p)
	case errors.Is(err, period.ErrInvalidRange):
		WriteProblem(w, r, NewProblem(http.StatusBadRequest, CodeInvalidRange,
			"to must not be before from; at most 366 days by day and five years by week, month or year"))
	default:
		return false
	}
	return true
}

// PeriodQuery reads from, to, groupBy and tz of the query string.
func PeriodQuery(r *http.Request) period.Query {
	q := r.URL.Query()
	return period.Query{From: q.Get("from"), To: q.Get("to"), GroupBy: q.Get("groupBy"), TimeZone: q.Get("tz")}
}
