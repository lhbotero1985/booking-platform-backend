package app

import (
	"crypto/ed25519"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/clinicaltoken"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	identityhttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/interfaces/http"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
)

// NewClinicalTokens enables the tokens of Booka Clínica (ADR-0034) on the identity service and
// returns their HTTP handler. With CLINICAL_TOKEN_SIGNING_KEY the configured key signs; without it
// development and test use a random key per process (tokens die on restart) and QA/PROD leave the
// feature off (both routes answer 404). products is the status of Booka Clínica per business (the
// subscriptions service, C1.5): only a business that has or had the product gets tokens.
func NewClinicalTokens(cfg config.Config, identity *application.Service, products application.ClinicalProducts,
	anchors application.ClinicalAnchorStore, requireAuth func(http.Handler) http.Handler, logger *slog.Logger) (*identityhttp.ClinicalTokens, error) {
	identity.SetClinicalProducts(products)
	var (
		signer *clinicaltoken.Signer
		err    error
	)
	switch {
	case cfg.ClinicalToken.SigningKey != nil:
		signer, err = clinicaltoken.New(cfg.ClinicalToken.SigningKey, cfg.ClinicalToken.KeyID, cfg.PublicAPIURL)
	case cfg.Env == config.EnvDevelopment || cfg.Env == config.EnvTest:
		signer, err = clinicaltoken.Ephemeral(cfg.PublicAPIURL)
		if err == nil {
			logger.Warn("clinical tokens use a random key (development only)", slog.String("kid", signer.KeyID()))
		}
	}
	if err != nil {
		return nil, err
	}
	if signer == nil {
		return withAnchors(identityhttp.NewClinicalTokens(identity, nil, requireAuth, logger), cfg, identity, anchors), nil
	}
	identity.SetClinicalSigner(signer, cfg.ClinicalToken.TTL)
	return withAnchors(identityhttp.NewClinicalTokens(identity, signer.JWKS(), requireAuth, logger), cfg, identity, anchors), nil
}

// withAnchors enables the anchors of the clinical access log (C3.0) when
// CLINICAL_ANCHOR_PUBLIC_KEY is set (any environment: without the clinical backend's public key
// nothing can be verified, so the routes stay 404).
func withAnchors(h *identityhttp.ClinicalTokens, cfg config.Config, identity *application.Service, store application.ClinicalAnchorStore) *identityhttp.ClinicalTokens {
	if cfg.ClinicalToken.AnchorPublicKey == nil || store == nil {
		return h
	}
	identity.SetClinicalAnchors(store)
	return h.WithAnchors(identity, ed25519.PublicKey(cfg.ClinicalToken.AnchorPublicKey), time.Now)
}

// NewClinicalAnchorStore is the store of the anchors of Booka Clínica's access log (C3.0).
func NewClinicalAnchorStore(pool *pgxpool.Pool) application.ClinicalAnchorStore {
	return idpg.NewStore(pool, nil)
}
