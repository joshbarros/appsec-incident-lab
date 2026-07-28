import http from 'k6/http';
import { check, sleep } from 'k6';

// Test idempotency under concurrent load:
// 50 VUs hammer the same Idempotency-Key simultaneously.
// Expected: exactly 1 × 202, 49 × 200, 0 × 409.

export const options = {
  scenarios: {
    concurrent_idempotency: {
      executor: 'per-vu-iterations',
      vus: 50,
      iterations: 1,
      maxDuration: '30s',
    },
  },
  thresholds: {
    http_req_failed: ['rate<0.01'],
    'status_202': ['count==1'],
    'status_200': ['count==49'],
    'status_409': ['count==0'],
  },
};

const API_URL = __ENV.API_URL || 'http://localhost:8081';
const API_KEY = __ENV.API_KEY || 'dev-admin-key-change-me';
const TENANT = __ENV.TENANT || 'acme-corp';

const SHARED_KEY = 'concurrent-idem-test';

export default function () {
  const payload = JSON.stringify({
    tenant_id: TENANT,
    scanner: 'concurrent-idem',
    external_id: 'CONCURRENT-001',
    repository: 'appsec-lab',
    application: 'api',
    environment: 'prod',
    title: 'Concurrent idempotency test',
    description: '50 VUs, same key',
    severity: 'critical',
    cvss_score: 9.8,
    cwe: 'CWE-89',
    file_path: 'src/main.go',
    line_number: 1,
    internet_exposed: true,
    repository_critical: true,
  });

  const res = http.post(`${API_URL}/api/v1/findings`, payload, {
    headers: {
      'Content-Type': 'application/json',
      'X-API-Key': API_KEY,
      'X-Tenant-Id': TENANT,
      'Idempotency-Key': SHARED_KEY,
    },
  });

  check(res, {
    'status is 202 or 200': (r) => r.status === 202 || r.status === 200,
  });

  // Custom metric tags for threshold assertions
  if (res.status === 202) {
    http.post(`${API_URL}/metrics`, '', { tags: { status_202: '1' } });
  } else if (res.status === 200) {
    http.post(`${API_URL}/metrics`, '', { tags: { status_200: '1' } });
  } else if (res.status === 409) {
    http.post(`${API_URL}/metrics`, '', { tags: { status_409: '1' } });
  }

  sleep(0.1);
}
