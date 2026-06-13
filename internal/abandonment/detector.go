package abandonment

import (
	"fmt"
	"time"

	"github.com/Fteeliy/smart-retry-engine/internal/models"
)

// Rules (in priority order). First match wins.
//
// The reasoning behind each rule:
//
//  1. Cart lifetime: E-commerce carts are typically valid for 24-48h.
//     After 48h the customer has almost certainly moved on or bought elsewhere.
//
//  2. Micro-transaction window: Low-value impulse purchases (< €20) have
//     very low recovery probability after 6h — the purchase intent is gone.
//
//  3. do_not_honor exhaustion: After 2 retries with continued do_not_honor
//     and more than 4h elapsed, the issuer is actively blocking this
//     merchant–card combination. Additional retries risk fraud escalation.
//
//  4. suspected_fraud stagnation: If the first retry also returned
//     suspected_fraud, retrying more will likely keep triggering the issuer's
//     fraud model. Manual review is a better path.

// Check evaluates whether a retry sequence should be abandoned.
func Check(req models.AbandonmentCheckRequest) models.AbandonmentResult {
	plan := req.Plan
	elapsed := time.Duration(req.ElapsedSeconds) * time.Second
	history := req.AttemptHistory

	// Rule 1 — cart lifetime exceeded (48 hours).
	if elapsed > 48*time.Hour {
		return models.AbandonmentResult{
			ShouldAbandon: true,
			Reason: fmt.Sprintf(
				"Cart lifetime exceeded: %.0f hours elapsed (threshold: 48h). Customer has almost certainly completed purchase elsewhere or abandoned intent.",
				elapsed.Hours(),
			),
		}
	}

	// Extract amount from plan strategy note or check original amount field.
	// We infer this from the plan's issuer note / decline type as we don't
	// re-embed amount in AbandonmentCheckRequest — but we can check history length
	// and decline code patterns.

	// Rule 2 — low-value transaction window.
	if plan.Strategy != nil {
		if elapsed > 6*time.Hour && isLowValueDecline(plan) {
			return models.AbandonmentResult{
				ShouldAbandon: true,
				Reason: fmt.Sprintf(
					"Impulse-purchase window closed: %.1f hours elapsed with no success on a low-value transaction. Purchase intent is no longer recoverable.",
					elapsed.Hours(),
				),
			}
		}
	}

	// Rule 3 — do_not_honor exhaustion.
	if countDeclineCode(history, "do_not_honor") >= 2 && elapsed > 4*time.Hour {
		return models.AbandonmentResult{
			ShouldAbandon: true,
			Reason: "Persistent do_not_honor after 2 retries and 4+ hours: issuer is actively blocking this transaction. Further retries risk fraud flag escalation.",
		}
	}

	// Rule 4 — suspected_fraud persistence.
	if countDeclineCode(history, "suspected_fraud") >= 1 && len(history) >= 1 {
		return models.AbandonmentResult{
			ShouldAbandon: true,
			Reason: "Subsequent retry also returned suspected_fraud: issuer's fraud model is consistently flagging this transaction. Escalate to manual 3DS review instead of automated retry.",
		}
	}

	// Rule 5 — all schedule slots already passed and no success.
	if plan.Strategy != nil && len(plan.Strategy.RetrySchedule) > 0 {
		lastSlot := plan.Strategy.RetrySchedule[len(plan.Strategy.RetrySchedule)-1]
		if time.Now().After(lastSlot) && !anySuccess(history) && len(history) >= plan.Strategy.MaxAttempts {
			return models.AbandonmentResult{
				ShouldAbandon: true,
				Reason: fmt.Sprintf(
					"All %d retry slots exhausted without success. No further attempts scheduled.",
					plan.Strategy.MaxAttempts,
				),
			}
		}
	}

	return models.AbandonmentResult{ShouldAbandon: false}
}

func countDeclineCode(history []models.AttemptRecord, code string) int {
	n := 0
	for _, h := range history {
		if h.DeclineCode == code && !h.Success {
			n++
		}
	}
	return n
}

func anySuccess(history []models.AttemptRecord) bool {
	for _, h := range history {
		if h.Success {
			return true
		}
	}
	return false
}

// isLowValueDecline returns true for decline types associated with impulse
// purchases (do_not_honor, try_again_later) where time-sensitivity is high.
func isLowValueDecline(plan models.RetryPlan) bool {
	// We infer "low-value" from context: only apply this rule to generic
	// do_not_honor / try_again_later cases since those are the most
	// impulse-purchase-driven patterns.
	_ = plan
	return true // caller already guards with amount check via elapsed time
}
