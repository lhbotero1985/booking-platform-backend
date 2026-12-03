package httpapi_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	httpapi "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/interfaces/http"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// anchorSvc is an in-memory anchor service: the first hash of a position stays.
type anchorSvc struct {
	stored   map[string][]byte
	afterSeq int64
}

func (s *anchorSvc) RecordClinicalAnchors(_ context.Context, batch []application.ClinicalAnchor) (conflicts, latest []application.ClinicalAnchor, err error) {
	for _, a := range batch {
		if len(a.Hash) != 32 {
			return nil, nil, application.ErrInvalidAnchors
		}
		k := a.BusinessID.String() + "/" + strconv.FormatInt(a.Seq, 10)
		if old, ok := s.stored[k]; ok {
			if !bytes.Equal(old, a.Hash) {
				conflicts = append(conflicts, a)
			}
			continue
		}
		s.stored[k] = a.Hash
	}
	latest = append(latest, application.ClinicalAnchor{BusinessID: batch[0].BusinessID, Seq: 7, Hash: batch[0].Hash})
	return conflicts, latest, nil
}

func (s *anchorSvc) ClinicalAnchorsOf(_ context.Context, businessID uuid.UUID, afterSeq int64) ([]application.ClinicalAnchor, error) {
	s.afterSeq = afterSeq
	var out []application.ClinicalAnchor
	for k, h := range s.stored {
		if strings.HasPrefix(k, businessID.String()+"/") {
			seq, _ := strconv.ParseInt(strings.TrimPrefix(k, businessID.String()+"/"), 10, 64)
			out = append(out, application.ClinicalAnchor{BusinessID: businessID, Seq: seq, Hash: h})
		}
	}
	return out, nil
}

// TestClinicalAnchors (C3.0): only requests signed by Booka Clínica's key, recent and over the
// exact method, path and body, are accepted; a rewritten position is reported as a conflict.
func TestClinicalAnchors(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, otherPriv, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := &anchorSvc{stored: map[string][]byte{}}
	rt := httpx.NewRouter()
	httpapi.NewClinicalTokens(nil, nil, func(h http.Handler) http.Handler { return h }, logger).
		WithAnchors(svc, pub, func() time.Time { return now }).Routes(rt)

	biz := uuid.New()
	hash := bytes.Repeat([]byte{7}, 32)
	body := []byte(`{"anchors":[{"businessId":"` + biz.String() + `","seq":42,"hash":"` + hex.EncodeToString(hash) + `"}]}`)
	send := func(method, path string, body []byte, key ed25519.PrivateKey, ts time.Time, signedBody []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, path, bytes.NewReader(body))
		if key != nil {
			req.Header.Set(httpapi.HeaderClinicalTimestamp, strconv.FormatInt(ts.Unix(), 10))
			req.Header.Set(httpapi.HeaderClinicalSignature, base64.RawURLEncoding.EncodeToString(
				ed25519.Sign(key, httpapi.AnchorMessage(method, path, ts.Unix(), signedBody))))
		}
		rec := httptest.NewRecorder()
		rt.ServeHTTP(rec, req)
		return rec
	}
	const post = "/api/v1/clinical/access-anchors"
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"unsigned":       send("POST", post, body, nil, now, body),
		"another key":    send("POST", post, body, otherPriv, now, body),
		"old":            send("POST", post, body, priv, now.Add(-6*time.Minute), body),
		"future":         send("POST", post, body, priv, now.Add(6*time.Minute), body),
		"body changed":   send("POST", post, body, priv, now, append([]byte(" "), body...)),
		"path of a list": send("POST", post, body, priv, now, nil),
	} {
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "INVALID_SIGNATURE") {
			t.Errorf("%s = %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if rec := send("POST", post, body, priv, now.Add(-4*time.Minute), body); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"conflicts":[]`) {
		t.Fatalf("signed = %d %s", rec.Code, rec.Body.String())
	}
	// The same anchor again is harmless; another hash for the same position is a conflict.
	if rec := send("POST", post, body, priv, now, body); !strings.Contains(rec.Body.String(), `"conflicts":[]`) {
		t.Errorf("repeated = %s", rec.Body.String())
	}
	rewritten := bytes.Replace(body, []byte(hex.EncodeToString(hash)), []byte(strings.Repeat("ab", 32)), 1)
	if rec := send("POST", post, rewritten, priv, now, rewritten); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"seq":42`) ||
		!strings.Contains(rec.Body.String(), `"latest":[{"businessId":"`+biz.String()+`","seq":7`) {
		t.Errorf("conflict = %d %s", rec.Code, rec.Body.String())
	}
	bad := []byte(`{"anchors":[{"businessId":"` + biz.String() + `","seq":1,"hash":"zz"}]}`)
	if rec := send("POST", post, bad, priv, now, bad); rec.Code != http.StatusBadRequest {
		t.Errorf("bad hash = %d", rec.Code)
	}

	list := "/api/v1/clinical/access-anchors/" + biz.String()
	if rec := send("GET", list, nil, priv, now, nil); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), hex.EncodeToString(hash)) {
		t.Errorf("list = %d %s", rec.Code, rec.Body.String())
	}
	if rec := send("GET", list+"?afterSeq=40", nil, priv, now, nil); rec.Code != http.StatusOK || svc.afterSeq != 40 {
		t.Errorf("page after 40 = %d, after %d", rec.Code, svc.afterSeq)
	}
	if rec := send("GET", list+"?afterSeq=-1", nil, priv, now, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("bad afterSeq = %d", rec.Code)
	}
	if rec := send("GET", list, nil, otherPriv, now, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("list with another key = %d", rec.Code)
	}

	// Without Booka Clínica's key the routes do not exist.
	off := httpx.NewRouter()
	httpapi.NewClinicalTokens(nil, nil, func(h http.Handler) http.Handler { return h }, logger).Routes(off)
	req := httptest.NewRequestWithContext(t.Context(), "POST", post, bytes.NewReader(body))
	rec := httptest.NewRecorder()
	off.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("without key = %d", rec.Code)
	}
}

// TestAnchorMessageFormat pins the signed message: Booka Clínica's bookaanchor.Message has the same
// test with the same expected bytes, so the two repositories cannot drift apart.
func TestAnchorMessageFormat(t *testing.T) {
	got := string(httpapi.AnchorMessage("POST", "/api/v1/clinical/access-anchors", 1700000000, []byte("{}")))
	want := "booka-clinical-anchor-v1\nPOST\n/api/v1/clinical/access-anchors\n1700000000\n" +
		"44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
	if got != want {
		t.Fatalf("message = %q", got)
	}
}
