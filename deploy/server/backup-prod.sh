#!/usr/bin/env bash
# Off-site backups of Booka PROD (phase 13). Installed on booking-prod as
# /usr/local/bin/booking-backup and run daily by booking-backup.timer as deploy.
# See docs/operations/prod-deployment.md §Respaldos.
#
#   booking-backup                 daily: pg_dump of "booking" + tar of the images, encrypted with
#                                  age for the operator's offline key, uploaded to Spaces; on
#                                  Sundays also "verify"
#   booking-backup verify [FILE]   restore FILE (default: newest local dump) into a throwaway
#                                  PostGIS container and compare tables and migration version
#   booking-backup lifecycle       (once) Spaces expires every object after RETENTION_DAYS
#
# The managed cluster has its own daily backups and point-in-time recovery (7 days): that is the
# first way back. These copies cover the loss of the cluster or of the DO account, and 30 days.
# Booka Clínica backs up its own database and files (clinical-platform-backend).
set -euo pipefail
umask 077

DIR=/opt/booking/prod
SECRETS=/opt/booking/secrets
ENV_FILE=$DIR/.env
BACKUP_DIR=$DIR/backups
LOCK=$DIR/.deploy.lock # shared with booking-deploy: never dump during a migration
RECIPIENT=$DIR/backup-recipient.txt # age public key; the private key is NOT on this server
PREFIX=booking
KEEP_LOCAL=3
RETENTION_DAYS=30
MIN_FREE_MB=2048
PG_CLIENT=postgres:17-alpine@sha256:69bacad2d537e24ac7f3e54cf875c3f0c2e8a985a40db3f63d27ab777748cd67
PG_VERIFY=postgis/postgis:17-3.5@sha256:01a6a70e41e6c4467c8f55f6063555ed72db2d6662cd0d571040d42eadaeb6f6
AWS_CLI=amazon/aws-cli@sha256:7c55c4b0a46756763006bc78766dcbcbb30f1642f26a5ec73b31af255bff12bd
MEDIA_VOLUME=booking-prod_media

log() { printf '%s  %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$*"; }
die() { log "ERROR: $*" >&2; exit 1; }

env_value() { sed -n "s/^$1=//p" "$ENV_FILE" | tail -1; }
spaces_value() { sed -n "s/^$1=//p" "$SECRETS/spaces.env" | tail -1; }

# psql/pg_dump/pg_restore against the managed cluster as the owner of "booking" (migrator role),
# TLS verify-full; the password goes through the environment, never a command line.
pgc() {
  PGPASSWORD=$(env_value DB_MIGRATOR_PASSWORD) docker run --rm -i -e PGPASSWORD \
    -v "$SECRETS/do-ca.crt:/ca.crt:ro" "$PG_CLIENT" "$@"
}
conninfo() {
  printf 'host=%s port=%s dbname=booking user=booking_migrator sslmode=verify-full sslrootcert=/ca.crt' \
    "$(env_value DB_HOST)" "$(env_value DB_PORT)"
}

s3() { docker run --rm -i --env-file "$SECRETS/spaces.env" "$AWS_CLI" --endpoint-url "$(spaces_value SPACES_ENDPOINT)" "$@"; }
bucket() { spaces_value SPACES_BUCKET; }

# Encrypts $1 for the operator's key and uploads it as $2 (object key below the bucket).
upload() {
  local enc=$1.age
  age --encrypt --recipients-file "$RECIPIENT" --output "$enc" "$1" || die "age failed for $1"
  s3 s3 cp - "s3://$(bucket)/$2" --only-show-errors <"$enc" || { rm -f "$enc"; die "upload of $2 failed"; }
  rm -f "$enc"
}

newest() { find "$BACKUP_DIR" -maxdepth 1 -name 'daily-*.dump' -printf '%T@ %p\n' | sort -rn | head -1 | cut -d' ' -f2-; }

prune() {
  find "$BACKUP_DIR" -maxdepth 1 -name "$1" -printf '%T@ %p\n' | sort -rn |
    tail -n +$(($2 + 1)) | cut -d' ' -f2- | xargs -r rm -f
}

# One line per table ("<table>"), plus the applied migration version. $1: a psql runner.
snapshot() {
  "$@" -v ON_ERROR_STOP=1 -At -c "SELECT table_name FROM information_schema.tables
    WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name"
  echo "goose_version $("$@" -v ON_ERROR_STOP=1 -At -c "SELECT max(version_id) FROM goose_db_version")"
}

cmd_verify() {
  local file=${1:-$(newest)} name pw got src
  [[ -f $file ]] || die "no backup to verify"
  name=booking-verify-$$
  pw=$(head -c 24 /dev/urandom | base64 | tr -dc 'A-Za-z0-9')
  log "verify: restoring $(basename "$file") into a throwaway container"
  # shellcheck disable=SC2064 # expand now: the name is fixed for this run
  trap "docker rm -f $name >/dev/null 2>&1 || true" EXIT
  docker run -d --name "$name" --network none -e POSTGRES_PASSWORD="$pw" -e POSTGRES_DB=booking \
    --tmpfs /var/lib/postgresql/data:size=2g --memory 512m "$PG_VERIFY" >/dev/null
  # The image's entrypoint first runs a temporary server for its init scripts (PostGIS creates its
  # extensions there) and then restarts: wait for the end of that phase, not just for a server.
  local ready=false
  for _ in $(seq 1 90); do
    if docker logs "$name" 2>&1 | grep -q "PostgreSQL init process complete" &&
      docker exec "$name" pg_isready -U postgres -d booking >/dev/null 2>&1; then
      ready=true
      break
    fi
    sleep 2
  done
  $ready || die "verify: the throwaway database did not start"
  docker exec -i "$name" pg_restore -U postgres -d booking --no-owner --no-acl --exit-on-error <"$file" ||
    die "restore failed"
  got=$(snapshot docker exec -i "$name" psql -U postgres -d booking)
  src=$(snapshot pgc psql "$(conninfo)")
  if [[ $(sed '$d' <<<"$src") != "$(sed '$d' <<<"$got")" ]]; then
    diff <(echo "$src") <(echo "$got") || true
    die "verify: restored tables differ from the live database"
  fi
  [[ $(tail -1 <<<"$src") == "$(tail -1 <<<"$got")" ]] || die "verify: migration version differs"
  log "verify OK: $(($(wc -l <<<"$got") - 1)) tables, $(tail -1 <<<"$got")"
}

cmd_daily() {
  local free stamp db media
  [[ -s $RECIPIENT ]] || die "$RECIPIENT missing (age public key of the operator)"
  install -d -m 700 "$BACKUP_DIR"
  free=$(df -Pm "$BACKUP_DIR" | awk 'NR==2 {print $4}')
  ((free >= MIN_FREE_MB)) || die "only ${free} MB free"
  exec 9>"$LOCK"
  flock -w 900 9 || die "a deployment holds the lock"
  stamp=$(date -u +%Y%m%dT%H%M%SZ)

  db=$BACKUP_DIR/daily-$stamp.dump
  pgc pg_dump -Fc "$(conninfo)" >"$db.partial" || { rm -f "$db.partial"; die "pg_dump failed"; }
  # A truncated or corrupt archive fails here.
  pgc pg_restore --list <"$db.partial" >/dev/null || { rm -f "$db.partial"; die "archive is not readable"; }
  mv "$db.partial" "$db"
  flock -u 9
  upload "$db" "$PREFIX/db/$(basename "$db").age"
  log "database $(basename "$db") ($(du -h "$db" | cut -f1)) uploaded"

  media=$BACKUP_DIR/media-$stamp.tar.gz
  docker run --rm -v "$MEDIA_VOLUME:/m:ro" "$PG_CLIENT" tar -C /m -czf - . >"$media" ||
    { rm -f "$media"; die "media archive failed"; }
  upload "$media" "$PREFIX/media/$(basename "$media").age"
  log "images $(basename "$media") ($(du -h "$media" | cut -f1)) uploaded"
  rm -f "$media"

  [[ $(date -u +%u) != 7 ]] || cmd_verify "$db"
  prune 'daily-*.dump' "$KEEP_LOCAL"
  printf '%s ok %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$(basename "$db")" >"$BACKUP_DIR/last-backup"
}

# One rule for the whole bucket (Booka and Booka Clínica share it): putting a lifecycle replaces
# the previous one, so a per-prefix rule of one application would erase the other's.
cmd_lifecycle() {
  local rules
  rules=$(printf '{"Rules":[{"ID":"expire-all","Status":"Enabled","Filter":{"Prefix":""},"Expiration":{"Days":%d}}]}' \
    "$RETENTION_DAYS")
  s3 s3api put-bucket-lifecycle-configuration --bucket "$(bucket)" --lifecycle-configuration "$rules"
  s3 s3api get-bucket-lifecycle-configuration --bucket "$(bucket)"
}

case ${1:-daily} in
  daily) cmd_daily ;;
  verify) cmd_verify "${2:-}" ;;
  lifecycle) cmd_lifecycle ;;
  *) die "usage: booking-backup [daily | verify [FILE] | lifecycle]" ;;
esac
