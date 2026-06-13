# Retry Strategy Documentation

## Overview

The Smart Retry Engine classifies every failed authorization as either a **hard decline** (permanent — never retry) or a **soft decline** (temporary — retry with intelligence). For soft declines, strategies are differentiated by decline code because each code has a distinct root cause and recovery window.

---

## Hard Declines — No Retry

| Code | Why No Retry |
|------|-------------|
| `stolen_card` | Card reported stolen. Retrying triggers additional fraud alerts and risks merchant blacklisting. |
| `lost_card` | Card reported lost. Same risk profile as `stolen_card`. |
| `expired_card` | Card is past its expiry date. No retry will succeed until the customer updates their payment details. |
| `invalid_card_number` | Card number fails Luhn check or is structurally invalid. A network/typo issue that requires correction, not retry. |
| `card_not_supported` | Card scheme (e.g., Discover) is not enabled for this processor. Requires routing change, not retry. |
| `do_not_honor_permanent` | Issuer has permanently blocked this card, not a transient state. Retrying will not succeed. |

---

## Soft Declines — Intelligent Retry

### `insufficient_funds`
**Root cause:** Not enough balance at time of authorization.

**Strategy:** Time-of-day aware — most consumers receive payroll deposits between 06:00–10:00. Retrying at midnight is pointless; retrying at 09:00 the next morning catches the peak post-payroll window.

| Attempt | When | Rationale |
|---------|------|-----------|
| 1 | Next 09:00 UTC (min 6h delay) | Post-payroll window |
| 2 | +24h | Second payroll cycle |
| 3 | +24h | Final attempt |

Max attempts: **3**

---

### `do_not_honor`
**Root cause:** Generic issuer rejection — the most common soft decline. Issuers send this when their fraud model is uncertain, when they have internal processing issues, or as a catch-all when no more specific code applies.

**Strategy:** Escalating backoff. First retry is quick (30 minutes) to catch transient issues; subsequent retries space out to avoid fraud flag escalation.

| Attempt | When | Rationale |
|---------|------|-----------|
| 1 | +30 min | Catch transient issuer hesitation |
| 2 | +2h | Allow issuer systems to recover |
| 3 | +24h | Next-day retry |
| 4 | +48h | Final attempt |

Max attempts: **4**

---

### `issuer_unavailable`
**Root cause:** Bank's authorization system is unreachable (network partition, maintenance, overload).

**Strategy:** Aggressive short-term retries to catch brief outages, tapering to longer gaps for extended maintenance.

| Attempt | When | Rationale |
|---------|------|-----------|
| 1 | +5 min | Catch sub-10-minute outages |
| 2 | +15 min | Extended brief outage |
| 3 | +1h | Likely scheduled maintenance |
| 4 | +4h | Extended maintenance |
| 5 | +24h | Next-day failsafe |

Max attempts: **5**

**Issuer pattern integration:** If the pattern learner has identified a maintenance window for this issuer (e.g., PKO_BP 02:00–04:00 UTC), the first retry is automatically shifted past that window.

---

### `suspected_fraud`
**Root cause:** The issuer's fraud scoring system flagged the transaction as suspicious.

**Strategy:** Minimal retries with mandatory 3DS (Strong Customer Authentication). Additional bare retries without 3DS will keep triggering the fraud model. The `require_3ds` flag tells the payment orchestrator to request SCA before the retry.

| Attempt | When | Special Handling |
|---------|------|-----------------|
| 1 | +15 min | `require_3ds: true` |
| 2 | +2h | `require_3ds: true` |

Max attempts: **2** — if both fail with 3DS, escalate to manual review.

---

### `try_again_later`
**Root cause:** Issuer is rate-limiting requests (velocity check hit, or explicit throttling).

**Strategy:** Respects the issuer's signal to back off. Increasing delays avoid compounding the rate limit.

| Attempt | When | Rationale |
|---------|------|-----------|
| 1 | +15 min | Minimum backoff |
| 2 | +1h | Rate limit window expiry |
| 3 | +6h | Extended cooling-off |

Max attempts: **3**

---

### `authentication_required`
**Root cause:** Issuer requires SCA/3DS before authorizing.

**Strategy:** Retry with `require_3ds: true` flag. Two attempts — if authentication still fails, the customer needs to be re-engaged.

Max attempts: **2** | First retry: **+10 min** | Special: `require_3ds: true`

---

### `transaction_not_permitted`
**Root cause:** Velocity limit, merchant category restriction, or daily limit reached.

**Strategy:** Two retries with significant gaps to allow restrictions to reset.

Max attempts: **2** | First retry: **+1h** | Second: **+24h**

---

## Issuer Pattern Learning (Stretch Goal)

The engine accepts historical transaction data via `POST /api/v1/patterns/learn`. It buckets success rates by `issuer × hour-of-day (UTC)` and identifies consecutive hours with success rate < 15% as **maintenance windows**. Subsequent retry schedules automatically skip those windows.

**Example:** PKO_BP shows 95% failure rate 02:00–04:00 UTC on weekdays. A retry otherwise scheduled at 03:00 will be shifted to 04:00.

---

## Smart Abandonment (Stretch Goal)

The abandonment detector (`POST /api/v1/abandonment/check`) evaluates whether a retry sequence should be stopped early:

| Rule | Threshold | Reasoning |
|------|-----------|-----------|
| Cart lifetime | > 48h elapsed | Customer has moved on or bought elsewhere |
| Impulse purchase window | > 6h elapsed | Low-value purchase intent is time-sensitive |
| `do_not_honor` persistence | ≥ 2 failed retries + > 4h | Issuer actively blocking; more retries risk fraud escalation |
| `suspected_fraud` persistence | Retry also returns `suspected_fraud` | Fraud model consistently triggers; automation unhelpful |
| Schedule exhausted | All slots passed, max attempts reached | No more retry opportunities |
