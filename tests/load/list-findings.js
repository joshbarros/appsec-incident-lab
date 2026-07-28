import http from "k6/http";
import { check, sleep } from "k6";

// List findings with pagination under load.

export const options = {
  stages: [
    { duration: "30s", target: 20 },
    { duration: "1m", target: 50 },
    { duration: "30s", target: 0 },
  ],
  thresholds: {
    http_req_duration: ["p(95)<300"],
    http_req_failed: ["rate<0.01"],
  },
};

const API_URL = __ENV.API_URL || "http://localhost:8081";
const API_KEY = __ENV.API_KEY || "dev-admin-key-change-me";
const TENANT = __ENV.TENANT || "acme-corp";

export default function () {
  const res = http.get(`${API_URL}/api/v1/findings?limit=50`, {
    headers: {
      "X-API-Key": API_KEY,
      "X-Tenant-Id": TENANT,
    },
  });

  check(res, {
    "status is 200": (r) => r.status === 200,
    "response time < 300ms": (r) => r.timings.duration < 300,
    "has items array": (r) => {
      const body = JSON.parse(r.body);
      return Array.isArray(body.items);
    },
  });

  sleep(0.5);
}
