# Load Testing with k6

## Prerequisites

```bash
# macOS
brew install k6

# Docker
docker pull grafana/k6
```

## Running Tests

### 1. Create Finding Load Test

Tests POST /api/v1/findings with ramping VUs.

```bash
k6 run tests/load/create-finding.js \
  -e API_URL=http://localhost:8081 \
  -e API_KEY=dev-admin-key-change-me \
  -e TENANT=acme-corp
```

**What it validates:**
- API handles 100 concurrent VUs
- 95th percentile latency < 500ms
- Error rate < 1%
- Conflict rate < 5%

### 2. Concurrent Idempotency Test

50 VUs hit the same `Idempotency-Key` simultaneously.

```bash
k6 run tests/load/concurrent-idempotency.js \
  -e API_URL=http://localhost:8081 \
  -e API_KEY=dev-admin-key-change-me \
  -e TENANT=acme-corp
```

**Expected results:**
- Exactly 1 × HTTP 202 (first request wins)
- Exactly 49 × HTTP 200 (replays)
- Exactly 0 × HTTP 409 (no payload mismatch)

This proves the idempotency layer is race-safe under concurrent load.

### 3. List Findings Load Test

Tests GET /api/v1/findings with pagination.

```bash
k6 run tests/load/list-findings.js \
  -e API_URL=http://localhost:8081 \
  -e API_KEY=dev-admin-key-change-me \
  -e TENANT=acme-corp
```

**What it validates:**
- List endpoint handles 50 concurrent readers
- 95th percentile latency < 300ms
- Response includes valid `items` array

## Interpreting Results

```bash
# Output summary
     checks.........................: 99.5% ✓ 298  ✗ 2
     data_received..................: 1.2 MB
     data_sent......................: 450 kB
     http_req_duration..............: avg=120ms min=45ms med=110ms max=890ms p(90)=180ms p(95)=250ms
     http_req_failed................: 0.67%  ✓ 2   ✗ 298
     iteration_duration.............: avg=1.12s min=1.05s med=1.11s max=1.89s
     vus............................: 50    min=10  max=50
```

## CI Integration

Add to `.github/workflows/ci.yml`:

```yaml
  load-test:
    runs-on: ubuntu-latest
    needs: [integration-smoke]
    steps:
      - uses: actions/checkout@v4
      - uses: grafana/setup-k6-action@v1
      - name: Start stack
        run: docker compose up -d
      - name: Run load tests
        run: |
          k6 run --summary-trend-stats="avg,min,med,max,p(90),p(95)" \
            tests/load/create-finding.js
      - name: Stop stack
        if: always()
        run: docker compose down -v
```
