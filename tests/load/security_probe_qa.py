#!/usr/bin/env python3
"""Black-box security probes against QA (phase 12, C2). Runs ON the QA server, after the load
test, with its fixture on stdin (tokens of synthetic accounts):

    ssh deploy@HOST 'python3 - ' < tests/load/security_probe_qa.py   # fixture path as argv[1]

Each probe prints PASS/FAIL; nothing here changes data except two bookings it cancels."""
import json
import socket
import ssl
import warnings
import sys
import time
import urllib.error
import urllib.request

warnings.simplefilter("ignore", DeprecationWarning)
fx = json.load(open(sys.argv[1]))
API = fx["api"]
HOST = API.split("//")[1]
fails = 0


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *a, **k):
        return None


opener = urllib.request.build_opener(NoRedirect)


def call(method, path, body=None, token=None, headers=None, raw=None, url=None):
    h = {"Accept": "application/json"}
    if body is not None or raw is not None:
        h["Content-Type"] = "application/json"
    if token:
        h["Authorization"] = "Bearer " + token
    h.update(headers or {})
    data = raw if raw is not None else (json.dumps(body).encode() if body is not None else None)
    req = urllib.request.Request(url or API + path, data, h, method=method)
    try:
        r = opener.open(req, timeout=30)
        return r.status, dict(r.headers), r.read()
    except urllib.error.HTTPError as e:
        return e.code, dict(e.headers), e.read()
    except (urllib.error.URLError, ConnectionError, ssl.SSLError):
        return 0, {}, b""  # the proxy closed the connection (e.g. body over its limit)


def check(name, ok, detail=""):
    global fails
    if not ok:
        fails += 1
    print(("PASS  " if ok else "FAIL  ") + f"{name:62s} {detail}")


def hdr(h, k):
    return next((v for kk, v in h.items() if kk.lower() == k.lower()), None)


owner, c0, c1 = fx["owner"], fx["customers"][0], fx["customers"][1]
bid = fx["businessId"]

# --- A05 security misconfiguration: headers, TLS, methods, errors --------------------------------
s, h, _ = call("GET", "/healthz")
check("HSTS (1 year)", "max-age=31536000" in (hdr(h, "Strict-Transport-Security") or ""), hdr(h, "Strict-Transport-Security"))
check("X-Content-Type-Options nosniff", (hdr(h, "X-Content-Type-Options") or "").lower() == "nosniff")
check("framing denied (X-Frame-Options or CSP frame-ancestors)",
      hdr(h, "X-Frame-Options") is not None or "frame-ancestors" in (hdr(h, "Content-Security-Policy") or ""),
      f"{hdr(h, 'X-Frame-Options')} | {hdr(h, 'Content-Security-Policy')}")
check("Referrer-Policy set", hdr(h, "Referrer-Policy") is not None, hdr(h, "Referrer-Policy"))
check("no Server / X-Powered-By header", hdr(h, "Server") is None and hdr(h, "X-Powered-By") is None)
s, h, _ = call("GET", "/healthz", url="http://" + HOST + "/healthz")
check("HTTP redirects to HTTPS", s in (301, 308) and (hdr(h, "Location") or "").startswith("https://"), f"{s} {hdr(h, 'Location')}")
for ver, name in ((ssl.TLSVersion.TLSv1, "TLS 1.0"), (ssl.TLSVersion.TLSv1_1, "TLS 1.1")):
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    ctx.check_hostname, ctx.verify_mode = False, ssl.CERT_NONE
    try:
        ctx.minimum_version = ctx.maximum_version = ver
        with socket.create_connection((HOST, 443), timeout=10) as sock, ctx.wrap_socket(sock, server_hostname=HOST):
            refused = False
    except (ssl.SSLError, OSError, ValueError):
        refused = True
    check(f"{name} refused", refused)
s, _, _ = call("TRACE", "/api/v1/me")
check("TRACE not allowed", s in (404, 405, 501), str(s))
s, h, b = call("POST", "/api/v1/auth/login", raw=b'{"email": "x@example.test", "password": ')
check("malformed JSON -> 400 problem+json, no internals",
      s == 400 and "problem+json" in (hdr(h, "Content-Type") or "") and b"goroutine" not in b and b".go:" not in b, str(s))
s, _, _ = call("POST", "/api/v1/auth/login", raw=b'{"email":"' + b"a" * (3 << 20) + b'"}')
check("3 MiB body -> 413/400 or connection closed by the proxy", s in (0, 400, 413), str(s))
s, _, _ = call("GET", "/api/v1/../../../etc/passwd")
check("path traversal -> no file", s in (400, 404, 301, 307, 308), str(s))

# --- CORS -------------------------------------------------------------------------------------------
s, h, _ = call("OPTIONS", "/api/v1/me", headers={"Origin": "https://evil.example", "Access-Control-Request-Method": "GET"})
check("CORS: unknown origin not allowed", hdr(h, "Access-Control-Allow-Origin") in (None, ""), f"{s} {hdr(h, 'Access-Control-Allow-Origin')}")
s, h, _ = call("GET", "/api/v1/me", token=c0, headers={"Origin": "null"})
check("CORS: origin null not allowed", hdr(h, "Access-Control-Allow-Origin") in (None, ""), str(hdr(h, "Access-Control-Allow-Origin")))

# --- A01 / API1 BOLA and API5 function-level authorization ---------------------------------------
s, _, b = call("GET", "/api/v1/me/appointments", token=c0)
mine = [a["id"] for a in json.loads(b).get("items", [])] if s == 200 else []
s1, _, b1 = call("GET", "/api/v1/me/appointments", token=c1)
theirs = [a["id"] for a in json.loads(b1).get("items", [])] if s1 == 200 else []
if theirs:
    s, _, _ = call("GET", f"/api/v1/me/appointments/{theirs[0]}", token=c0)
    check("customer reads another customer's appointment -> 404", s == 404, str(s))
    s, _, _ = call("POST", f"/api/v1/me/appointments/{theirs[0]}/cancel", token=c0)
    check("customer cancels another customer's appointment -> 404", s == 404, str(s))
else:
    print(f"      (customer 1 has no appointment to probe; customer 0 has {len(mine)})")
for path in (f"/api/v1/business/{bid}/agenda", f"/api/v1/business/{bid}/customers", f"/api/v1/business/{bid}/members"):
    s, _, _ = call("GET", path, token=c0)
    check(f"customer -> staff route {path.split(bid)[1]} denied", s in (403, 404), str(s))
s, _, _ = call("PATCH", f"/api/v1/business/{bid}", {"name": "Hacked"}, token=c0)
check("customer edits the business -> denied", s in (403, 404), str(s))
for path in ("/api/v1/admin/businesses", "/api/v1/admin/metrics/subscriptions"):
    s, _, _ = call("GET", path, token=owner)
    check(f"owner -> admin route {path} -> 403", s == 403, str(s))
s, _, _ = call("PUT", f"/api/v1/admin/businesses/{bid}/subscription/plan", {"plan": "premium"}, token=owner)
check("owner grants himself a plan -> 403", s == 403, str(s))
s, _, _ = call("POST", f"/api/v1/business/{bid}/subscription/checkout", {"plan": "solo", "period": "MONTHLY"}, token=c0)
check("customer pays for someone's business -> denied", s in (403, 404), str(s))
other = "01a26b35-a7d4-7eb8-bf99-000000000000"
s, _, _ = call("GET", f"/api/v1/business/{other}/agenda", token=owner)
check("owner -> unknown business -> 403/404", s in (403, 404), str(s))
s, _, _ = call("GET", "/api/v1/me", token="bp_s_" + "A" * 43)
check("forged session token -> 401", s == 401, str(s))
s, _, _ = call("GET", "/api/v1/me", headers={"Authorization": "Basic YWRtaW46YWRtaW4="})
check("other auth scheme -> 401", s == 401, str(s))

# --- API3 mass assignment ---------------------------------------------------------------------------
s, _, b = call("PATCH", "/api/v1/me", {"fullName": "Carga", "email": "evil@example.test", "roles": ["PLATFORM_ADMIN"]}, token=c0)
check("PATCH /me with extra fields -> 400", s == 400, str(s))
s, _, b = call("POST", "/api/v1/appointments", {"businessId": bid, "serviceId": fx["serviceId"],
               "professionalId": fx["professionalId"], "startAt": fx["groups"][0][0], "priceMinor": 1,
               "status": "CONFIRMED"}, token=c0, headers={"Idempotency-Key": f"probe-{time.time()}"})
check("booking with priceMinor/status fields -> 400", s == 400, str(s))

# --- A03 injection ----------------------------------------------------------------------------------
for q in ("' OR 1=1 --", "\"; DROP TABLE appointments; --", "%' UNION SELECT password_hash FROM users --"):
    s, _, b = call("GET", "/api/v1/businesses?cityId=00000000-0000-0000-0000-000000000000&q=" + urllib.request.quote(q))
    check(f"search q={q[:22]!r} -> no 500", s < 500 and b"password" not in b, str(s))
s, _, _ = call("GET", "/api/v1/businesses/" + urllib.request.quote("x' OR '1'='1"))
check("slug injection -> 404", s == 404, str(s))
s, _, _ = call("GET", f"/api/v1/businesses/{fx['slug']}/availability?serviceId=1%27%3B--&professionalId=x&date=2030-01-01")
check("availability with junk ids -> 400", s == 400, str(s))

# --- webhooks ---------------------------------------------------------------------------------------
s, _, _ = call("POST", "/api/v1/payments/webhooks/wompi", {"event": "transaction.updated", "data": {"transaction": {
    "id": "x", "status": "APPROVED", "reference": "bk_x", "amount_in_cents": 1}}, "signature": {"checksum": "0" * 64,
    "properties": ["transaction.id"]}, "timestamp": 1})
check("Wompi event with a forged checksum -> 401", s == 401, str(s))
s, _, _ = call("POST", "/api/v1/payments/webhooks/fake", {"id": "x"})
check("simulated gateway webhook disabled under Wompi", s in (400, 401, 404), str(s))
s, _, _ = call("POST", "/webhooks/whatsapp", {"object": "whatsapp_business_account", "entry": []},
               headers={"X-Hub-Signature-256": "sha256=" + "0" * 64})
check("WhatsApp webhook with a forged signature -> 401/403", s in (401, 403), str(s))

# --- A07 brute force (last: it rate-limits this IP for a minute) ------------------------------------
codes = []
for i in range(14):
    s, _, _ = call("POST", "/api/v1/auth/login", {"email": f"nobody-{i}@example.test", "password": "wrong-password-x", "clientType": "MOBILE"})
    codes.append(s)
check("login is rate limited (429 within 14 tries)", 429 in codes, " ".join(map(str, codes)))

print(f"\n{fails} failures")
