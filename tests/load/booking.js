// Load test of phase 12 (C1): zero double bookings under contention, and response times.
//
//   docker run --rm -i -v "$PWD:/w" -w /w grafana/k6 run -e FIXTURE=fixture.json \
//     tests/load/booking.js
//
// The fixture comes from tests/load/setup_qa.py (synthetic accounts in QA). Two scenarios:
//   race - for every group, all customers book at once (one parallel batch) at t, t+15 and t+30
//          of the same 45-minute service: exactly one 201 per group, the rest 409.
//   load - mixed traffic (public availability, catalog, business, my appointments) at a rising
//          arrival rate, after the race.
import http from 'k6/http';
import { check } from 'k6';
import { Counter, Rate } from 'k6/metrics';

const fx = JSON.parse(open(__ENV.FIXTURE || 'fixture.json'));
const RATE = Number(__ENV.MAX_RATE || 30); // requests per second at the top of the load scenario

const wins = new Counter('race_wins');
const groupsWithOneWin = new Rate('race_groups_with_exactly_one_win');
const unexpected = new Counter('race_unexpected_status');

export const options = {
  scenarios: {
    race: { executor: 'per-vu-iterations', vus: 1, iterations: fx.groups.length, exec: 'race', maxDuration: '5m' },
    load: {
      executor: 'ramping-arrival-rate', exec: 'load', startTime: '20s', timeUnit: '1s',
      preAllocatedVUs: 40, maxVUs: 120, startRate: 5,
      stages: [
        { target: Math.round(RATE / 3), duration: '1m' },
        { target: RATE, duration: '2m' },
        { target: RATE, duration: '2m' },
        { target: 0, duration: '20s' },
      ],
    },
  },
  thresholds: {
    race_groups_with_exactly_one_win: ['rate==1'],
    race_unexpected_status: ['count==0'],
    'http_req_failed{scenario:load}': ['rate<0.01'],
    'http_req_duration{scenario:load}': ['p(95)<800'],
    'http_req_duration{scenario:race}': ['p(95)<1500'],
  },
  summaryTrendStats: ['avg', 'med', 'p(90)', 'p(95)', 'p(99)', 'max'],
};

const json = { 'Content-Type': 'application/json' };

export function race() {
  const i = __ITER;
  const group = fx.groups[i];
  const reqs = fx.customers.map((tok, c) => ({
    method: 'POST',
    url: `${fx.api}/api/v1/appointments`,
    body: JSON.stringify({
      businessId: fx.businessId, serviceId: fx.serviceId, professionalId: fx.professionalId,
      startAt: group[c % group.length],
    }),
    params: {
      headers: Object.assign({ Authorization: `Bearer ${tok}`, 'Idempotency-Key': `c1-${i}-${c}-${Date.now()}` }, json),
      tags: { name: 'POST /appointments (race)' },
      responseCallback: http.expectedStatuses(201, 409),
    },
  }));
  const res = http.batch(reqs);
  let won = 0;
  for (const r of res) {
    if (r.status === 201) won++;
    else if (r.status !== 409) {
      unexpected.add(1);
      console.warn(`group ${i}: unexpected ${r.status} ${r.body && r.body.slice(0, 120)}`);
    }
  }
  wins.add(won);
  groupsWithOneWin.add(won === 1);
  check(won, { 'exactly one booking per contested group': (w) => w === 1 });
}

export function load() {
  const p = Math.random();
  const date = fx.dates[Math.floor(Math.random() * fx.dates.length)];
  if (p < 0.6) {
    http.get(`${fx.api}/api/v1/businesses/${fx.slug}/availability?serviceId=${fx.serviceId}&professionalId=${fx.professionalId}&date=${date}`,
      { tags: { name: 'GET availability' } });
  } else if (p < 0.8) {
    http.get(`${fx.api}/api/v1/businesses/${fx.slug}/catalog`, { tags: { name: 'GET catalog' } });
  } else if (p < 0.9) {
    http.get(`${fx.api}/api/v1/businesses/${fx.slug}`, { tags: { name: 'GET business' } });
  } else {
    const tok = fx.customers[Math.floor(Math.random() * fx.customers.length)];
    http.get(`${fx.api}/api/v1/me/appointments`, { headers: { Authorization: `Bearer ${tok}` }, tags: { name: 'GET my appointments' } });
  }
}
