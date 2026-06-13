# Smart Retry Engine

A backend service that intelligently retries failed payment authorizations based on decline reason, issuer patterns, and optimal timing strategies. Built for the Yuno Engineering Challenge.

## Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                        HTTP API (Gin)                           │
│   POST /retry/plan  │  POST /retry/simulate  │  GET /test-data  │
│   POST /patterns/learn  │  POST /abandonment/check              │
└──────────┬──────────────────────┬────────────────────┬──────────┘
           │                      │                    │
    ┌──────▼──────┐      ┌────────▼──────┐    ┌───────▼───────┐
    │  Strategy   │      │   Simulator   │    │    Pattern    │
    │   Engine    │◄─────│  (time-advance│    │    Learner    │
    │             │      │   mock)       │    │ (hourly stats)│
    └──────┬──────┘      └───────────────┘    └───────┬───────┘
           │                                          │
    ┌──────▼──────┐                          ┌────────▼──────────┐
    │  Decline    │                          │  Abandonment      │
    │  Code Table │                          │  Detector         │
    │ (per-code   │                          │  (rule-based)     │
    │  backoffs)  │                          └───────────────────┘
    └─────────────┘
```

**Key design decisions:**
- Pure in-memory — no database required, simplifies setup and deployment
- Strategy is code-specific: `issuer_unavailable` retries in 5 minutes; `insufficient_funds` waits until next 9 AM
- Issuer patterns learned from historical data update retry schedules in real-time
- All logic is deterministic and unit-testable (no hidden state)

## Quick Start

**Prerequisites:** Go 1.25+

```bash
git clone https://github.com/Fteeliy/smart-retry-engine
cd smart-retry-engine
go run ./cmd
# Server starts on :8080
```

Or with Docker:

```bash
docker build -t smart-retry-engine .
docker run -p 8080:8080 smart-retry-engine
```

## Running the Demo

```bash
chmod +x demo/demo.sh
./demo/demo.sh
```

This script walks through all 11 scenarios covering hard/soft declines, simulation, pattern learning, and abandonment detection.

---

## API Reference

### `POST /api/v1/retry/plan`

Classify a failed authorization and generate a retry schedule.

**Request:**
```json
{
  "transaction_id": "TXN-001",
  "decline_code": "insufficient_funds",
  "amount": 250.00,
  "currency": "PLN",
  "timestamp": "2026-06-13T23:00:00Z",
  "issuer_id": "ING_PL",
  "attempt_history": []
}
```

**Response — hard decline:**
```json
{
  "transaction_id": "TXN-001",
  "decline_type": "hard",
  "retryable": false,
  "reason": "Card reported stolen — retrying would trigger additional fraud alerts."
}
```

**Response — soft decline:**
```json
{
  "transaction_id": "TXN-002",
  "decline_type": "soft",
  "retryable": true,
  "reason": "Temporary lack of funds. Retry window aligned to likely payroll deposit times.",
  "strategy": {
    "max_attempts": 3,
    "retry_schedule": [
      "2026-06-14T09:00:00Z",
      "2026-06-15T09:00:00Z",
      "2026-06-16T09:00:00Z"
    ],
    "backoff_seconds": [28800, 86400, 86400],
    "special_handling": "",
    "issuer_note": ""
  }
}
```

---

### `POST /api/v1/retry/simulate`

Simulate executing a retry plan at a given mock time.

**Request:**
```json
{
  "plan": { /* RetryPlan from /retry/plan */ },
  "mock_current_time": "2026-06-14T10:00:00Z",
  "success_probability": 0.75
}
```

**Response:**
```json
{
  "attempts": [
    {
      "attempt_number": 1,
      "scheduled_at": "2026-06-14T09:00:00Z",
      "fired": true,
      "success": true,
      "note": "Authorization approved."
    }
  ],
  "outcome": "success",
  "total_attempts": 1,
  "time_to_success": "1h0m0s",
  "metrics": {
    "fired_attempts": 1,
    "pending_attempts": 2,
    "success_rate": 1.0,
    "total_span_seconds": 3600
  }
}
```

Possible `outcome` values: `success`, `exhausted`, `pending`, `not_retryable`

---

### `POST /api/v1/patterns/learn`

Submit historical transaction data to learn issuer-specific retry patterns.

**Request:** Array of historical transactions:
```json
[
  {
    "transaction_id": "HIST-001",
    "issuer_id": "PKO_BP",
    "timestamp": "2026-03-15T02:30:00Z",
    "decline_code": "issuer_unavailable",
    "success": false
  }
]
```

You can use the built-in dataset: `GET /api/v1/test-data/historical` returns 600 records.

**Response:**
```json
{
  "issuers_learned": 8,
  "transactions": 600,
  "patterns": {
    "PKO_BP": {
      "issuer_id": "PKO_BP",
      "maintenance_windows": [
        { "start_hour_utc": 2, "end_hour_utc": 4, "success_rate": 0.05, "sample_size": 47 }
      ],
      "hourly_success_rate": { "0": 0.82, "2": 0.05, ... },
      "total_transactions": 312,
      "overall_success_rate": 0.76
    }
  }
}
```

Once patterns are learned, subsequent `/retry/plan` calls for affected issuers will automatically skip their maintenance windows.

---

### `GET /api/v1/patterns/:issuer_id`

Retrieve the learned pattern for a specific issuer.

```bash
curl http://localhost:8080/api/v1/patterns/PKO_BP
```

---

### `POST /api/v1/abandonment/check`

Evaluate whether a retry sequence should be abandoned early.

**Request:**
```json
{
  "plan": { /* RetryPlan */ },
  "elapsed_seconds": 180000,
  "attempt_history": [
    { "attempted_at": "2026-06-12T09:00:00Z", "decline_code": "insufficient_funds", "success": false }
  ]
}
```

**Response:**
```json
{
  "should_abandon": true,
  "reason": "Cart lifetime exceeded: 50 hours elapsed (threshold: 48h). Customer has almost certainly completed purchase elsewhere or abandoned intent."
}
```

---

### `GET /api/v1/test-data`

Returns 120 pre-generated failed authorization records (80 soft, 40 hard) covering all decline codes, 8 issuers, 4 currencies, and 60 days of timestamps.

### `GET /api/v1/test-data/historical`

Returns 600 historical transaction records with embedded issuer patterns (PKO_BP maintenance window 02:00–04:00 UTC weekdays, CSOB_CZ 01:00–03:00 UTC Sundays).

### `GET /health`

Returns `{"status": "ok"}`.

---

## Supported Decline Codes

| Code | Type | Strategy |
|------|------|----------|
| `stolen_card` | Hard | No retry |
| `lost_card` | Hard | No retry |
| `expired_card` | Hard | No retry |
| `invalid_card_number` | Hard | No retry |
| `card_not_supported` | Hard | No retry |
| `insufficient_funds` | Soft | Next 09:00 UTC, then +24h×2 |
| `do_not_honor` | Soft | +30min, +2h, +24h, +48h |
| `issuer_unavailable` | Soft | +5min, +15min, +1h, +4h, +24h |
| `suspected_fraud` | Soft | +15min, +2h (3DS required) |
| `try_again_later` | Soft | +15min, +1h, +6h |
| `authentication_required` | Soft | +10min, +1h (3DS required) |
| `transaction_not_permitted` | Soft | +1h, +24h |

Full rationale for each strategy: [STRATEGIES.md](STRATEGIES.md)

---

## Key curl Commands

```bash
# Hard decline
curl -s -X POST http://localhost:8080/api/v1/retry/plan \
  -H 'Content-Type: application/json' \
  -d '{"transaction_id":"T1","decline_code":"stolen_card","amount":100,"currency":"EUR","timestamp":"2026-06-13T12:00:00Z","issuer_id":"PKO_BP","attempt_history":[]}'

# Soft decline — payroll timing
curl -s -X POST http://localhost:8080/api/v1/retry/plan \
  -H 'Content-Type: application/json' \
  -d '{"transaction_id":"T2","decline_code":"insufficient_funds","amount":250,"currency":"PLN","timestamp":"2026-06-13T23:00:00Z","issuer_id":"ING_PL","attempt_history":[]}'

# Learn patterns from built-in data
curl -s http://localhost:8080/api/v1/test-data/historical | \
  curl -s -X POST http://localhost:8080/api/v1/patterns/learn \
    -H 'Content-Type: application/json' -d @-

# View PKO_BP learned maintenance windows
curl -s http://localhost:8080/api/v1/patterns/PKO_BP
```

## What I'd Improve With More Time

- **Persistence:** Redis or PostgreSQL to survive restarts (critical for a real retry engine)
- **Webhook callbacks:** Notify merchant when a retry succeeds/is abandoned
- **Metrics endpoint:** Prometheus-compatible `/metrics` for observability
- **Per-issuer currency awareness:** Some banks treat high-value foreign-currency transactions differently
- **3DS flow integration:** Currently flagged via `special_handling`; a real system would integrate with the 3DS SDK
- **Adaptive success probabilities:** Use historical per-code success rates per issuer to weight retry schedules
