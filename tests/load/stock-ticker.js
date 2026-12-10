import http from 'k6/http';
import { check } from 'k6';

const RATE = Number(__ENV.RATE || 1000);
const DURATION = __ENV.DURATION || '60s';
const REQUEST_PARAMS = __ENV.HOST_HEADER ? { headers: { Host: __ENV.HOST_HEADER } } : {};

export const options = {
  scenarios: {
    constant_rate: {
      executor: 'constant-arrival-rate',
      rate: RATE,
      timeUnit: '1s',
      duration: DURATION,
      preAllocatedVUs: 100,
      maxVUs: 500,
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(99)<100'],
  },
};

export function setup() {
  const response = http.get(`${__ENV.BASE_URL}/stock-ticker`, REQUEST_PARAMS);
  if (response.status !== 200) {
    throw new Error(`the cache warm-up request returned ${response.status}`);
  }
}

export default function () {
  const response = http.get(`${__ENV.BASE_URL}/stock-ticker`, REQUEST_PARAMS);
  check(response, { 'status is 200': (r) => r.status === 200 });
}
