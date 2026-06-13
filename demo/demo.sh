#!/usr/bin/env bash
# Smart Retry Engine — Demo Script
# Runs against localhost:8080 by default. Override with BASE_URL env var.
# Usage: ./demo/demo.sh [base_url]

set -e
BASE="${1:-${BASE_URL:-http://localhost:8080}}"

# Colour helpers
GREEN='\033[0;32m'; YELLOW='\033[1;33m'; CYAN='\033[0;36m'; NC='\033[0m'
hr() { echo -e "\n${YELLOW}════════════════════════════════════════${NC}"; }
title() { echo -e "${CYAN}► $1${NC}"; }

hr
title "1. Health check"
curl -s "$BASE/health" | python3 -m json.tool

hr
title "2. Hard decline — stolen_card (no retry plan)"
curl -s -X POST "$BASE/api/v1/retry/plan" \
  -H 'Content-Type: application/json' \
  -d '{
    "transaction_id": "DEMO-001",
    "decline_code":   "stolen_card",
    "amount":         149.99,
    "currency":       "EUR",
    "timestamp":      "2026-06-13T22:30:00Z",
    "issuer_id":      "PKO_BP",
    "attempt_history": []
  }' | python3 -m json.tool

hr
title "3. Soft decline — insufficient_funds at 11 PM (payroll-aligned schedule)"
PLAN=$(curl -s -X POST "$BASE/api/v1/retry/plan" \
  -H 'Content-Type: application/json' \
  -d '{
    "transaction_id": "DEMO-002",
    "decline_code":   "insufficient_funds",
    "amount":         250.00,
    "currency":       "PLN",
    "timestamp":      "2026-06-13T23:00:00Z",
    "issuer_id":      "ING_PL",
    "attempt_history": []
  }')
echo "$PLAN" | python3 -m json.tool

hr
title "4. Simulate the insufficient_funds plan — mock time = next morning (success expected)"
echo "$PLAN" | python3 -c "
import sys, json
plan = json.load(sys.stdin)
sim = {
  'plan': plan,
  'mock_current_time': '2026-06-14T10:00:00Z',
  'success_probability': 0.8
}
print(json.dumps(sim))
" | curl -s -X POST "$BASE/api/v1/retry/simulate" \
    -H 'Content-Type: application/json' \
    -d @- | python3 -m json.tool

hr
title "5. Soft decline — issuer_unavailable (quick 5-min retry)"
curl -s -X POST "$BASE/api/v1/retry/plan" \
  -H 'Content-Type: application/json' \
  -d '{
    "transaction_id": "DEMO-003",
    "decline_code":   "issuer_unavailable",
    "amount":         45.00,
    "currency":       "EUR",
    "timestamp":      "2026-06-13T14:00:00Z",
    "issuer_id":      "CSOB_CZ",
    "attempt_history": []
  }' | python3 -m json.tool

hr
title "6. Soft decline — suspected_fraud (3DS required)"
curl -s -X POST "$BASE/api/v1/retry/plan" \
  -H 'Content-Type: application/json' \
  -d '{
    "transaction_id": "DEMO-004",
    "decline_code":   "suspected_fraud",
    "amount":         1200.00,
    "currency":       "EUR",
    "timestamp":      "2026-06-13T16:00:00Z",
    "issuer_id":      "OTP_HU",
    "attempt_history": []
  }' | python3 -m json.tool

hr
title "7. Already retried once — remaining attempts reduced"
curl -s -X POST "$BASE/api/v1/retry/plan" \
  -H 'Content-Type: application/json' \
  -d '{
    "transaction_id": "DEMO-005",
    "decline_code":   "do_not_honor",
    "amount":         89.00,
    "currency":       "EUR",
    "timestamp":      "2026-06-13T12:00:00Z",
    "issuer_id":      "MBANK_PL",
    "attempt_history": [
      {"attempted_at": "2026-06-13T12:30:00Z", "decline_code": "do_not_honor", "success": false}
    ]
  }' | python3 -m json.tool

hr
title "8. Load historical data and learn issuer patterns"
echo "Loading 600 historical transactions..."
curl -s "$BASE/api/v1/test-data/historical" | \
  curl -s -X POST "$BASE/api/v1/patterns/learn" \
    -H 'Content-Type: application/json' \
    -d @- | python3 -c "
import sys, json
r = json.load(sys.stdin)
print(f'Issuers learned: {r[\"issuers_learned\"]}')
print(f'Transactions processed: {r[\"transactions\"]}')
for issuer, p in r['patterns'].items():
    wins = p.get('maintenance_windows', [])
    if wins:
        for w in wins:
            print(f'  {issuer}: maintenance window {w[\"start_hour_utc\"]:02d}:00–{w[\"end_hour_utc\"]:02d}:00 UTC (success rate: {w[\"success_rate\"]*100:.1f}%)')
"

hr
title "9. PKO_BP retry plan after learning (maintenance window avoided)"
# Declined at 01:58 UTC → first retry (+5 min) = 02:03 → inside PKO_BP window (02:00–04:00)
# Engine shifts it to 04:00 and adds issuer_note explaining the decision.
curl -s -X POST "$BASE/api/v1/retry/plan" \
  -H 'Content-Type: application/json' \
  -d '{
    "transaction_id": "DEMO-006",
    "decline_code":   "issuer_unavailable",
    "amount":         320.00,
    "currency":       "PLN",
    "timestamp":      "2026-06-13T01:58:00Z",
    "issuer_id":      "PKO_BP",
    "attempt_history": []
  }' | python3 -m json.tool

hr
title "10. Smart abandonment check — cart too old"
curl -s -X POST "$BASE/api/v1/abandonment/check" \
  -H 'Content-Type: application/json' \
  -d '{
    "plan": {
      "transaction_id": "DEMO-007",
      "decline_type": "soft",
      "retryable": true,
      "reason": "Temporary lack of funds."
    },
    "elapsed_seconds": 180000,
    "attempt_history": [
      {"attempted_at": "2026-06-12T09:00:00Z", "decline_code": "insufficient_funds", "success": false}
    ]
  }' | python3 -m json.tool

hr
title "11. Test data summary"
curl -s "$BASE/api/v1/test-data" | python3 -c "
import sys, json
records = json.load(sys.stdin)
from collections import Counter
codes = Counter(r['decline_code'] for r in records)
print(f'Total records: {len(records)}')
for code, count in sorted(codes.items(), key=lambda x: -x[1]):
    print(f'  {code}: {count}')
"

hr
echo -e "${GREEN}Demo complete!${NC}"
