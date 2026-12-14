#!/usr/bin/env bash
# End-to-end check of the Phase 2 flows against a deployed environment (T3.7). Synthetic data
# only: creates a throwaway user qa-e2e-<random>@example.test.
#
#   scripts/e2e-qa.sh BASE_URL MAILPIT_URL
#   BASE_URL     public API, e.g. https://booking-platform-col.duckdns.org
#   MAILPIT_URL  Mailpit API through an SSH tunnel, e.g. http://127.0.0.1:18025
#                (ssh -N -L 18025:127.0.0.1:8025 deploy@HOST)
#   CURL_EXTRA   optional extra curl options (e.g. --resolve host:443:IP when local DNS fails)
#   APP_URL      PUBLIC_APP_URL of the environment (the portal that opens the email links);
#                default BASE_URL. QA: https://booka-app-qa.duckdns.org (P-6)
#   RESCHEDULE_URL  APPOINTMENT_RESCHEDULE_URL of the environment (the emails' "Reagendar"
#                button); default the API's own /citas/reagendar.
#                QA: https://booka-app-qa.duckdns.org/citas/reagendar (F9.5)
#   SKIP_RATE_LIMIT=1 skips the rate-limit check (it blocks auth endpoints for this IP ~1 min)
#   WHATSAPP_TEST_PHONE (optional) E.164 test recipient of Meta (and in WHATSAPP_ALLOWLIST): one
#                real WhatsApp is sent to it through the worker
#   ADMIN_EMAIL / ADMIN_PASSWORD (optional) run the business onboarding checks as PLATFORM_ADMIN;
#                each run leaves one SUSPENDED business "QA E2E <timestamp>" behind
# Each run also leaves two self-service businesses "QA E2E propia <timestamp>" (P-11) whose 7-day
# demos then expire on their own.
#
# Exit status: number of failed checks (0 = all green).
set -uo pipefail

B=${1:?BASE_URL}
M=${2:?MAILPIT_URL}
APP=${APP_URL:-$B}
RESCHEDULE=${RESCHEDULE_URL:-$B/citas/reagendar}
read -r -a X <<<"${CURL_EXTRA:-}"
J='Content-Type: application/json'
EMAIL="qa-e2e-$(date +%s)-$RANDOM@example.test"
PW1="primera clave de prueba e2e"
PW2="segunda clave de prueba e2e"
PW3="tercera clave de prueba e2e"
fails=0

check() { # name expected(regex) got
  if [[ $3 =~ ^($2)$ ]]; then
    printf 'PASS  %-55s %s\n' "$1" "$3"
  else
    printf 'FAIL  %-55s got %s, want %s\n' "$1" "$3" "$2"
    fails=$((fails + 1))
  fi
}

# status METHOD PATH [JSON] [TOKEN] -> HTTP status. Body and headers go to files because callers
# run it inside $(...) (a subshell); read them with json / hdrs / token.
status() {
  local args=(-s "${X[@]}" -X "$1" "$B$2" -D "$tmp/h" -o "$tmp/b" -w '%{http_code}')
  [[ -n ${3:-} ]] && args+=(-H "$J" -d "$3")
  [[ -n ${4:-} ]] && args+=(-H "Authorization: Bearer $4")
  [[ -n ${5:-} ]] && args+=(-H "$5")
  local code wait
  for _ in 1 2 3 4 5 6; do
    code=$(curl "${args[@]}")
    # The auth endpoints allow 10 requests/min per IP: honour Retry-After instead of failing
    # (except in the rate-limit check itself, NO_RETRY=1).
    [[ $code == 429 && ${NO_RETRY:-0} != 1 ]] || break
    wait=$(tr -d '\r' <"$tmp/h" | sed -n 's/^[Rr]etry-[Aa]fter: *//p')
    sleep "$((${wait:-10} + 1))"
  done
  echo "$code"
}

json() { jq -r "$1" "$tmp/b" 2>/dev/null; }
# as_app PATH NAME PLATFORM VERSION [TOKEN] -> HTTP status of a GET sent as a mobile app (G-17).
as_app() {
  local args=(-s "${X[@]}" "$B$1" -D "$tmp/h" -o "$tmp/b" -w '%{http_code}'
    -H "X-App-Name: $2" -H "X-App-Platform: $3" -H "X-App-Version: $4")
  [[ -n ${5:-} ]] && args+=(-H "Authorization: Bearer $5")
  curl "${args[@]}"
}
# web_window EMAIL PASSWORD -> seconds between the idle and the absolute expiry of a WEB login
# (the cookie is not kept: the session just expires).
web_window() {
  status POST /api/v1/auth/login "{\"email\":\"$1\",\"password\":\"$2\",\"clientType\":\"WEB\"}" >/dev/null
  json '[.expiresAt, .idleExpiresAt] | map(.[0:19] + "Z" | fromdate) | .[0] - .[1]'
}
hdrs() { tr -d '\r' <"$tmp/h"; }
token() { json '.token // empty'; }

login() { # email password -> status (read the token with token right after)
  status POST /api/v1/auth/login "{\"email\":\"$1\",\"password\":\"$2\",\"clientType\":\"MOBILE\"}"
}

# mail_link PATH_FRAGMENT [EMAIL] -> newest link in the mailbox (default: the e2e user)
# containing it (waits up to 30 s)
mail_link() {
  local id link to=${2:-$EMAIL}
  for _ in $(seq 1 30); do
    for id in $(curl -s "$M/api/v1/search?query=to:$to" | jq -r '.messages[].ID'); do
      link=$(curl -s "$M/api/v1/message/$id" | jq -r '.Text' |
        grep -o "https://[^ ]*$1?token=[A-Za-z0-9_%.-]*" | head -1)
      [[ -n $link ]] && { echo "$link"; return; }
    done
    sleep 1
  done
}

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
echo "user: $EMAIL"

# --- platform ----------------------------------------------------------------------------
check "GET /healthz" 200 "$(status GET /healthz)"
echo "      version $(json .version)"
check "GET /readyz" 200 "$(status GET /readyz)"
check "HSTS header" 1 "$(grep -ci '^strict-transport-security: max-age=31536000' <<<"$(hdrs)")"
check "no Server header" 0 "$(grep -ci '^server:' <<<"$(hdrs)")"
check "X-Request-ID header" 1 "$(grep -ci '^x-request-id:' <<<"$(hdrs)")"
check "unknown route -> problem+json 404" 404 "$(status GET /api/v1/does-not-exist)"
check "  content type application/problem+json" 1 "$(grep -ci '^content-type: application/problem+json' <<<"$(hdrs)")"

# --- registration and email verification ---------------------------------------------------
check "register" 202 "$(status POST /api/v1/auth/register "{\"email\":\"$EMAIL\",\"password\":\"$PW1\",\"fullName\":\"QA E2E\",\"phone\":\"300 123 4567\"}")"
check "register again (no enumeration)" 202 "$(status POST /api/v1/auth/register "{\"email\":\"$EMAIL\",\"password\":\"$PW1\",\"fullName\":\"QA E2E\",\"phone\":\"300 123 4567\"}")"
check "register weak password" '400|422' "$(status POST /api/v1/auth/register "{\"email\":\"x$EMAIL\",\"password\":\"password\",\"fullName\":\"QA\",\"phone\":\"3001234567\"}")"
check "register without phone" 400 "$(status POST /api/v1/auth/register "{\"email\":\"z$EMAIL\",\"password\":\"$PW1\",\"fullName\":\"QA\"}")"
check "register unknown field" '400|422' "$(status POST /api/v1/auth/register "{\"email\":\"y$EMAIL\",\"password\":\"$PW1\",\"fullName\":\"QA\",\"phone\":\"3001234567\",\"role\":\"PLATFORM_ADMIN\"}")"
check "login before verification" '401|403' "$(login "$EMAIL" "$PW1")"
link=$(mail_link verify-email)
check "verification email received" 1 "$([[ -n $link ]] && echo 1 || echo 0)"
check "  link points to PUBLIC_APP_URL" 1 "$([[ $link == "$APP"/verify-email* ]] && echo 1 || echo 0)"
vtok=${link##*token=}
check "verify email" 200 "$(status POST /api/v1/auth/verify-email "{\"token\":\"$vtok\"}")"
check "verify email token reuse" '400|401|404|410|422' "$(status POST /api/v1/auth/verify-email "{\"token\":\"$vtok\"}")"
check "resend verification (verified: still 202)" 202 "$(status POST /api/v1/auth/verify-email/resend "{\"email\":\"$EMAIL\"}")"

# --- login, session, me ------------------------------------------------------------------
check "login wrong password" 401 "$(login "$EMAIL" "not the password at all")"
check "login unknown email (same answer)" 401 "$(login "nobody-$EMAIL" "$PW1")"
check "login" 200 "$(login "$EMAIL" "$PW1")"
T1=$(token)
check "  opaque session token bp_s_" 1 "$([[ $T1 == bp_s_* ]] && echo 1 || echo 0)"
check "GET /me" 200 "$(status GET /api/v1/me "" "$T1")"
check "  /me email" "$EMAIL" "$(json .email)"
check "  /me no password hash" 0 "$(grep -ci 'hash\|argon' "$tmp/b")"
check "GET /me without token" 401 "$(status GET /api/v1/me)"
check "GET /me forged token" 401 "$(status GET /api/v1/me "" "bp_s_forged-token-value")"
check "GET /me/memberships" 200 "$(status GET /api/v1/me/memberships "" "$T1")"
check "  no memberships yet" 0 "$(json '.items | length')"
# P-3: the account changes its name (and back, the rest of the run expects "QA E2E").
check "rename the account (P-3)" "200 QA E2E Nuevo" "$(status PATCH /api/v1/me '{"fullName":"  QA  E2E Nuevo "}' "$T1") $(json .fullName)"
check "  the email does not change here" 400 "$(status PATCH /api/v1/me "{\"email\":\"x$EMAIL\"}" "$T1")"
check "  back to the old name" "200 QA E2E" "$(status PATCH /api/v1/me '{"fullName":"QA E2E"}' "$T1") $(json .fullName)"

# --- geography (Phase 4): public reference data, writes only for PLATFORM_ADMIN ------------
check "GET /countries" 200 "$(status GET /api/v1/countries)"
check "  Colombia COP +57" "CO COP \+57" "$(json '.items[] | select(.code=="CO") | "\(.code) \(.defaultCurrency) \(.phoneCode)"')"
check "GET /countries/CO/divisions" 200 "$(status GET /api/v1/countries/CO/divisions)"
check "  Antioquia, Valle del Cauca" "CO-ANT,CO-VAC" "$(json '[.items[].code] | join(",")')"
valle=$(json '.items[] | select(.code=="CO-VAC") | .id')
antioquia=$(json '.items[] | select(.code=="CO-ANT") | .id')
check "GET Valle del Cauca cities" 200 "$(status GET "/api/v1/divisions/$valle/cities")"
check "  Cali, Yumbo (America/Bogota)" "Cali,Yumbo America/Bogota" "$(json '[.items[].name] | join(",")') $(json '[.items[].timeZone] | unique | join(",")')"
check "  each with its center (P-18)" "3.4516 -76.532 true" "$(json '.items[] | select(.name == "Cali") | "\(.center.latitude) \(.center.longitude)"') $(json 'all(.items[]; .center != null)')"
check "GET Antioquia cities" 200 "$(status GET "/api/v1/divisions/$antioquia/cities")"
check "  Itagüí, Medellín" "Itagüí,Medellín" "$(json '[.items[].name] | join(",")')"
check "unknown country -> 404" 404 "$(status GET /api/v1/countries/ZZ/divisions)"
check "admin write without token" 401 "$(status POST /api/v1/admin/cities "{\"divisionId\":\"$valle\",\"name\":\"Palmira\",\"timeZone\":\"America/Bogota\"}")"
check "admin write as normal user" 403 "$(status POST /api/v1/admin/cities "{\"divisionId\":\"$valle\",\"name\":\"Palmira\",\"timeZone\":\"America/Bogota\"}" "$T1")"
check "admin geography reads as normal user (P-2)" "403 403 403" "$(status GET /api/v1/admin/countries "" "$T1") $(status GET /api/v1/admin/countries/CO/divisions "" "$T1") $(status GET "/api/v1/admin/divisions/$valle/cities" "" "$T1")"

# --- app versions (G-17): public lookup; changes only for PLATFORM_ADMIN ----------------------
check "app version lookup (G-17)" "200 customer android" "$(status GET '/api/v1/app-versions?app=customer&platform=android&version=1.0.0') $(json '"\(.app) \(.platform)"')"
check "  invalid parameters -> 400" "400 INVALID_APP INVALID_APP_VERSION" "$(status GET '/api/v1/app-versions?app=web&platform=android&version=1.0') $(json '[.errors[].message] | join(" ")')"
check "  app versions as normal user -> 403" "403 403" "$(status GET /api/v1/admin/app-versions "" "$T1") $(status PUT /api/v1/admin/app-versions/specialist/ios '{"latestVersion":"99.0.0","storeUrl":"https://apps.apple.com/co/app/x/id1"}' "$T1")"
check "  invalid app headers -> 400 naming them" "400 X-App-Version" "$(as_app /api/v1/countries customer android v1) $(json '.errors[0].field')"

# --- business onboarding (Phase 4, PLATFORM_ADMIN; optional: needs ADMIN_EMAIL/ADMIN_PASSWORD) --
cali=$(curl -s "${X[@]}" "$B/api/v1/divisions/$valle/cities" | jq -r '.items[] | select(.name=="Cali") | .id')
check "business list as normal user" 403 "$(status GET /api/v1/admin/businesses "" "$T1")"

# --- self-service onboarding (ADR-0018): ACTIVE business + 7-day demo, one per account --------
check "web session of a customer: 12 h idle, 7 days" 561600 "$(web_window "$EMAIL" "$PW1")"
own="{\"types\":[\"barberia\",\"unas\"],\"name\":\"QA E2E propia $(date +%s)\",\"contactPhone\":\"3001234567\",\"cityId\":\"$cali\",\"addressLine\":\"Calle 1\",\"acquisitionChannel\":\"INSTAGRAM\"}"
check "self-service business" 201 "$(status POST /api/v1/businesses "$own" "$T1")"
check "  ACTIVE at once (demo)" ACTIVE "$(json .status)"
mine=$(json .id)
myslug=$(json .slug)
myname=$(json .name)
# P-7: on the web, staff get 30 minutes idle and 12 hours in all (12 h - 30 min = 41400 s);
# a customer keeps 12 hours idle and 7 days (7 d - 12 h = 561600 s).
check "web session of an owner: 30 min idle, 12 h in all" 41400 "$(web_window "$EMAIL" "$PW1")"
check "my membership with its business (P-1)" "OWNER true ACTIVE true America/Bogota" "$(status GET /api/v1/me/memberships "" "$T1" >/dev/null; json ".items[] | select(.businessId == \"$mine\") | \"\(.role) \(.business.slug == \"$myslug\") \(.business.status) \(.business.entitled) \(.business.timeZone)\"")"

# --- public search (T4.6, T5.7): listed only once it has something to book ------------------
search_mine() { status GET "/api/v1/businesses?cityId=$cali&q=$(jq -rn --arg v "$myname" '$v|@uri')" >/dev/null; json "[.items[] | select(.id==\"$mine\")] | length"; }
check "new business not listed yet (nothing to book)" 0 "$(search_mine)"
check "public detail by slug" 200 "$(status GET "/api/v1/businesses/$myslug")"
check "unknown slug -> 404" 404 "$(status GET /api/v1/businesses/no-existe-e2e)"
check "search without city -> 400" 400 "$(status GET /api/v1/businesses)"
check "owner views the business" 200 "$(status GET "/api/v1/business/$mine" "" "$T1")"
check "  demo running" "TRIALING true" "$(json '"\(.subscription.status) \(.subscription.entitled)"')"
check "owner edits the business" 200 "$(status PATCH "/api/v1/business/$mine" '{"description":"Cortes y barba","bookingPolicy":{"slotIntervalMinutes":15}}' "$T1")"
check "  changes applied" "Cortes y barba 15" "$(json '"\(.description) \(.bookingPolicy.slotIntervalMinutes)"')"
check "another business -> 404" 404 "$(status GET /api/v1/business/01a20aae-0000-7000-8000-000000000000 "" "$T1")"

# --- members (T4.5): the OWNER (person in charge) adds a barber, changes its role, removes it ---
STAFF="staff-$EMAIL"
check "register staff account" 202 "$(status POST /api/v1/auth/register "{\"email\":\"$STAFF\",\"password\":\"$PW1\",\"fullName\":\"Barbero E2E\",\"phone\":\"3007654321\"}")"
slink=$(mail_link verify-email "$STAFF")
check "  staff verified" 200 "$(status POST /api/v1/auth/verify-email "{\"token\":\"${slink##*token=}\"}")"
check "add barber (PROFESSIONAL)" 201 "$(status POST "/api/v1/business/$mine/members" "{\"email\":\"$STAFF\",\"role\":\"PROFESSIONAL\"}" "$T1")"
staff=$(json .userId)
check "members: owner + barber" "OWNER,PROFESSIONAL" "$(status GET "/api/v1/business/$mine/members" "" "$T1" >/dev/null; json '[.items[].role] | join(",")')"
check "promote barber to OWNER" 204 "$(status PATCH "/api/v1/business/$mine/members/$staff" '{"role":"OWNER"}' "$T1")"
check "back to PROFESSIONAL" 204 "$(status PATCH "/api/v1/business/$mine/members/$staff" '{"role":"PROFESSIONAL"}' "$T1")"
check "MANAGER no longer exists" 400 "$(status PATCH "/api/v1/business/$mine/members/$staff" '{"role":"MANAGER"}' "$T1")"
check "remove member" 204 "$(status DELETE "/api/v1/business/$mine/members/$staff" "" "$T1")"
owner_id=$(status GET /api/v1/me "" "$T1" >/dev/null; json .id)
check "last owner cannot leave" 409 "$(status DELETE "/api/v1/business/$mine/members/$owner_id" "" "$T1")"
check "  code LAST_OWNER" LAST_OWNER "$(json .code)"

# --- professionals (T5.2): the OWNER adds the barber by email and itself (it also cuts hair) ---
check "add barber as professional" 201 "$(status POST "/api/v1/business/$mine/professionals" "{\"email\":\"$STAFF\",\"displayName\":\"Barbero E2E\"}" "$T1")"
check "  bookable" true "$(json .bookable)"
pbarber=$(json .id)
check "owner is also a professional" 201 "$(status POST "/api/v1/business/$mine/professionals" "{\"email\":\"$EMAIL\",\"displayName\":\"Dueño E2E\",\"sortOrder\":1}" "$T1")"
powner=$(json .id)
check "one profile per account" 409 "$(status POST "/api/v1/business/$mine/professionals" "{\"email\":\"$STAFF\",\"displayName\":\"Otra vez\"}" "$T1")"
check "list professionals" 2 "$(status GET "/api/v1/business/$mine/professionals" "" "$T1" >/dev/null; json '.items | length')"
check "barber is a PROFESSIONAL member" PROFESSIONAL "$(status GET "/api/v1/business/$mine/members" "" "$T1" >/dev/null; json "[.items[] | select(.userId==\"$staff\") | .role][0]")"

# --- weekly schedule (T5.3): the OWNER sets it; the barber adjusts his own, not the owner's ---
week='{"days":[{"weekday":"MONDAY","workingHours":[{"start":"09:00","end":"13:00"},{"start":"14:00","end":"19:00"}],"breaks":[{"start":"11:00","end":"11:15"}]},{"weekday":"SATURDAY","workingHours":[{"start":"08:00","end":"14:00"}]}]}'
check "owner sets the barber's week" 200 "$(status PUT "/api/v1/business/$mine/professionals/$pbarber/schedule" "$week" "$T1")"
check "  seven days, Monday first" "7 MONDAY 14:00" "$(json '"\(.days | length) \(.days[0].weekday) \(.days[0].workingHours[1].start)"')"
check "break outside working hours" 400 "$(status PUT "/api/v1/business/$mine/professionals/$pbarber/schedule" '{"days":[{"weekday":"MONDAY","workingHours":[{"start":"09:00","end":"13:00"}],"breaks":[{"start":"12:30","end":"13:30"}]}]}' "$T1")"
check "  code BREAK_OUTSIDE_WORKING_HOURS" BREAK_OUTSIDE_WORKING_HOURS "$(json '.errors[0].message')"
check "barber login" 200 "$(login "$STAFF" "$PW1")"
TS=$(token)
check "barber adjusts his own week" 200 "$(status PUT "/api/v1/business/$mine/professionals/$pbarber/schedule" '{"days":[{"weekday":"TUESDAY","workingHours":[{"start":"10:00","end":"20:00"}],"breaks":[{"start":"13:00","end":"14:00"}]}]}' "$TS")"
check "  monday is now off" "0 1" "$(json '"\(.days[0].workingHours | length) \(.days[1].breaks | length)"')"
check "barber cannot edit the owner's week" 403 "$(status PUT "/api/v1/business/$mine/professionals/$powner/schedule" "$week" "$TS")"
check "barber reads the owner's week" 200 "$(status GET "/api/v1/business/$mine/professionals/$powner/schedule" "" "$TS")"

# --- absences (T5.4): the barber registers his own sick leave; overlaps are rejected ---------
abs="/api/v1/business/$mine/professionals/$pbarber/absences"
check "barber registers sick leave" 201 "$(status POST "$abs" '{"start":"2030-12-01T08:00:00-05:00","end":"2030-12-03T19:00:00-05:00","reason":"Incapacidad E2E"}' "$TS")"
check "  stored in UTC" "2030-12-01T13:00:00Z" "$(json .start)"
absence=$(json .id)
check "overlapping absence" 409 "$(status POST "$abs" '{"start":"2030-12-02T00:00:00Z","end":"2030-12-04T00:00:00Z"}' "$T1")"
check "  code ABSENCE_OVERLAP" ABSENCE_OVERLAP "$(json .code)"
check "barber cannot register the owner's absence" 403 "$(status POST "/api/v1/business/$mine/professionals/$powner/absences" '{"start":"2030-12-05T00:00:00Z","end":"2030-12-06T00:00:00Z"}' "$TS")"
check "owner lists the barber's absences" 1 "$(status GET "$abs?from=2030-01-01T00:00:00Z" "" "$T1" >/dev/null; json '.items | length')"
check "barber changes the reason" 200 "$(status PATCH "$abs/$absence" '{"reason":"Cita médica"}' "$TS")"
check "barber deletes it" 204 "$(status DELETE "$abs/$absence" "" "$TS")"

# --- catalog (T5.5): the OWNER sets categories and services; the barber only reads ----------
check "create category" 201 "$(status POST "/api/v1/business/$mine/service-categories" '{"name":"Barba"}' "$T1")"
cat=$(json .id)
check "category name taken (any case)" 409 "$(status POST "/api/v1/business/$mine/service-categories" '{"name":"BARBA"}' "$T1")"
check "create 'Corte + barba'" 201 "$(status POST "/api/v1/business/$mine/services" "{\"name\":\"Corte + barba\",\"categoryId\":\"$cat\",\"durationMinutes\":45,\"priceMinor\":3500000}" "$T1")"
check "  45 min, 35.000 COP" "45 3500000 COP" "$(json '"\(.durationMinutes) \(.priceMinor) \(.currency)"')"
svc=$(json .id)
check "price with cents rejected" 400 "$(status POST "/api/v1/business/$mine/services" '{"name":"Tinte","durationMinutes":30,"priceMinor":2500050}' "$T1")"
check "barber cannot create services" 403 "$(status POST "/api/v1/business/$mine/services" '{"name":"Tinte","durationMinutes":30,"priceMinor":2500000}' "$TS")"
check "barber lists services" 1 "$(status GET "/api/v1/business/$mine/services" "" "$TS" >/dev/null; json '.items | length')"
check "owner changes the price" 4000000 "$(status PATCH "/api/v1/business/$mine/services/$svc" '{"priceMinor":4000000}' "$T1" >/dev/null; json .priceMinor)"

# --- services per professional (T5.6): the OWNER assigns, the barber reads -------------------
ps="/api/v1/business/$mine/professionals/$pbarber/services"
check "owner assigns 'Corte + barba' to the barber" 1 "$(status PUT "$ps" "{\"serviceIds\":[\"$svc\"]}" "$T1" >/dev/null; json '.items | length')"
check "barber sees his services" "Corte \+ barba" "$(status GET "$ps" "" "$TS" >/dev/null; json '.items[0].name')"
check "barber cannot assign services" 403 "$(status PUT "$ps" '{"serviceIds":[]}' "$TS")"
check "unknown service rejected" 400 "$(status PUT "$ps" '{"serviceIds":["01a20aae-0000-7000-8000-000000000000"]}' "$T1")"

# --- public view (T5.7): now bookable, listed and with its public catalog --------------------
check "public search finds it (no auth)" 1 "$(search_mine)"
check "  no internal fields" 0 "$(json '[.items[0] | keys[] | select(. == "status" or . == "reminders" or . == "createdAt")] | length')"
check "public catalog (no auth)" 200 "$(status GET "/api/v1/businesses/$myslug/catalog")"
check "  service, price and barber" "Corte \\+ barba 4000000 Barbero E2E" "$(json '"\(.services[0].name) \(.services[0].priceMinor) \(.professionals[0].displayName)"')"
check "  no internal fields" 0 "$(json '[.professionals[0] | keys[] | select(. == "userId" or . == "status" or . == "email")] | length')"
check "unknown slug catalog -> 404" 404 "$(status GET /api/v1/businesses/no-existe-e2e/catalog)"

# --- public availability (T6.2): the barber works Tuesdays 10:00-20:00, break 13:00-14:00 -----
# (slot interval 15 min since "owner edits the business"; "Corte + barba" lasts 45 min)
now=$(date +%s)
for i in 2 3 4 5 6 7 8; do
  e=$((now + i * 86400))
  if [[ $(date -u -d "@$e" +%u) == 2 ]]; then break; fi
done
tue=$(date -u -d "@$e" +%F)
wed=$(date -u -d "@$((e + 86400))" +%F)
av="/api/v1/businesses/$myslug/availability?serviceId=$svc&professionalId=$pbarber"
check "availability next Tuesday (no auth)" 200 "$(status GET "$av&date=$tue")"
check "  45 min every 15: 10:00-12:15 and 14:00-19:15" "32 ${tue}T10:00:00-05:00 ${tue}T19:15:00-05:00" "$(json '"\(.slots | length) \(.slots[0].startLocal) \(.slots[-1].startLocal)"')"
slot=$(json '.slots[0].startAt')
check "  no internal fields" 0 "$(json '[keys[] | select(. != "date" and . != "timeZone" and . != "serviceId" and . != "professionalId" and . != "durationMinutes" and . != "slots" and . != "price")] | length')"
check "a day he does not work" 0 "$(status GET "$av&date=$wed" >/dev/null; json '.slots | length')"
check "date in the past" 400 "$(status GET "$av&date=2020-01-01")"
check "  code DATE_OUTSIDE_BOOKING_WINDOW" DATE_OUTSIDE_BOOKING_WINDOW "$(json .code)"
check "owner does not perform the service -> 404" 404 "$(status GET "/api/v1/businesses/$myslug/availability?serviceId=$svc&professionalId=$powner&date=$tue")"
check "invalid date -> 400" 400 "$(status GET "$av&date=manana")"

# --- discounts (ADR-0032): a promotion of every day from today, ended before the bookings -------
dsc="/api/v1/business/$mine/discounts"
d_from=$(date -u -d "@$(($(date +%s) - 5 * 3600))" +%F) # today in Bogotá (alpine has no tzdata)
d_to=$(date -u -d "@$(($(date +%s) - 5 * 3600 + 30 * 86400))" +%F)
promo="{\"name\":\"Promo E2E\",\"percent\":20,\"startsOn\":\"$d_from\",\"endsOn\":\"$d_to\",\"serviceIds\":[\"$svc\"]}"
check "barber cannot create discounts" 403 "$(status POST "$dsc" "$promo" "$TS")"
check "every invalid field at once (P-23)" "400 INVALID_NAME INVALID_PERCENT" "$(status POST "$dsc" "{\"name\":\"P\",\"percent\":95,\"startsOn\":\"$d_from\",\"endsOn\":\"$d_to\",\"serviceIds\":[\"$svc\"]}" "$T1") $(json '[.errors[] | select(.field == "name" or .field == "percent") | .message] | sort | join(" ")')"
check "owner creates a 20% discount" "201 ACTIVE" "$(status POST "$dsc" "$promo" "$T1") $(json .state)"
d_id=$(json .id)
check "  the same service and dates -> 409 DISCOUNT_OVERLAP" "409 DISCOUNT_OVERLAP" "$(status POST "$dsc" "$promo" "$T1") $(json .code)"
check "  public catalog: 40.000 -> 32.000 today" "4000000 20 3200000" "$(status GET "/api/v1/businesses/$myslug/catalog" >/dev/null; json '.services[0] | "\(.priceMinor) \(.discount.percent) \(.discount.discountedPriceMinor)"')"
check "  the business card says it" true "$(status GET "/api/v1/businesses/$myslug" >/dev/null; json .hasDiscount)"
check "  Tuesday's availability has the price" "4000000 20 3200000" "$(status GET "$av&date=$tue" >/dev/null; json '.price | "\(.listPriceMinor) \(.discountPercent) \(.priceMinor)"')"
check "  ended (bookings below pay the list price)" "200 ENDED" "$(status POST "$dsc/$d_id/end" "" "$T1") $(json .state)"
check "  no discount any more" "null false" "$(status GET "/api/v1/businesses/$myslug/catalog" >/dev/null; json '.services[0].discount') $(status GET "/api/v1/businesses/$myslug" >/dev/null; json .hasDiscount)"

# --- booking (T6.3): the owner books the barber's first Tuesday slot as a customer ------------
book() { # start idempotency-key token
  status POST /api/v1/appointments "{\"businessId\":\"$mine\",\"serviceId\":\"$svc\",\"professionalId\":\"$pbarber\",\"startAt\":\"$1\"}" "$3" "Idempotency-Key: $2"
}
k1="e2e-$(date +%s)-a"
check "phone from the registration (E.164)" "\+573001234567" "$(status GET /api/v1/me "" "$T1" >/dev/null; json .phone)"
check "invalid phone -> 400" 400 "$(status PUT /api/v1/me/phone '{"phone":"12345"}' "$T1")"
check "change phone" "\+573001112233" "$(status PUT /api/v1/me/phone '{"phone":"300 111 2233"}' "$T1" >/dev/null; json .phone)"
check "book without Idempotency-Key -> 400" 400 "$(status POST /api/v1/appointments "{\"businessId\":\"$mine\",\"serviceId\":\"$svc\",\"professionalId\":\"$pbarber\",\"startAt\":\"$slot\"}" "$T1")"
check "book Tuesday 10:00" 201 "$(book "$slot" "$k1" "$T1")"
appt=$(json .id)
check "  pending, snapshot of the service" "PENDING_CONFIRMATION Corte \+ barba 4000000 COP 45" "$(json '"\(.status) \(.serviceName) \(.priceMinor) \(.currency) \(.durationMinutes)"')"
check "same Idempotency-Key -> same appointment" "201 $appt" "$(book "$slot" "$k1" "$T1") $(json .id)"
check "same key, other slot -> 422" 422 "$(book "${tue}T20:00:00Z" "$k1" "$T1")"
check "  code IDEMPOTENCY_KEY_REUSED" IDEMPOTENCY_KEY_REUSED "$(json .code)"
check "slot taken (new key) -> 409" 409 "$(book "$slot" "e2e-$(date +%s)-b" "$T1")"
check "  code SLOT_UNAVAILABLE" SLOT_UNAVAILABLE "$(json .code)"
check "booking needs a session" 401 "$(book "$slot" "e2e-$(date +%s)-c" "")"
check "availability without 10:00-10:45" "29 ${tue}T10:45:00-05:00" "$(status GET "$av&date=$tue" >/dev/null; json '"\(.slots | length) \(.slots[0].startLocal)"')"
slot2=$(json '.slots[0].startAt')
slot3=$(json '.slots[3].startAt')

# --- manual appointments (T6.4): the barber types the customer in the booking ---------------
cust="/api/v1/business/$mine/customers"
manual() { # token professional start key customer-json [extra json]
  status POST "/api/v1/business/$mine/appointments" "{\"professionalId\":\"$2\",\"serviceId\":\"$svc\",\"startAt\":\"$3\",$5${6:-}}" "$1" "Idempotency-Key: $4"
}
walkin_json='"customer":{"fullName":"Cliente Mostrador","phone":"301 555 0101","email":"mostrador@example.test"}'
check "barber books a new customer (name, mobile, email)" 201 "$(manual "$TS" "$pbarber" "$slot2" "e2e-$(date +%s)-m1" "$walkin_json" ',"confirmed":false')"
check "  pending, for that customer" "PENDING_CONFIRMATION Cliente Mostrador" "$(json '"\(.status) \(.customerName)"')"
check "the customer was created" "\+573015550101 mostrador@example.test false" "$(status GET "$cust?q=3015550101" "" "$T1" >/dev/null; json '.items[0] | "\(.phone) \(.email) \(.hasAccount)"')"
walkin=$(json '.items[0].id')
check "same mobile again -> 409" 409 "$(status POST "$cust" '{"fullName":"Otro","phone":"+573015550101"}' "$T1")"
check "  code CUSTOMER_PHONE_TAKEN" CUSTOMER_PHONE_TAKEN "$(json .code)"
check "the app customer is on the list" true "$(status GET "$cust?q=3001112233" "" "$T1" >/dev/null; json '.items[0].hasAccount')"
check "barber cannot book the owner's agenda" 403 "$(manual "$TS" "$powner" "$slot2" "e2e-$(date +%s)-m2" "$walkin_json")"
check "owner on the same slot -> 409" 409 "$(manual "$T1" "$pbarber" "$slot2" "e2e-$(date +%s)-m3" "\"customerId\":\"$walkin\"")"
check "owner books the same customer (confirmed by default)" "201 CONFIRMED" "$(manual "$T1" "$pbarber" "$slot3" "e2e-$(date +%s)-m4" "\"customerId\":\"$walkin\"") $(json .status)"

# --- agenda and my appointments (T6.5) --------------------------------------------------------
ag="/api/v1/business/$mine/agenda?date=$tue"
check "owner: barber's Tuesday (3 appointments)" 3 "$(status GET "$ag&professionalId=$pbarber" "" "$T1" >/dev/null; json '.items | length')"
check "  in order, with names" "${tue}T10:00:00-05:00 Barbero E2E" "$(json '"\(.items[0].startLocal) \(.items[0].professionalName)"')"
check "barber: his own week" 3 "$(status GET "$ag&view=week" "" "$TS" >/dev/null; json '.items | length')"
check "barber cannot see the owner's agenda" 403 "$(status GET "$ag&professionalId=$powner" "" "$TS")"
check "agenda paginated" true "$(status GET "$ag&limit=1" "" "$T1" >/dev/null; json '.nextCursor != null')"
check "my appointments (customer, every business)" "1 $myname" "$(status GET /api/v1/me/appointments "" "$T1" >/dev/null; json '"\(.items | length) \(.items[0].business.name)"')"
check "my appointment detail" 200 "$(status GET "/api/v1/me/appointments/$appt" "" "$T1")"
check "someone else's appointment -> 404" 404 "$(status GET "/api/v1/me/appointments/$appt" "" "$TS")"
check "  with the service booked (P-8)" "$svc" "$(status GET "/api/v1/me/appointments/$appt" "" "$T1" >/dev/null; json .serviceId)"
# P-4: the staff opens one appointment or one customer from a link.
check "owner opens the appointment (P-4)" "200 $svc true" "$(status GET "/api/v1/business/$mine/appointments/$appt" "" "$T1") $(json .serviceId) $(json '.version >= 1')"
check "  the barber too (his agenda)" "200 Barbero E2E" "$(status GET "/api/v1/business/$mine/appointments/$appt" "" "$TS") $(json .professionalName)"
check "  unknown appointment -> 404" 404 "$(status GET "/api/v1/business/$mine/appointments/01a20aae-0000-7000-8000-000000000000" "" "$T1")"
check "the barber opens a customer (P-4)" "200 Cliente Mostrador" "$(status GET "$cust/$walkin" "" "$TS") $(json .fullName)"
check "  unknown customer -> 404" 404 "$(status GET "$cust/01a20aae-0000-7000-8000-000000000000" "" "$T1")"

# --- addresses and the search near one of them (ADR-0030) -------------------------------------
adr=/api/v1/me/addresses
check "my addresses (none yet)" "200 0" "$(status GET "$adr" "" "$T1") $(json '.items | length')"
check "add HOME (the first is the default)" "201 true" "$(status POST "$adr" '{"kind":"HOME","addressLine":"Calle 5 # 38-25, Cali","details":"Apto 301","latitude":3.4516,"longitude":-76.532,"placeId":"ChIJ-e2e"}' "$T1") $(json .isDefault)"
a_home=$(json .id)
check "  a second HOME -> 409 ADDRESS_KIND_TAKEN" "409 ADDRESS_KIND_TAKEN" "$(status POST "$adr" '{"kind":"HOME","addressLine":"Otra","latitude":3.45,"longitude":-76.53}' "$T1") $(json .code)"
check "  OTHER without a label -> 400 INVALID_LABEL" "400 INVALID_LABEL" "$(status POST "$adr" '{"kind":"OTHER","addressLine":"x","latitude":3.45,"longitude":-76.53}' "$T1") $(json '.errors[0].message')"
check "add OTHER" "201 false" "$(status POST "$adr" '{"kind":"OTHER","label":"Casa de mi mamá","addressLine":"Carrera 100","latitude":3.40,"longitude":-76.54}' "$T1") $(json .isDefault)"
a_other=$(json .id)
check "  make it the default" "200 true" "$(status POST "$adr/$a_other/default" "" "$T1") $(json .isDefault)"
check "  another account cannot touch it -> 404" 404 "$(status PATCH "$adr/$a_other" '{"details":"x"}' "$TS")"
check "  deleted, the HOME is the default again" "204 true" "$(status DELETE "$adr/$a_other" "" "$T1") $(status GET "$adr" "" "$T1" >/dev/null; json "[.items[] | select(.isDefault) | .id] == [\"$a_home\"]")"
# The business gets a location (a random point near Cali, so runs do not crowd each other).
nlat=$(awk -v r="$RANDOM" 'BEGIN { printf "%.6f", 3.30 + r / 32767 * 0.2 }')
check "the business gets its location" 200 "$(status PATCH "/api/v1/business/$mine" "{\"coordinates\":{\"latitude\":$nlat,\"longitude\":-76.6}}" "$T1")"
check "near search finds it at 0 m" 0 "$(status GET "/api/v1/businesses?lat=$nlat&lng=-76.6&radiusKm=1&limit=50" >/dev/null; json ".items[] | select(.id == \"$mine\") | .distanceMeters")"
check "  by city, no distance" null "$(status GET "/api/v1/businesses?cityId=$cali&q=$(jq -rn --arg v "$myname" '$v|@uri')" >/dev/null; json ".items[] | select(.id == \"$mine\") | .distanceMeters")"
check "  radius 51 -> 400 INVALID_RADIUS" "400 INVALID_RADIUS" "$(status GET "/api/v1/businesses?lat=$nlat&lng=-76.6&radiusKm=51") $(json '.errors[0].message')"
check "  delete the HOME" 204 "$(status DELETE "$adr/$a_home" "" "$T1")"

# --- favorite businesses (ADR-0031): the barber, as a customer, marks the business ----------------
fav=/api/v1/me/favorites
check "mark the business as a favorite (twice)" "204 204" "$(status PUT "$fav/$mine" "" "$TS") $(status PUT "$fav/$mine" "" "$TS")"
check "  in my favorites, available" "200 1 true" "$(status GET "$fav" "" "$TS") $(json "[.items[] | select(.business.id == \"$mine\")] | length") $(json ".items[] | select(.business.id == \"$mine\") | .available")"
check "  the owner sees how many, the barber does not" "1 null" "$(status GET "/api/v1/business/$mine" "" "$T1" >/dev/null; json .favoritesCount) $(status GET "/api/v1/business/$mine" "" "$TS" >/dev/null; json .favoritesCount)"
check "  unknown business -> 404" 404 "$(status PUT "$fav/01a20aae-0000-7000-8000-000000000000" "" "$TS")"
check "  unmarked" "204 0" "$(status DELETE "$fav/$mine" "" "$TS") $(status GET "$fav" "" "$TS" >/dev/null; json "[.items[] | select(.business.id == \"$mine\")] | length")"

# --- staff views (P-9, P-10): free times for the staff and a customer's appointments ----------
sav="/api/v1/business/$mine/availability?serviceId=$svc&professionalId=$pbarber&date=$tue"
check "staff availability (P-9)" 200 "$(status GET "$sav" "" "$T1")"
staff_n=$(json '.slots | length')
check "  same Tuesday times as the public list" "$staff_n" "$(status GET "$av&date=$tue" >/dev/null; json '.slots | length')"
check "  moving the 10:00 frees its time" "${tue}T10:00:00-05:00" "$(status GET "$sav&excludeAppointmentId=$appt" "" "$TS" >/dev/null; json '.slots[0].startLocal')"
check "barber asks for the owner's times -> 403" 403 "$(status GET "/api/v1/business/$mine/availability?serviceId=$svc&professionalId=$powner&date=$tue" "" "$TS")"
check "staff availability without session -> 401" 401 "$(status GET "$sav")"
check "customer's appointments (P-10), upcoming first" "2 PENDING_CONFIRMATION" "$(status GET "$cust/$walkin/appointments" "" "$T1" >/dev/null; json '"\(.items | length) \(.items[0].status)"')"
check "  the barber sees them (his agenda)" 2 "$(status GET "$cust/$walkin/appointments" "" "$TS" >/dev/null; json '.items | length')"
check "  none in the past" 0 "$(status GET "$cust/$walkin/appointments?scope=past" "" "$T1" >/dev/null; json '.items | length')"
check "  unknown customer -> 404" 404 "$(status GET "$cust/01a20aae-0000-7000-8000-000000000000/appointments" "" "$T1")"

# --- statistics (P-12) ----------------------------------------------------------------------------
st_from=$(date -u -d '-1 day' +%F)
stats="/api/v1/business/$mine/stats?from=$st_from&to=$tue"
check "owner's statistics" "200 COP true true" "$(status GET "$stats" "" "$T1") $(json '"\(.currency) \(.totals.appointments >= 2) \(.totals.availableMinutes > 0)"')"
check "  every day of the range in the series" true "$(json "(.series | length) == $(( ( $(date -u -d "$tue" +%s) - $(date -u -d "$st_from" +%s) ) / 86400 + 1 ))")"
check "  by professional adds up to the total" true "$(json '([.byProfessional[].figures.appointments] | add) == .totals.appointments')"
check "barber's statistics: only his, no byProfessional" "200 false" "$(status GET "$stats&groupBy=month" "" "$TS") $(json 'has("byProfessional")')"
check "  the owner's own figures -> 403" 403 "$(status GET "$stats&professionalId=$powner" "" "$TS")"
check "reversed range -> 400 INVALID_RANGE" "400 INVALID_RANGE" "$(status GET "/api/v1/business/$mine/stats?from=$tue&to=$st_from" "" "$T1") $(json .code)"
check "my businesses' statistics include it" true "$(status GET "/api/v1/me/stats?from=$st_from&to=$tue&groupBy=year" "" "$T1" >/dev/null; json "any(.byBusiness[]; .businessId == \"$mine\")")"

# --- images (2026-11-27): logo of the business and portfolio of the barber ------------------------
upload() { # METHOD PATH TOKEN FILE [CAPTION] -> status (body in $tmp/b)
  local args=(-s "${X[@]}" -X "$1" "$B$2" -H "Authorization: Bearer $3" -F "image=@$4" -D "$tmp/h" -o "$tmp/b" -w '%{http_code}')
  [[ -n ${5:-} ]] && args+=(-F "caption=$5")
  curl "${args[@]}"
}
# A 4x4 opaque PNG (the server returns it as JPEG).
base64 -d >"$tmp/pic.png" <<<'iVBORw0KGgoAAAANSUhEUgAAAAQAAAAECAIAAAAmkwkpAAAAEElEQVR4nGM4UaEBRwzEcQBTUhaBGaoOzwAAAABJRU5ErkJggg=='
printf '%%PDF-1.7 not an image' >"$tmp/fake.png"
check "owner uploads the logo" "200 true" "$(upload PUT "/api/v1/business/$mine/logo" "$T1" "$tmp/pic.png") $(json '.logoUrl != null')"
logo_url=$(json .logoUrl)
check "  it is served, cross-origin" "200 cross-origin" "$(curl -s "${X[@]}" -o /dev/null -D "$tmp/h" -w '%{http_code}' "$logo_url") $(tr -d '\r' <"$tmp/h" | sed -n 's/^[Cc]ross-[Oo]rigin-[Rr]esource-[Pp]olicy: *//p')"
check "  the barber cannot change it" 403 "$(upload PUT "/api/v1/business/$mine/logo" "$TS" "$tmp/pic.png")"
check "  a PDF named .png -> 400 UNSUPPORTED_IMAGE" "400 UNSUPPORTED_IMAGE" "$(upload PUT "/api/v1/business/$mine/cover" "$T1" "$tmp/fake.png") $(json '.errors[0].message')"
port="/api/v1/business/$mine/professionals/$pbarber/portfolio"
head -c 3000000 /dev/zero >"$tmp/big.png"
check "  3 MB reach the API (the proxy takes up to 6 MiB)" "400 UNSUPPORTED_IMAGE" "$(upload PUT "/api/v1/business/$mine/cover" "$T1" "$tmp/big.png") $(json '.errors[0].message')"
check "barber adds to his portfolio" 201 "$(upload POST "$port" "$TS" "$tmp/pic.png" "Degradado")"
pimg=$(json .id)
check "  ... but not to the owner's" 403 "$(upload POST "/api/v1/business/$mine/professionals/$powner/portfolio" "$TS" "$tmp/pic.png")"
check "  customers see it in the catalog" "Degradado" "$(status GET "/api/v1/businesses/$myslug/catalog" >/dev/null; json ".professionals[] | select(.id == \"$pbarber\") | .portfolio[0].caption")"
check "  barber deletes it" 204 "$(status DELETE "$port/$pimg" "" "$TS")"
photo="/api/v1/business/$mine/professionals/$pbarber/photo"
check "barber sets his profile photo" "200 true" "$(upload PUT "$photo" "$TS" "$tmp/pic.png") $(json '.photoUrl | startswith("http")')"
check "  ... but not the owner's" 403 "$(upload PUT "/api/v1/business/$mine/professionals/$powner/photo" "$TS" "$tmp/pic.png")"
check "  customers see it in the catalog" true "$(status GET "/api/v1/businesses/$myslug/catalog" >/dev/null; json ".professionals[] | select(.id == \"$pbarber\") | .photoUrl != null")"
# P-17: the appointments with the barber carry the catalog's photo URL.
cat_photo=$(json ".professionals[] | select(.id == \"$pbarber\") | .photoUrl")
check "  in my appointment (P-17)" "$cat_photo" "$(status GET "/api/v1/me/appointments/$appt" "" "$T1" >/dev/null; json .professional.photoUrl)"
check "  in the agenda (P-17)" "$cat_photo" "$(status GET "$ag&professionalId=$pbarber" "" "$T1" >/dev/null; json .items[0].professionalPhotoUrl)"
check "  owner removes it" "200 null" "$(status DELETE "$photo" "" "$T1") $(json .photoUrl)"
check "  my appointment without it (P-17)" null "$(status GET "/api/v1/me/appointments/$appt" "" "$T1" >/dev/null; json .professional.photoUrl)"
check "  the agenda without it (P-17)" null "$(status GET "$ag&professionalId=$pbarber" "" "$T1" >/dev/null; json .items[0].professionalPhotoUrl)"
check "owner removes the logo" 204 "$(status DELETE "/api/v1/business/$mine/logo" "" "$T1")"

# --- reviews (2026-11-28): a pending appointment cannot be reviewed; ratings in the public views --
# (The whole flow needs a completed appointment: covered by the contract and integration tests.)
rv="/api/v1/me/appointments/$appt/review"
check "review a pending appointment -> 409 NOT_REVIEWABLE" "409 NOT_REVIEWABLE" "$(status PUT "$rv" '{"businessRating":5,"professionalRating":5}' "$T1") $(json .code)"
check "  someone else's appointment -> 404" 404 "$(status PUT "$rv" '{"businessRating":5,"professionalRating":5}' "$TS")"
check "  not reviewable yet in my appointments" "null null" "$(status GET "/api/v1/me/appointments/$appt" "" "$T1" >/dev/null; json '"\(.review) \(.reviewableUntil)"')"
check "public reviews: none yet" "200 0 null" "$(status GET "/api/v1/businesses/$myslug/reviews") $(json '"\(.rating.count) \(.rating.average)"')"
check "  rating in the public business" 0 "$(status GET "/api/v1/businesses/$myslug" >/dev/null; json .rating.count)"
check "  rating of each professional in the catalog" true "$(status GET "/api/v1/businesses/$myslug/catalog" >/dev/null; json 'all(.professionals[]; .rating.count == 0)')"
check "staff reviews: owner and barber" "200 200" "$(status GET "/api/v1/business/$mine/reviews" "" "$T1") $(status GET "/api/v1/business/$mine/reviews" "" "$TS")"
check "  the barber cannot read the owner's" 403 "$(status GET "/api/v1/business/$mine/reviews?professionalId=$powner" "" "$TS")"
check "only an administrator hides a review" 403 "$(status POST /api/v1/admin/reviews/01a20aae-0000-7000-8000-000000000000/hide '{"reason":"x"}' "$T1")"
check "  or lists them (P-16)" 403 "$(status GET "/api/v1/admin/businesses/$mine/reviews" "" "$T1")"

# --- business types (2026-11-28): the list, the business's types and the search filter ----------
check "types of business (public list)" "200 true" "$(status GET /api/v1/business-types) $(json '(.items | length) >= 10 and any(.items[]; .key == "barberia")')"
check "  the business has its types, the main one first" "barberia,unas" "$(status GET "/api/v1/businesses/$myslug" >/dev/null; json '[.types[].key] | join(",")')"
check "  a business cannot be left without a type" "400 REQUIRED" "$(status PATCH "/api/v1/business/$mine" '{"types":[]}' "$T1") $(json '.errors[] | select(.field == "types") | .message')"
check "  the owner changes them" "200 unas,spa" "$(status PATCH "/api/v1/business/$mine" '{"types":["unas","spa"]}' "$T1") $(json '[.types[].key] | join(",")')"
check "  the barber cannot" 403 "$(status PATCH "/api/v1/business/$mine" '{"types":["spa"]}' "$TS")"
search_type() { status GET "/api/v1/businesses?cityId=$cali&type=$1&q=$(jq -rn --arg v "$myname" '$v|@uri')" >/dev/null; json "[.items[] | select(.id==\"$mine\")] | length"; }
check "search by type: listed under spa" 1 "$(search_type spa)"
check "  not under barbería any more" 0 "$(search_type barberia)"
check "  malformed type -> 400 INVALID_TYPE" "400 INVALID_TYPE" "$(status GET "/api/v1/businesses?cityId=$cali&type=No%20Valido") $(json '.errors[0].message')"
check "only an administrator manages the types" 403 "$(status POST /api/v1/admin/business-types '{"key":"qa-tipo","name":"QA tipo"}' "$T1")"

# --- plans (phase 11B, ADR-0023): the public list, the demo's limit ------------------------------
check "plans (public list)" "200 solo:2990000:28704000:1,pro:5990000:57504000:5,premium:8990000:86208000:null" \
  "$(status GET /api/v1/plans) $(json '[.items[] | "\(.key):\(.monthlyPrice):\(.annualPrice):\(.maxProfessionals)"] | join(",")')"
check "  the demo has no plan and allows 5 professionals" "TRIALING null 5" \
  "$(status GET "/api/v1/business/$mine" "" "$T1" >/dev/null; json '"\(.subscription.status) \(.subscription.plan) \(.subscription.maxProfessionals)"')"
check "only an administrator sets a plan" 403 "$(status PUT "/api/v1/admin/businesses/$mine/subscription/plan" '{"plan":"pro"}' "$T1")"
check "only an administrator edits the plans" 403 "$(status PATCH /api/v1/admin/plans/pro '{"active":false}' "$T1")"
check "only an administrator reads the metrics" "403 403" "$(status GET /api/v1/admin/metrics/subscriptions "" "$T1") $(status GET "/api/v1/admin/metrics/revenue?from=2026-11-01&to=2026-11-30" "" "$T1")"
check "  and the setup, the CAC and the spend (M3)" "403 403 403" "$(status GET "/api/v1/admin/metrics/setup?from=2026-11-01&to=2026-11-30" "" "$T1") $(status GET "/api/v1/admin/metrics/acquisition?from=2026-11-01&to=2026-11-30&groupBy=month" "" "$T1") $(status PUT /api/v1/admin/acquisition-spend '{"month":"2026-11","channel":"OTHER","currency":"COP","amountMinor":1}' "$T1")"

# --- payments (11B.2, ADR-0024): the simulated gateway (development and QA only) ---------------
check "pay Booka Pro monthly" "201 PENDING 5990000 SUBSCRIBE"   "$(status POST "/api/v1/business/$mine/subscription/checkout" '{"plan":"pro","period":"MONTHLY"}' "$T1") $(json '"\(.payment.status) \(.payment.amount) \(.payment.kind)"')"
payref=$(json '.checkoutUrl | split("/") | last')
payid=$(json .payment.id)
check "  the barber cannot pay" 403 "$(status POST "/api/v1/business/$mine/subscription/checkout" '{"plan":"pro","period":"MONTHLY"}' "$TS")"
check "  the simulator's page" 200 "$(status GET "/api/v1/payments/fake-checkout/$payref")"
check "  a forged event -> 401" 401 "$(status POST /api/v1/payments/webhooks/fake "{\"id\":\"evt-e2e\",\"reference\":\"$payref\",\"status\":\"APPROVED\",\"amount\":5990000,\"currency\":\"COP\"}")"
check "  the payer approves" "200 APPROVED" "$(status POST "/api/v1/payments/fake-checkout/$payref" '{"outcome":"APPROVED"}') $(json .status)"
check "  the payment cannot be decided again" "409 PAYMENT_NOT_PENDING" "$(status POST "/api/v1/payments/fake-checkout/$payref" '{"outcome":"DECLINED"}') $(json .code)"
check "  the plan is active and the card kept" "ACTIVE pro MONTHLY VISA •••• 4242"   "$(status GET "/api/v1/business/$mine" "" "$T1" >/dev/null; json '"\(.subscription.status) \(.subscription.plan.key) \(.subscription.billingPeriod) \(.subscription.paymentMethod)"')"
check "  the owner reads the payment" "200 APPROVED" "$(status GET "/api/v1/business/$mine/payments/$payid" "" "$T1") $(json .status)"
check "  the same plan again -> 409 ALREADY_SUBSCRIBED" "409 ALREADY_SUBSCRIBED"   "$(status POST "/api/v1/business/$mine/subscription/checkout" '{"plan":"pro","period":"MONTHLY"}' "$T1") $(json .code)"
# Cancel the automatic renewal (P-15, ADR-0026): the plan stays until the end of the period.
sub_state() { status GET "/api/v1/business/$mine" "" "$T1" >/dev/null; json '"\(.subscription.status) \(.subscription.cancelAtPeriodEnd) \(.subscription.paymentMethod)"'; }
check "  the barber cannot cancel the renewal" 403 "$(status POST "/api/v1/business/$mine/subscription/cancel" "" "$TS")"
check "  the owner cancels the renewal" 204 "$(status POST "/api/v1/business/$mine/subscription/cancel" "" "$T1")"
check "  still active, it will not renew" "ACTIVE true VISA •••• 4242" "$(sub_state)"
check "  the owner resumes it" 204 "$(status POST "/api/v1/business/$mine/subscription/resume" "" "$T1")"
check "  it renews again" "ACTIVE false VISA •••• 4242" "$(sub_state)"
check "  the owner removes the card" 204 "$(status DELETE "/api/v1/business/$mine/subscription/payment-method" "" "$T1")"
check "  no card, the renewal canceled" "ACTIVE true null" "$(sub_state)"
check "  resuming needs a card -> 409" "409 PAYMENT_METHOD_REQUIRED" "$(status POST "/api/v1/business/$mine/subscription/resume" "" "$T1") $(json .code)"

# --- changes of an appointment (T6.6) ------------------------------------------------------------
me_appt="/api/v1/me/appointments/$appt"
st_appt="/api/v1/business/$mine/appointments/$appt"
check "customer confirms" "CONFIRMED 2" "$(status POST "$me_appt/confirm" "" "$T1" >/dev/null; json '"\(.status) \(.version)"')"
check "confirm again (no change)" "CONFIRMED 2" "$(status POST "$me_appt/confirm" "" "$T1" >/dev/null; json '"\(.status) \(.version)"')"
free1=$(status GET "$av&date=$tue" >/dev/null; json '.slots[0].startAt')
free2=$(json '.slots[1].startAt')
check "customer reschedules (stays confirmed)" "200 CONFIRMED" "$(status POST "$me_appt/reschedule" "{\"startAt\":\"$free1\"}" "$T1") $(json .status)"
check "barber reschedules (customer must confirm again)" "200 PENDING_CONFIRMATION" "$(status POST "$st_appt/reschedule" "{\"startAt\":\"$free2\"}" "$TS") $(json .status)"
# T7.8: the business limits the customer's moves (default 2); the barber's move does not count.
check "  only the customer's move counts" 1 "$(status GET "$me_appt" "" "$T1" >/dev/null; json .customerReschedules)"
check "owner allows 1 move per appointment" "200 1" "$(status PATCH "/api/v1/business/$mine" '{"bookingPolicy":{"maxCustomerReschedules":1}}' "$T1") $(json .bookingPolicy.maxCustomerReschedules)"
free3=$(status GET "$av&date=$tue" >/dev/null; json '.slots[-1].startAt')
check "customer's 2nd move -> 409" "409 RESCHEDULE_LIMIT_REACHED" "$(status POST "$me_appt/reschedule" "{\"startAt\":\"$free3\"}" "$T1") $(json .code)"
check "owner restores the default (2)" "200 2" "$(status PATCH "/api/v1/business/$mine" '{"bookingPolicy":{"maxCustomerReschedules":2}}' "$T1") $(json .bookingPolicy.maxCustomerReschedules)"
check "history: created, confirmed, moved twice" "CREATED,CONFIRMED,RESCHEDULED,RESCHEDULED" "$(status GET "$st_appt/history" "" "$T1" >/dev/null; json '[.items[].type] | join(",")')"
check "staff cancel needs a reason" 400 "$(status POST "$st_appt/cancel" '{"reason":""}' "$TS")"
check "start days before -> 409" 409 "$(status POST "$st_appt/start" "" "$TS")"
check "  code TOO_EARLY" TOO_EARLY "$(json .code)"
check "customer cancels with a reason" "CANCELLED CUSTOMER" "$(status POST "$me_appt/cancel" '{"reason":"Viaje"}' "$T1" >/dev/null; json '"\(.status) \(.cancelledBy)"')"
check "cancel again (no change)" 200 "$(status POST "$me_appt/cancel" "" "$T1")"

# --- notifications (T7.1): every change that notifies queued one WhatsApp message --------------
notif="$st_appt/notifications"
wa='.items[] | select(.channel == "WHATSAPP")'
check "messages: created and both moves (customer cancel sends none)"   "APPOINTMENT_CREATED,APPOINTMENT_RESCHEDULED,APPOINTMENT_RESCHEDULED"   "$(status GET "$notif" "" "$TS" >/dev/null; json "[$wa | select(.kind != \"APPOINTMENT_REMINDER\") | .kind] | join(\",\")")"
# T7.4: a reminder each time it was left pending (booked; moved by the barber), none while
# confirmed (the customer's own move). Due 24 h before the start, or at once inside that window.
check "reminders: when booked and when the barber moved it" 2 "$(json "[$wa | select(.kind == \"APPOINTMENT_REMINDER\")] | length")"
check "  the last one due 24 h before (or at once)" true "$(jq -r --arg s "$free2" '[.items[] | select(.channel == "WHATSAPP" and .kind == "APPOINTMENT_REMINDER")][-1]
  | ((.sendAt[0:19] + "Z") | fromdateiso8601) == ([($s | fromdateiso8601) - 86400, ((.createdAt[0:19] + "Z") | fromdateiso8601)] | max)' "$tmp/b")"
check "  WhatsApp to the customer, number masked" "WHATSAPP CUSTOMER \+57.*2233" "$(json '.items[0] | "\(.channel) \(.recipientRole) \(.to)"')"
for _ in $(seq 1 30); do # the worker delivers the notices within seconds; reminders wait their time
  [[ $(status GET "$notif" "" "$TS" >/dev/null; json '[.items[] | select(.status == "PENDING" and .kind != "APPOINTMENT_REMINDER")] | length') == 0 ]] && break
  sleep 1
done
# QA writes only to WHATSAPP_ALLOWLIST: a synthetic number is skipped (simulated sender: sent).
check "the worker processed the notices (sent, or skipped: not allowlisted)" "0 (SENT|SKIPPED NOT_ALLOWLISTED)"   "$(json '[.items[] | select(.channel == "WHATSAPP" and .kind != "APPOINTMENT_REMINDER")] | "\([.[] | select(.status == "PENDING")] | length) \(.[-1].status)\(if .[-1].skipReason then " " + .[-1].skipReason else "" end)"')"

# Appointment emails (T7.6): to the customer for every change, its own cancellation included; to
# the barber only what the customer did. Mailpit receives them.
em='.items[] | select(.channel == "EMAIL" and .kind != "APPOINTMENT_REMINDER")'
check "emails to the customer: created, both moves, its cancellation" "APPOINTMENT_CREATED,APPOINTMENT_RESCHEDULED,APPOINTMENT_RESCHEDULED,APPOINTMENT_CANCELLED_BY_CUSTOMER" "$(json "[$em | select(.recipientRole == \"CUSTOMER\") | .kind] | join(\",\")")"
check "emails to the barber: what the customer did" "APPOINTMENT_CREATED,APPOINTMENT_RESCHEDULED,APPOINTMENT_CANCELLED_BY_CUSTOMER" "$(json "[$em | select(.recipientRole == \"PROFESSIONAL\") | .kind] | join(\",\")")"
check "  the cancellation emails sent, addresses masked" "SENT q•••@example.test SENT" "$(json "[$em | select(.kind == \"APPOINTMENT_CANCELLED_BY_CUSTOMER\")] | \"\(.[0].status) \(.[0].to) \(.[1].status)\"")"
check "  an email reminder too" 2 "$(json '[.items[] | select(.channel == "EMAIL" and .kind == "APPOINTMENT_REMINDER")] | length')"
mail_subjects() { curl -s "$M/api/v1/search?query=to:$1" | jq -r '[.messages[].Subject] | join(" | ")'; }
check "Mailpit: the customer's receipt" ".*fue cancelada.*" "$(mail_subjects "$EMAIL")"
check "Mailpit: the barber's notice" ".*Cita cancelada: .*" "$(mail_subjects "$STAFF")"

check "app download page (button of the manual booking message)" 200 "$(status GET /app)"
# WhatsApp webhook (T7.5): only Meta (verify token, signed bodies).
check "webhook verification with a wrong token -> 403" 403 "$(status GET "/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=wrong&hub.challenge=1")"
check "unsigned webhook -> 401" 401 "$(status POST /webhooks/whatsapp '{"object":"whatsapp_business_account","entry":[]}')"
check "  code INVALID_SIGNATURE" INVALID_SIGNATURE "$(json .code)"

# --- real WhatsApp through Meta (T7.2, optional) ------------------------------------------------
# WHATSAPP_TEST_PHONE: a number registered as a test recipient in Meta and in WHATSAPP_ALLOWLIST.
# It receives exactly one message; the number is never printed.
if [[ -n ${WHATSAPP_TEST_PHONE:-} ]]; then
  check "customer uses the test phone" 200 "$(status PUT /api/v1/me/phone "{\"phone\":\"$WHATSAPP_TEST_PHONE\"}" "$T1")"
  wa_start=$(status GET "$av&date=$tue" >/dev/null; json '.slots[0].startAt')
  check "books with it" 201 "$(book "$wa_start" "e2e-$(date +%s)-wa" "$T1")"
  wa_appt=$(json .id)
  for _ in $(seq 1 45); do
    [[ $(status GET "/api/v1/business/$mine/appointments/$wa_appt/notifications" "" "$TS" >/dev/null; json '.items[0].status') != PENDING ]] && break
    sleep 1
  done
  check "Meta accepted the WhatsApp" "SENT null 1" "$(json '.items[0] | "\(.status) \(.errorCode) \(.attempts)"')"
  check "customer cancels it (no second message)" 200 "$(status POST "/api/v1/me/appointments/$wa_appt/cancel" "" "$T1")"
  check "  still one notice" 1 "$(status GET "/api/v1/business/$mine/appointments/$wa_appt/notifications" "" "$TS" >/dev/null; json '[.items[] | select(.channel == "WHATSAPP" and .kind != "APPOINTMENT_REMINDER")] | length')"
  check "customer phone restored" 200 "$(status PUT /api/v1/me/phone '{"phone":"300 111 2233"}' "$T1")"
fi
# --- links of the appointment emails (T7.7): two taps; the code is the credential -------------
mail_total() { curl -s "$M/api/v1/search?query=to:$1" | jq -r '.messages_count // 0'; }
form() { # PATH TOKEN -> status of a form post (body in $tmp/b); honours Retry-After
  local code wait
  for _ in 1 2 3 4 5 6; do
    code=$(curl -s "${X[@]}" -X POST "$B$1" --data-urlencode "token=$2" -D "$tmp/h" -o "$tmp/b" -w '%{http_code}')
    [[ $code == 429 ]] || break
    wait=$(tr -d '\r' <"$tmp/h" | sed -n 's/^[Rr]etry-[Aa]fter: *//p')
    sleep "$((${wait:-10} + 1))"
  done
  echo "$code"
}
mail_text_with() { # email count-before pattern -> text of the newest email since count-before
  # that contains pattern (another email, e.g. a notice of the subscription, may arrive after it)
  local n id text
  for _ in $(seq 1 30); do
    n=$(($(mail_total "$1") - $2))
    if ((n > 0)); then
      for id in $(curl -s "$M/api/v1/search?query=to:$1&limit=$n" | jq -r '.messages[].ID'); do
        text=$(curl -s "$M/api/v1/message/$id" | jq -r '.Text')
        if [[ $text == *"$3"* ]]; then
          printf '%s' "$text"
          return
        fi
      done
    fi
    sleep 1
  done
}
link_of() { grep -o "https://[^ ]*$1?token=[A-Za-z0-9_%.-]*" <<<"$2" | head -1; }
tok() { echo "${1##*token=}"; }
before=$(mail_total "$EMAIL")
lk_start=$(status GET "$av&date=$tue" >/dev/null; json '.slots[0].startAt')
check "customer books (email links)" 201 "$(book "$lk_start" "e2e-$(date +%s)-links" "$T1")"
lk_appt=$(json .id)
# Other emails (the previous step's cancellation, a notice of the subscription) may arrive after
# it: look for the one with the links among the new ones.
lk_text=$(mail_text_with "$EMAIL" "$before" "/citas/confirmar?token=")
lk_confirm=$(link_of /citas/confirmar "$lk_text")
lk_resched=$(link_of /citas/reagendar "$lk_text")
lk_cancel=$(link_of /citas/cancelar "$lk_text")
check "  its email has the three links" 3 "$(for l in "$lk_confirm" "$lk_resched" "$lk_cancel"; do [[ -n $l ]] && echo x; done | wc -l | tr -d ' ')"
check "  Reagendar points to APPOINTMENT_RESCHEDULE_URL" 1 "$([[ $lk_resched == "$RESCHEDULE"\?token=* ]] && echo 1 || echo 0)"
check "first tap: the page" 200 "$(status GET "${lk_confirm#"$B"}")"
check "  security headers" 1 "$(hdrs | grep -ci "^content-security-policy: default-src 'none'; style-src 'unsafe-inline'; form-action 'self'")"
check "  changes nothing" PENDING_CONFIRMATION "$(status GET "/api/v1/me/appointments/$lk_appt" "" "$T1" >/dev/null; json .status)"
check "second tap confirms" "200 1" "$(form /citas/confirmar "$(tok "$lk_confirm")") $(grep -c -m1 'quedó confirmada' "$tmp/b")"
check "  status CONFIRMED" CONFIRMED "$(status GET "/api/v1/me/appointments/$lk_appt" "" "$T1" >/dev/null; json .status)"
check "the same link again: no longer valid" "200 1" "$(form /citas/confirmar "$(tok "$lk_confirm")") $(grep -c -m1 'ya no es válido' "$tmp/b")"
check "reschedule (frontend API): lookup" "null $svc" "$(status POST /api/v1/appointment-links/lookup "{\"token\":\"$(tok "$lk_resched")\",\"action\":\"RESCHEDULE\"}" >/dev/null; json '"\(.outcome) \(.appointment.serviceId)"')"
lk_new=$(status GET "$av&date=$tue" >/dev/null; json '.slots[0].startAt')
check "  moves it to a free time" "200 RESCHEDULED" "$(status POST /api/v1/appointment-links/apply "{\"token\":\"$(tok "$lk_resched")\",\"action\":\"RESCHEDULE\",\"startAt\":\"$lk_new\"}") $(json .outcome)"
check "  as the customer (history)" "RESCHEDULED" "$(status GET "/api/v1/business/$mine/appointments/$lk_appt/history" "" "$T1" >/dev/null; json '.items[-1].type')"
check "  the email's cancel link is spent" "200 1" "$(status GET "${lk_cancel#"$B"}") $(grep -c -m1 'ya no es válido' "$tmp/b")"
check "frees the slot (customer cancels)" 200 "$(status POST "/api/v1/me/appointments/$lk_appt/cancel" "" "$T1")"
check "a cancelled one cannot be confirmed" 409 "$(status POST "$st_appt/confirm" "" "$TS")"

# --- notification preferences (T7.9): read when each message is sent -----------------------------
prefs=/api/v1/me/notification-preferences
check "customer preferences: everything on" "true true true" "$(status GET "$prefs" "" "$T1" >/dev/null; json '"\(.whatsapp) \(.email) \(.reminders)"')"
check "  without any channel -> 400" "400 AT_LEAST_ONE_CHANNEL" "$(status PUT "$prefs" '{"whatsapp":false,"email":false,"reminders":true}' "$T1") $(json .code)"
check "  WhatsApp only, no reminders" "200 true false false" "$(status PUT "$prefs" '{"whatsapp":true,"email":false,"reminders":false}' "$T1") $(json '"\(.whatsapp) \(.email) \(.reminders)"')"
bpref="/api/v1/business/$mine/professionals/$pbarber/notification-preferences"
check "barber turns its emails off" "200 false" "$(status PUT "$bpref" '{"email":false}' "$TS") $(json .email)"
check "  the owner sees it" false "$(status GET "$bpref" "" "$T1" >/dev/null; json .email)"
pf_start=$(status GET "$av&date=$tue" >/dev/null; json '.slots[0].startAt')
check "customer books (preferences applied)" 201 "$(book "$pf_start" "e2e-$(date +%s)-prefs" "$T1")"
pf_appt=$(json .id)
pf_notif="/api/v1/business/$mine/appointments/$pf_appt/notifications"
for _ in $(seq 1 30); do # the worker sends (or skips) the notices within seconds
  [[ $(status GET "$pf_notif" "" "$T1" >/dev/null; json '[.items[] | select(.status == "PENDING" and .kind != "APPOINTMENT_REMINDER")] | length') == 0 ]] && break
  sleep 1
done
check "  customer's email skipped: opted out" "SKIPPED CUSTOMER_OPTED_OUT" "$(json '.items[] | select(.channel == "EMAIL" and .recipientRole == "CUSTOMER" and .kind == "APPOINTMENT_CREATED") | "\(.status) \(.skipReason)"')"
check "  barber's email skipped: turned off" "SKIPPED PROFESSIONAL_OPTED_OUT" "$(json '.items[] | select(.channel == "EMAIL" and .recipientRole == "PROFESSIONAL") | "\(.status) \(.skipReason)"')"
check "  its WhatsApp not blocked by the preferences" "(SENT|SKIPPED NOT_ALLOWLISTED)" "$(json '.items[] | select(.channel == "WHATSAPP" and .kind == "APPOINTMENT_CREATED") | "\(.status)\(if .skipReason then " " + .skipReason else "" end)"')"
check "  frees the slot" 200 "$(status POST "/api/v1/me/appointments/$pf_appt/cancel" "" "$T1")"
check "everything on again" 200 "$(status PUT "$prefs" '{"whatsapp":true,"email":true,"reminders":true}' "$T1")"
check "barber's emails on again" 200 "$(status PUT "$bpref" '{"email":true}' "$TS")"
check "the WhatsApp cap is for the platform admin" 403 "$(status GET "/api/v1/admin/businesses/$mine/whatsapp-limit" "" "$T1")"

# --- coherence of the agenda (T6.7) ------------------------------------------------------------
free3=$(status GET "$av&date=$tue" >/dev/null; json '.slots[0].startAt')
check "customer books again" 201 "$(book "$free3" "e2e-$(date +%s)-t67" "$T1")"
appt2=$(json .id)
end3=$(json .endAt)
check "absence over it -> 409" 409 "$(status POST "/api/v1/business/$mine/professionals/$pbarber/absences" "{\"start\":\"$free3\",\"end\":\"$end3\",\"reason\":\"Diligencia\"}" "$T1")"
check "  code AGENDA_CONFLICTS, lists it" "AGENDA_CONFLICTS $appt2" "$(json '"\(.code) \(.conflicts[0].id)"')"
check "barber drops Tuesday -> 409" 409 "$(status PUT "/api/v1/business/$mine/professionals/$pbarber/schedule" '{"days":[{"weekday":"MONDAY","workingHours":[{"start":"09:00","end":"18:00"}]}]}' "$TS")"
check "nothing to reassign" 0 "$(status GET "/api/v1/business/$mine/appointments/to-reassign" "" "$T1" >/dev/null; json '.items | length')"
check "owner deactivates the barber" 200 "$(status PATCH "/api/v1/business/$mine/professionals/$pbarber" '{"status":"INACTIVE"}' "$T1")"
check "his appointments are left to reassign" true "$(status GET "/api/v1/business/$mine/appointments/to-reassign" "" "$T1" >/dev/null; json '(.items | length) > 0 and all(.items[]; .needsReassignment)')"
check "owner reactivates the barber" 200 "$(status PATCH "/api/v1/business/$mine/professionals/$pbarber" '{"status":"ACTIVE"}' "$T1")"
check "nothing to reassign again" 0 "$(status GET "/api/v1/business/$mine/appointments/to-reassign" "" "$T1" >/dev/null; json '.items | length')"
status POST /api/v1/auth/logout "" "$TS" >/dev/null
# P-11: a second business (Idempotency-Key: the replay returns it), without demo: one per account
# (ADR-0023), it is PENDING_PAYMENT and not visible; another one is refused until it is paid.
second_key="e2e-$(date +%s)-second"
check "  a second business" 201 "$(status POST /api/v1/businesses "$own" "$T1" "Idempotency-Key: $second_key")"
second=$(json .id)
check "  same Idempotency-Key: the same business" "201 $second" "$(status POST /api/v1/businesses "$own" "$T1" "Idempotency-Key: $second_key") $(json .id)"
check "  both are mine" 2 "$(status GET /api/v1/me/memberships "" "$T1" >/dev/null; json "[.items[] | select(.role==\"OWNER\" and (.businessId==\"$mine\" or .businessId==\"$second\"))] | length")"
check "  no second demo: PENDING_PAYMENT, not visible" "PENDING_PAYMENT false null" \
  "$(status GET "/api/v1/business/$second" "" "$T1" >/dev/null; json '"\(.subscription.status) \(.subscription.entitled) \(.subscription.trialEndsAt)"')"
check "  a third while it is unpaid: 409 UNPAID_BUSINESS_PENDING" "409 UNPAID_BUSINESS_PENDING" "$(status POST /api/v1/businesses "$own" "$T1") $(json .code)"
if [[ -n ${ADMIN_EMAIL:-} && -n ${ADMIN_PASSWORD:-} ]]; then
  check "admin login" 200 "$(login "$ADMIN_EMAIL" "$ADMIN_PASSWORD")"
  TA=$(token)
  check "create business (owner = e2e user)" 201 "$(status POST /api/v1/admin/businesses "{\"types\":[\"spa\"],\"name\":\"QA E2E $(date +%s)\",\"contactPhone\":\"300 123 4567\",\"cityId\":\"$cali\",\"addressLine\":\"Calle 5 # 38-25\",\"ownerEmail\":\"$EMAIL\"}" "$TA")"
  biz=$(json .id)
  check "  starts ACTIVE (no activation needed), COP, America/Bogota" "ACTIVE COP America/Bogota \\+573001234567" "$(json '"\(.status) \(.currency) \(.timeZone) \(.contactPhone)"')"
  check "owner sees the membership" OWNER "$(status GET /api/v1/me/memberships "" "$T1" >/dev/null; json ".items[] | select(.businessId==\"$biz\") | .role")"
  check "suspend business (moderation)" SUSPENDED "$(status POST "/api/v1/admin/businesses/$biz/suspend" "" "$TA" >/dev/null; json .status)"
  check "reactivate business" ACTIVE "$(status POST "/api/v1/admin/businesses/$biz/activate" "" "$TA" >/dev/null; json .status)"
  check "suspend again (left suspended)" SUSPENDED "$(status POST "/api/v1/admin/businesses/$biz/suspend" "" "$TA" >/dev/null; json .status)"
  # P-16: the administrator lists the reviews of any business, a suspended one too.
  check "reviews of the suspended business (P-16)" "200 0 200 400" "$(status GET "/api/v1/admin/businesses/$biz/reviews" "" "$TA") $(json '.items | length') $(status GET "/api/v1/admin/businesses/$mine/reviews?hidden=true" "" "$TA") $(status GET "/api/v1/admin/businesses/$mine/reviews?hidden=yes" "" "$TA")"
  check "  unknown business -> 404" 404 "$(status GET /api/v1/admin/businesses/01a20aae-0000-7000-8000-000000000000/reviews "" "$TA")"
  # P-2: the administrator's geography reads (active and inactive).
  check "admin countries (P-2)" "200 true" "$(status GET /api/v1/admin/countries "" "$TA") $(json 'any(.items[]; .code == "CO")')"
  check "  divisions and cities" "200 true 200 true" "$(status GET /api/v1/admin/countries/CO/divisions "" "$TA") $(json 'any(.items[]; .code == "CO-VAC")') $(status GET "/api/v1/admin/divisions/$valle/cities" "" "$TA") $(json 'any(.items[]; .name == "Cali")')"
  check "  unknown country -> 404" 404 "$(status GET /api/v1/admin/countries/ZZ/divisions "" "$TA")"
  check "unverified owner rejected" 400 "$(status POST /api/v1/admin/businesses "{\"types\":[\"spa\"],\"name\":\"QA E2E bad\",\"contactPhone\":\"3001234567\",\"cityId\":\"$cali\",\"addressLine\":\"Calle 1\",\"ownerEmail\":\"nobody-$EMAIL\"}" "$TA")"
  # T7.9: the WhatsApp cap of a business (the platform pays): the default, then its own.
  check "WhatsApp cap of a business (default)" "200 true" "$(status GET "/api/v1/admin/businesses/$mine/whatsapp-limit" "" "$TA") $(json .isDefault)"
  check "  its own cap" "200 800 false" "$(status PUT "/api/v1/admin/businesses/$mine/whatsapp-limit" '{"monthlyLimit":800}' "$TA") $(json '"\(.monthlyLimit) \(.isDefault)"')"
  # Plans (ADR-0023): the administrator changes the plan (the business already paid Booka Pro in
  # 11B.2, so it stays ACTIVE); Solo (1) does not fit the business's active professionals.
  actives=$(status GET "/api/v1/business/$mine/professionals" "" "$T1" >/dev/null; json '[.items[] | select(.status == "ACTIVE")] | length')
  check "plans for the administrator (inactive ones too)" "200 3" "$(status GET /api/v1/admin/plans "" "$TA") $(json '.items | length')"
  check "set plan Booka Premium" "200 premium ACTIVE" "$(status PUT "/api/v1/admin/businesses/$mine/subscription/plan" '{"plan":"premium"}' "$TA") $(json '"\(.plan) \(.status)"')"
  check "  the owner sees it, unlimited" "Booka Premium null" "$(status GET "/api/v1/business/$mine" "" "$T1" >/dev/null; json '"\(.subscription.plan.name) \(.subscription.maxProfessionals)"')"
  check "  Booka Solo does not fit $actives active professionals" "409 PLAN_TOO_SMALL" "$(status PUT "/api/v1/admin/businesses/$mine/subscription/plan" '{"plan":"solo"}' "$TA") $(json .code)"
  check "  unknown plan -> 404" 404 "$(status PUT "/api/v1/admin/businesses/$mine/subscription/plan" '{"plan":"gold"}' "$TA")"
  # Metrics of the administrator (ADR-0027): today in Bogotá counts this run's businesses.
  # Bogotá is UTC-5 all year; the alpine runner has no time zone data (TZ= would be ignored and
  # give the UTC date after 19:00 in Bogotá), so the offset is applied by hand.
  bogota_now=$(($(date +%s) - 5 * 3600))
  today=$(date -u -d "@$bogota_now" +%F)
  mq="?from=$today&to=$today"
  check "metrics: subscriptions now" "200 true true" "$(status GET /api/v1/admin/metrics/subscriptions "" "$TA") $(json '.total >= 3') $(json '.byStatus.PENDING_PAYMENT >= 1')"
  check "metrics: revenue of today in COP" "200 true America/Bogota" "$(status GET "/api/v1/admin/metrics/revenue$mq" "" "$TA") $(json '[.currencies[].currency] | index("COP") != null') $(json .timeZone)"
  check "metrics: growth (this run's businesses)" "200 true" "$(status GET "/api/v1/admin/metrics/growth$mq" "" "$TA") $(json '.totals.newBusinesses >= 3')"
  check "metrics: revenue by month in UTC" "200 month UTC" "$(status GET "/api/v1/admin/metrics/revenue?from=2026-01-01&to=2026-12-31&groupBy=month&tz=UTC" "" "$TA") $(json '"\(.groupBy) \(.timeZone)"')"
  check "metrics: businesses by place" "200 true" "$(status GET /api/v1/admin/metrics/businesses "" "$TA") $(json '.total >= 3 and (.byCity | length) >= 1')"
  check "metrics: activity" "200 true 1" "$(status GET "/api/v1/admin/metrics/activity$mq" "" "$TA") $(json '.users.total >= 1') $(json '.series | length')"
  check "metrics: messages by channel" "200 WHATSAPP,EMAIL,PUSH" "$(status GET "/api/v1/admin/metrics/notifications$mq" "" "$TA") $(json '[.channels[].channel] | join(",")')"
  check "metrics: to before from -> 400 INVALID_RANGE" "400 INVALID_RANGE" "$(status GET "/api/v1/admin/metrics/growth?from=2026-11-02&to=2026-11-01" "" "$TA") $(json .code)"
  # Task M3 (ADR-0028): weeks, MRR series, first bookings, setup, spend and CAC per channel.
  check "metrics: revenue by week with its MRR" "200 week true" "$(status GET "/api/v1/admin/metrics/revenue$mq&groupBy=week" "" "$TA") $(json .groupBy) $(json '[.currencies[] | .mrrSeries | length == 1] | all')"
  check "metrics: activity booked and first bookings" "200 true" "$(status GET "/api/v1/admin/metrics/activity$mq&groupBy=week" "" "$TA") $(json '.totals.booked >= 0 and .totals.firstBookings >= 0 and .businessesWithBookings >= 0')"
  check "metrics: setup of the businesses" "200 true" "$(status GET "/api/v1/admin/metrics/setup$mq" "" "$TA") $(json '.total == .completed + .pending and .totals.registered >= 1')"
  month=$(date -u -d "@$bogota_now" +%Y-%m)
  # XTS is the ISO 4217 code for tests: it never replaces a spend recorded by the administrator.
  check "acquisition spend: record (QA E2E, then deleted)" "200 OTHER" "$(status PUT /api/v1/admin/acquisition-spend "{\"month\":\"$month\",\"channel\":\"OTHER\",\"currency\":\"XTS\",\"amountMinor\":100,\"note\":\"QA E2E\"}" "$TA") $(json .channel)"
  spend=$(json .id)
  check "  invalid channel -> 400 INVALID_CHANNEL" "400 INVALID_CHANNEL" "$(status PUT /api/v1/admin/acquisition-spend "{\"month\":\"$month\",\"channel\":\"RADIO\",\"currency\":\"COP\",\"amountMinor\":1}" "$TA") $(json '.errors[0].message')"
  check "metrics: CAC by month, channels of this run" "200 true true" "$(status GET "/api/v1/admin/metrics/acquisition$mq&groupBy=month" "" "$TA") $(json '[.currencies[] | select(.currency == "XTS") | .totals.spendMinor == 100 and .totals.cacMinor == null] | length == 1') $(json '[.channels[].channel] | index("INSTAGRAM") != null')"
  check "  by day -> 400 INVALID_GROUP_BY" "400 INVALID_GROUP_BY" "$(status GET "/api/v1/admin/metrics/acquisition$mq" "" "$TA") $(json '.errors[0].message')"
  check "  delete the spend of this run" "204 404" "$(status DELETE "/api/v1/admin/acquisition-spend/$spend" "" "$TA") $(status DELETE "/api/v1/admin/acquisition-spend/$spend" "" "$TA")"
  # G-17: a mandatory release blocks the older apps with 426. It uses specialist/ios (no QA
  # build in the stores yet) and puts back what was there, so no real app stays blocked.
  ios_url="https://apps.apple.com/co/app/booka-qa-e2e/id1"
  status GET /api/v1/admin/app-versions "" "$TA" >/dev/null
  prev=$(json '.items[] | select(.app == "specialist" and .platform == "ios") | "\(.minVersion) \(.latestVersion) \(.storeUrl)"')
  check "register a mandatory release (G-17)" "200 9.0.0 9.0.0" "$(status PUT /api/v1/admin/app-versions/specialist/ios "{\"latestVersion\":\"9.0.0\",\"storeUrl\":\"$ios_url\",\"allowDowngrade\":true}" "$TA") $(json '"\(.minVersion) \(.latestVersion)"')"
  check "  an older app gets 426 with the store link" "426 UPGRADE_REQUIRED $ios_url" "$(as_app /api/v1/countries specialist ios 8.9.9) $(json '"\(.code) \(.storeUrl)"')"
  check "  the same version, the web and android pass" "200 200 200" "$(as_app /api/v1/countries specialist ios 9.0.0) $(status GET /api/v1/countries) $(as_app /api/v1/countries specialist android 1.0.0)"
  check "  lowering it needs allowDowngrade -> 409" "409 VERSION_DOWNGRADE" "$(status PUT /api/v1/admin/app-versions/specialist/ios "{\"latestVersion\":\"1.0.0\",\"storeUrl\":\"$ios_url\"}" "$TA") $(json .code)"
  # Restore: the previous minimum and latest exactly (two steps), or 0.0.0 when there was none.
  read -r pmin plat purl <<<"${prev:-0.0.0 0.0.0 $ios_url}"
  status PUT /api/v1/admin/app-versions/specialist/ios "{\"latestVersion\":\"$pmin\",\"storeUrl\":\"$purl\",\"allowDowngrade\":true}" "$TA" >/dev/null
  check "  restored: the older app passes again" "200 $pmin $plat 200" "$(status PUT /api/v1/admin/app-versions/specialist/ios "{\"latestVersion\":\"$plat\",\"storeUrl\":\"$purl\",\"required\":false}" "$TA") $(json '"\(.minVersion) \(.latestVersion)"') $(as_app /api/v1/countries specialist ios "$pmin")"
  status POST /api/v1/auth/logout "" "$TA" >/dev/null
else
  echo "SKIP  business onboarding (set ADMIN_EMAIL and ADMIN_PASSWORD)"
fi

# --- the owner's pause of the business (ADR-0029, T1): after the admin block, which uses it ------
pause() { status POST "/api/v1/business/$mine/$1" "{\"password\":\"$2\"}" "$3"; }
login "$STAFF" "$PW1" >/dev/null # the coherence block logged the barber out
TS=$(token)
check "pause: wrong password -> 400 INVALID_PASSWORD" "400 INVALID_PASSWORD" "$(pause inactivate "no es la clave" "$T1") $(json '.errors[0].message')"
check "pause: the barber cannot -> 403" 403 "$(pause inactivate "$PW1" "$TS")"
check "pause the business (its future appointments canceled)" "200 INACTIVE true" "$(pause inactivate "$PW1" "$T1") $(json .business.status) $(json '.canceledAppointments >= 0')"
check "  hidden from customers -> 404" 404 "$(status GET "/api/v1/businesses/$myslug")"
check "  its staff cannot book -> 409 BUSINESS_INACTIVE" "409 BUSINESS_INACTIVE" "$(manual "$T1" "$pbarber" "$slot3" "e2e-$(date +%s)-p1" "$walkin_json") $(json .code)"
check "  no appointment ahead in its agenda" 0 "$(status GET "/api/v1/business/$mine/agenda?view=month&date=$tue" "" "$T1" >/dev/null; json '[.items[] | select(.status == "PENDING_CONFIRMATION" or .status == "CONFIRMED")] | length')"
check "reactivate it (plan running)" "200 ACTIVE" "$(pause reactivate "$PW1" "$T1") $(json .status)"
check "  visible again" 200 "$(status GET "/api/v1/businesses/$myslug")"

# --- the account's pause (ADR-0029, T2): the barber deactivates his account and comes back --------
deact_before=$(mail_total "$STAFF")
check "deactivate: wrong password -> 400 INVALID_PASSWORD" "400 INVALID_PASSWORD" "$(status POST /api/v1/me/deactivate '{"password":"no es la clave"}' "$TS") $(json '.errors[0].message')"
check "the barber deactivates his account" 204 "$(status POST /api/v1/me/deactivate "{\"password\":\"$PW1\"}" "$TS")"
check "  his session ended" 401 "$(status GET /api/v1/me "" "$TS")"
check "  his profile is inactive" INACTIVE "$(status GET "/api/v1/business/$mine/professionals" "" "$T1" >/dev/null; json ".items[] | select(.id == \"$pbarber\") | .status")"
check "  an email confirms it" true "$([[ $(mail_text_with "$STAFF" "$deact_before" "Reactivar mi cuenta") == *"Reactivar mi cuenta"* ]] && echo true || echo false)"
check "  login -> 403 ACCOUNT_DEACTIVATED" "403 ACCOUNT_DEACTIVATED" "$(login "$STAFF" "$PW1") $(json .code)"
check "he reactivates his account (session opened)" "200 true" "$(status POST /api/v1/auth/reactivate "{\"email\":\"$STAFF\",\"password\":\"$PW1\",\"clientType\":\"MOBILE\"}") $(json '.token != null')"
TS=$(json .token)
check "  his profile stays inactive until the owner" INACTIVE "$(status GET "/api/v1/business/$mine/professionals" "" "$T1" >/dev/null; json ".items[] | select(.id == \"$pbarber\") | .status")"
check "  the owner reactivates his profile" 200 "$(status PATCH "/api/v1/business/$mine/professionals/$pbarber" '{"status":"ACTIVE"}' "$T1")"
# --- deleting the account (ADR-0029, T3): 30 days to come back (the anonymization after them is
# covered by the integration tests) -------------------------------------------------------------
del_before=$(mail_total "$STAFF")
check "the barber asks to delete his account" 204 "$(status POST /api/v1/me/delete "{\"password\":\"$PW1\"}" "$TS")"
check "  an email gives the date" true "$([[ $(mail_text_with "$STAFF" "$del_before" "borraremos tus datos") == *"borraremos tus datos"* ]] && echo true || echo false)"
check "  login -> 403 ACCOUNT_DELETION_PENDING" "403 ACCOUNT_DELETION_PENDING" "$(login "$STAFF" "$PW1") $(json .code)"
check "he comes back within the 30 days" 200 "$(status POST /api/v1/auth/reactivate "{\"email\":\"$STAFF\",\"password\":\"$PW1\",\"clientType\":\"MOBILE\"}")"
check "  the owner reactivates his profile again" 200 "$(status PATCH "/api/v1/business/$mine/professionals/$pbarber" '{"status":"ACTIVE"}' "$T1")"

# --- change password (current session stays, others revoked) -------------------------------
login "$EMAIL" "$PW1" >/dev/null
T2=$(token)
check "change password wrong current" '400|401|403|422' "$(status POST /api/v1/me/password "{\"currentPassword\":\"wrong wrong wrong\",\"newPassword\":\"$PW2\"}" "$T1")"
check "change password" 204 "$(status POST /api/v1/me/password "{\"currentPassword\":\"$PW1\",\"newPassword\":\"$PW2\"}" "$T1")"
check "  current session still valid" 200 "$(status GET /api/v1/me "" "$T1")"
check "  other session revoked" 401 "$(status GET /api/v1/me "" "$T2")"
check "  old password rejected" 401 "$(login "$EMAIL" "$PW1")"
check "  new password accepted" 200 "$(login "$EMAIL" "$PW2")"

# --- forgot / reset password (all sessions revoked) ----------------------------------------
check "forgot password" 202 "$(status POST /api/v1/auth/password/forgot "{\"email\":\"$EMAIL\"}")"
check "forgot password unknown email (same answer)" 202 "$(status POST /api/v1/auth/password/forgot "{\"email\":\"nobody-$EMAIL\"}")"
link=$(mail_link reset-password)
check "reset email received" 1 "$([[ -n $link ]] && echo 1 || echo 0)"
check "  link points to PUBLIC_APP_URL" 1 "$([[ $link == "$APP"/reset-password* ]] && echo 1 || echo 0)"
rtok=${link##*token=}
check "reset with weak password" '400|422' "$(status POST /api/v1/auth/password/reset "{\"token\":\"$rtok\",\"newPassword\":\"12345678\"}")"
check "reset password" 200 "$(status POST /api/v1/auth/password/reset "{\"token\":\"$rtok\",\"newPassword\":\"$PW3\"}")"
check "  reset token reuse" '400|401|404|410|422' "$(status POST /api/v1/auth/password/reset "{\"token\":\"$rtok\",\"newPassword\":\"$PW1\"}")"
check "  sessions revoked after reset" 401 "$(status GET /api/v1/me "" "$T1")"
check "  login with reset password" 200 "$(login "$EMAIL" "$PW3")"

# --- logout / logout-all -------------------------------------------------------------------
T3=$(token)
login "$EMAIL" "$PW3" >/dev/null
T4=$(token)
check "logout" 204 "$(status POST /api/v1/auth/logout "" "$T3")"
check "  token unusable after logout" 401 "$(status GET /api/v1/me "" "$T3")"
check "  other session still valid" 200 "$(status GET /api/v1/me "" "$T4")"
login "$EMAIL" "$PW3" >/dev/null
T5=$(token)
check "logout-all" 200 "$(status POST /api/v1/auth/logout-all "" "$T4")"
check "  revoked count >= 2" 1 "$(( $(json ".revoked // 0") >= 2 ))"
check "  all sessions gone" 401 "$(status GET /api/v1/me "" "$T5")"

# --- rate limiting (last: blocks this IP on auth endpoints ~1 min) ---------------------------
if [[ ${SKIP_RATE_LIMIT:-0} != 1 ]]; then
  got=""
  for _ in $(seq 1 15); do
    got=$(NO_RETRY=1 login "ratelimit-$EMAIL" "whatever whatever")
    [[ $got == 429 ]] && break
  done
  check "auth rate limit reached" 429 "$got"
  check "  Retry-After header" 1 "$(grep -ci '^retry-after: [0-9]' <<<"$(hdrs)")"
  check "  code RATE_LIMITED" RATE_LIMITED "$(json .code)"
fi

echo "user: $EMAIL"
echo "failed: $fails"
exit "$fails"
