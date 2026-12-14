#!/usr/bin/env bash
# Creates /opt/booking/prod/.env for PROD (phase 13) if it does not exist yet. Run as deploy on
# booking-prod after deploy/server/prod-db-setup.sh:
#   ssh deploy@HOST 'bash -s' < deploy/server/prod-env.sh
#
# Database passwords come from /opt/booking/secrets/booking-db.env (generated on this server by
# prod-db-setup.sh) and the private host from the doadmin URI; nothing is printed. The secrets of
# third parties (Resend, Wompi, WhatsApp) and the Booka Clínica keys stay EMPTY: the operator
# fills them on the server (docs/operations/prod-deployment.md), never through Git or chat.
set -euo pipefail

DIR=/opt/booking/prod
ENV_FILE=$DIR/.env
SECRETS=/opt/booking/secrets
ROOT=booka.com.co

install -d -m 750 "$DIR"
if [[ -f "$ENV_FILE" ]]; then
  echo "$ENV_FILE already exists; not touching secrets"
  exit 0
fi
[[ -s $SECRETS/booking-db.env && -s $SECRETS/doadmin.url ]] ||
  { echo "run prod-db-setup.sh first" >&2; exit 1; }

# shellcheck source=/dev/null
. "$SECRETS/booking-db.env"
admin=$(<"$SECRETS/doadmin.url")
hostport=${admin#*@}
hostport=${hostport%%/*}
db_host=${hostport%:*}
db_port=${hostport##*:}

umask 077
cat >"$ENV_FILE" <<EOF
# booking-platform PROD — generated $(date -u +%Y-%m-%dT%H:%M:%SZ) by deploy/server/prod-env.sh
# Real secrets: do not copy outside this server.

# Managed PostgreSQL (booking-prod-db), private network, TLS verify-full.
DB_HOST=$db_host
DB_PORT=$db_port
DB_MIGRATOR_PASSWORD=$MIGRATOR_PASSWORD
DB_RUNTIME_PASSWORD=$RUNTIME_PASSWORD

ROOT_DOMAIN=$ROOT
SITE_DOMAIN=api.$ROOT
APP_DOMAIN=app.$ROOT
ADMIN_DOMAIN=admin.$ROOT
CLINICAL_DOMAIN=clinica.$ROOT
CLINICAL_API_DOMAIN=api-clinica.$ROOT
# Email links (/verify-email, /reset-password) open the customers' portal.
PUBLIC_APP_URL=https://app.$ROOT
APPOINTMENT_RESCHEDULE_URL=https://app.$ROOT/citas/reagendar
# Exact origins allowed for cookie-authenticated mutations (CSRF check) and CORS.
CORS_ALLOWED_ORIGINS=https://app.$ROOT,https://admin.$ROOT,https://clinica.$ROOT

# Resend (SMTP password): an API key with "Sending access" to $ROOT only. REQUIRED.
RESEND_API_KEY=
SMTP_FROM="Booka <no-reply@$ROOT>"

# Wompi production keys (P47). Leave PAYMENT_GATEWAY=none until all four are set, then wompi.
PAYMENT_GATEWAY=none
WOMPI_PUBLIC_KEY=
WOMPI_PRIVATE_KEY=
WOMPI_EVENTS_SECRET=
WOMPI_INTEGRITY_SECRET=

# WhatsApp (P17): only with the verified business and the production number of Meta.
WHATSAPP_ENABLED=false
WHATSAPP_ACCESS_TOKEN=
WHATSAPP_PHONE_NUMBER_ID=
WHATSAPP_BUSINESS_ACCOUNT_ID=
WHATSAPP_APP_SECRET=
WHATSAPP_WEBHOOK_VERIFY_TOKEN=

# Booka Clínica (ADR-0034): PROD keys, generated for PROD only. Empty: clinical access off.
CLINICAL_TOKEN_KEY_ID=
CLINICAL_TOKEN_SIGNING_KEY=
CLINICAL_ANCHOR_PUBLIC_KEY=

# Set by each deployment; the first one is manual (docs/operations/prod-deployment.md).
API_IMAGE=
EOF
chmod 600 "$ENV_FILE"
echo "created $ENV_FILE (0600); fill RESEND_API_KEY before the first deployment"
