#!/usr/bin/env python3
"""Synthetic data for the load test (phase 12, C1). Runs ON the QA server (Mailpit on
127.0.0.1:8025) and prints a JSON document for k6 on stdout:

    ssh deploy@HOST 'python3 - N' < tests/load/setup_qa.py > fixture.json

It creates one business (the owner is its only professional, open every day 08:00-20:00, a
45-minute service, slots every 15 minutes) and N verified customers with a phone, and logs every
account in. Accounts are @example.test; nothing real. The auth endpoints allow 10 requests per
minute per IP, so N customers take about N/3 minutes (the script honours Retry-After)."""
import datetime as dt
import json
import re
import sys
import time
import urllib.error
import urllib.request

API = "https://booking-platform-col.duckdns.org"
MAIL = "http://127.0.0.1:8025"
PW = "Load-C1-pass-2026!"
TS = str(int(time.time()))
N = int(sys.argv[1]) if len(sys.argv) > 1 else 12


def log(*a):
    print(*a, file=sys.stderr, flush=True)


def call(method, url, body=None, token=None):
    h = {"Accept": "application/json"}
    if body is not None:
        h["Content-Type"] = "application/json"
    if token:
        h["Authorization"] = "Bearer " + token
    data = json.dumps(body).encode() if body is not None else None
    for _ in range(12):
        try:
            r = urllib.request.urlopen(urllib.request.Request(url, data, h, method=method), timeout=30)
            raw = r.read()
            return r.status, json.loads(raw) if raw else {}
        except urllib.error.HTTPError as e:
            if e.code == 429:
                time.sleep(int(e.headers.get("Retry-After", "10")) + 1)
                continue
            raw = e.read()
            try:
                return e.code, json.loads(raw)
            except ValueError:
                return e.code, {}
    raise SystemExit(f"{method} {url}: still rate limited")


def must(want, res, what):
    code, body = res
    if code != want:
        raise SystemExit(f"{what}: {code} {body}")
    return body


def mail_token(to):
    for _ in range(30):
        _, s = call("GET", f"{MAIL}/api/v1/search?query=to:{to}")
        for m in s.get("messages", []):
            _, msg = call("GET", f"{MAIL}/api/v1/message/{m['ID']}")
            hit = re.search(r"verify-email\?token=([A-Za-z0-9_%.-]+)", msg.get("Text", ""))
            if hit:
                return hit.group(1)
        time.sleep(1)
    raise SystemExit(f"no verification email for {to}")


def account(tag):
    email = f"load-c1-{TS}-{tag}@example.test"
    must(202, call("POST", API + "/api/v1/auth/register",
                   {"email": email, "password": PW, "fullName": f"Carga {tag}", "phone": "3001234567"}), "register")
    must(200, call("POST", API + "/api/v1/auth/verify-email", {"token": mail_token(email)}), "verify")
    b = must(200, call("POST", API + "/api/v1/auth/login",
                       {"email": email, "password": PW, "clientType": "MOBILE"}), "login")
    return email, b["token"]


owner_email, owner = account("owner")
log("owner ok")
d = must(200, call("GET", API + "/api/v1/countries/CO/divisions"), "divisions")
valle = next(x["id"] for x in d["items"] if x["code"] == "CO-VAC")
cs = must(200, call("GET", API + f"/api/v1/divisions/{valle}/cities"), "cities")
cali = next(x["id"] for x in cs["items"] if x["name"] == "Cali")
biz = must(201, call("POST", API + "/api/v1/businesses", {
    "types": ["barberia"], "name": f"Carga C1 {TS}", "contactPhone": "3001234567", "cityId": cali,
    "addressLine": "Calle 1", "acquisitionChannel": "OTHER"}, owner), "business")
bid, slug = biz["id"], biz["slug"]
must(200, call("PATCH", API + f"/api/v1/business/{bid}", {"bookingPolicy": {"slotIntervalMinutes": 15}}, owner), "policy")
pro = must(201, call("POST", API + f"/api/v1/business/{bid}/professionals",
                     {"email": owner_email, "displayName": "Especialista carga"}, owner), "professional")["id"]
days = ["MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY", "SUNDAY"]
must(200, call("PUT", API + f"/api/v1/business/{bid}/professionals/{pro}/schedule",
               {"days": [{"weekday": w, "workingHours": [{"start": "08:00", "end": "20:00"}]} for w in days]}, owner), "schedule")
svc = must(201, call("POST", API + f"/api/v1/business/{bid}/services",
                     {"name": "Corte carga", "durationMinutes": 45, "priceMinor": 3000000}, owner), "service")["id"]
must(200, call("PUT", API + f"/api/v1/business/{bid}/professionals/{pro}/services", {"serviceIds": [svc]}, owner), "assign")
log("business ok")

customers = []
for i in range(N):
    customers.append(account(f"c{i:02d}")[1])
    log(f"customer {i + 1}/{N}")

# Contested groups: every hour 08:00-18:00 (Bogotá, UTC-5) from the day after tomorrow on. Each
# group is attacked at t, t+15 and t+30 (a 45-minute service: all three overlap), and groups are
# an hour apart, so exactly one booking per group may win.
bogota = dt.timezone(dt.timedelta(hours=-5))
today = dt.datetime.now(bogota).date()
groups = []
for day in range(2, 5):
    date = today + dt.timedelta(days=day)
    for hour in range(8, 19):
        start = dt.datetime(date.year, date.month, date.day, hour, tzinfo=bogota).astimezone(dt.timezone.utc)
        groups.append([(start + dt.timedelta(minutes=15 * k)).strftime("%Y-%m-%dT%H:%M:%SZ") for k in range(3)])

print(json.dumps({
    "api": API, "businessId": bid, "slug": slug, "professionalId": pro, "serviceId": svc,
    "dates": sorted({g[0][:10] for g in groups}), "owner": owner, "customers": customers, "groups": groups,
}))
