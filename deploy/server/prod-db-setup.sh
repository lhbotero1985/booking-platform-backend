#!/usr/bin/env bash
# One-off setup of the managed PostgreSQL cluster for PROD (phase 13). Runs on booking-prod as
# deploy. Reads the doadmin URI from /opt/booking/secrets/doadmin.url (0600). Generates the app
# role passwords here and stores them only on this server; prints no secret.
# Idempotent: existing roles/databases are kept and their passwords are NOT rotated.
set -euo pipefail
umask 077

SECRETS=/opt/booking/secrets
ADMIN_URL_FILE=$SECRETS/doadmin.url
[[ -s $ADMIN_URL_FILE ]] || { echo "missing $ADMIN_URL_FILE" >&2; exit 1; }
ADMIN_URL=$(<"$ADMIN_URL_FILE")
PSQL_IMAGE=postgres:17-alpine

pw() { head -c 32 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 40; }

psql_admin() { # $1 = database, SQL on stdin, extra args passed to psql
  local db=$1; shift
  local url="${ADMIN_URL%/*}/$db?sslmode=require"
  docker run --rm -i -e PGCONNECT_TIMEOUT=10 "$PSQL_IMAGE" \
    psql "$url" -v ON_ERROR_STOP=1 -q -X "$@"
}

for app in booking clinical; do
  f=$SECRETS/$app-db.env
  if [[ ! -s $f ]]; then
    printf 'MIGRATOR_PASSWORD=%s\nRUNTIME_PASSWORD=%s\n' "$(pw)" "$(pw)" >"$f"
  fi
  # shellcheck disable=SC1090
  . "$f"
  # Booka Clínica's migrations grant to and revoke from a role named app_runtime (as in its QA
  # stack): its runtime role must have that name, or those statements are skipped.
  rt=${app}_runtime
  [[ $app == clinical ]] && rt=app_runtime

  exists=$(psql_admin defaultdb -tA -c "SELECT 1 FROM pg_database WHERE datname='$app'")
  [[ $exists == 1 ]] || psql_admin defaultdb -c "CREATE DATABASE $app"

  psql_admin defaultdb -v app="$app" -v rt="$rt" -v mpw="$MIGRATOR_PASSWORD" -v rpw="$RUNTIME_PASSWORD" <<'SQL'
SELECT format('CREATE ROLE %I LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE', :'app' || '_migrator', :'mpw')
 WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'app' || '_migrator') \gexec
SELECT format('CREATE ROLE %I LOGIN PASSWORD %L NOSUPERUSER NOCREATEDB NOCREATEROLE', :'rt', :'rpw')
 WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = :'rt') \gexec
SELECT format('GRANT %I TO doadmin', :'app' || '_migrator') \gexec
SELECT format('ALTER DATABASE %I OWNER TO %I', :'app', :'app' || '_migrator') \gexec
SELECT format('REVOKE ALL ON DATABASE %I FROM PUBLIC', :'app') \gexec
SELECT format('GRANT CONNECT ON DATABASE %I TO %I', :'app', :'rt') \gexec
SQL
  [[ $app == booking ]] && psql_admin defaultdb -c "GRANT TEMPORARY ON DATABASE booking TO booking_runtime"

  ext="CREATE EXTENSION IF NOT EXISTS btree_gist; CREATE EXTENSION IF NOT EXISTS citext;"
  [[ $app == booking ]] && ext="CREATE EXTENSION IF NOT EXISTS postgis; $ext"
  psql_admin "$app" -v app="$app" <<SQL
$ext
SQL
  # Clinical records are append-only for the runtime role (no DELETE), as in its QA stack.
  table_privs="SELECT, INSERT, UPDATE, DELETE"
  [[ $app == clinical ]] && table_privs="SELECT, INSERT, UPDATE"
  psql_admin "$app" -v app="$app" -v rt="$rt" -v tp="$table_privs" <<'SQL'
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
SELECT format('GRANT USAGE ON SCHEMA public TO %I', :'rt') \gexec
SELECT format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public GRANT %s ON TABLES TO %I', :'app' || '_migrator', :'tp', :'rt') \gexec
SELECT format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO %I', :'app' || '_migrator', :'rt') \gexec
SELECT format('ALTER DEFAULT PRIVILEGES FOR ROLE %I IN SCHEMA public GRANT EXECUTE ON FUNCTIONS TO %I', :'app' || '_migrator', :'rt') \gexec
SQL
  echo "$app: database, roles and extensions ready"
done
