package abandonment

import (
	"fmt"
	"time"

	"github.com/Fteeliy/smart-retry-engine/internal/domain"
	"github.com/Fteeliy/smart-retry-engine/internal/service"
)

type abandonmentService struct{}

func New() service.AbandonmentService {
	return &abandonmentService{}
}

func (s *abandonmentService) Check(req domain.AbandonmentCheckRequest) domain.AbandonmentResult {
	elapsed := time.Duration(req.ElapsedSeconds) * time.Second
	history := req.AttemptHistory
	plan := req.Plan

	if elapsed > 48*time.Hour {
		return domain.AbandonmentResult{
			ShouldAbandon: true,
			Reason: fmt.Sprintf(
				"Cart lifetime exceeded: %.0f hours elapsed (threshold: 48h). Customer has almost certainly completed purchase elsewhere or abandoned intent.",
				elapsed.Hours(),
			),
		}
	}

	if req.Amount > 0 && req.Amount < 20 && elapsed > 6*time.Hour {
		return domain.AbandonmentResult{
			ShouldAbandon: true,
			Reason: fmt.Sprintf(
				"Impulse-purchase window closed: %.1f hours elapsed with no success on a low-value (%.2f) transaction. Purchase intent is no longer recoverable.",
				elapsed.Hours(), req.Amount,
			),
		}
	}

	if countDeclineCode(history, "do_not_honor") >= 2 && elapsed > 4*time.Hour {
		return domain.AbandonmentResult{
			ShouldAbandon: true,
			Reason: "Persistent do_not_honor after 2 retries and 4+ hours: issuer is actively blocking this transaction. Further retries risk fraud flag escalation.",
		}
	}

	// Abandon if a subsequent retry (not just the first attempt) also returned suspected_fraud.
	if countDeclineCode(history, "suspected_fraud") >= 1 && len(history) >= 2 {
		return domain.AbandonmentResult{
			ShouldAbandon: true,
			Reason: "Subsequent retry also returned suspected_fraud: issuer's fraud model is consistently flagging this transaction. Escalate to manual 3DS review instead of automated retry.",
		}
	}

	if plan.Strategy != nil && len(plan.Strategy.RetrySchedule) > 0 {
		now := req.CurrentTime
		if now.IsZero() {
			now = time.Now()
		}
		lastSlot := plan.Strategy.RetrySchedule[len(plan.Strategy.RetrySchedule)-1]
		if now.After(lastSlot) && !anySuccess(history) && len(history) >= plan.Strategy.MaxAttempts {
			return domain.AbandonmentResult{
				ShouldAbandon: true,
				Reason: fmt.Sprintf(
					"All %d retry slots exhausted without success. No further attempts scheduled.",
					plan.Strategy.MaxAttempts,
				),
			}
		}
	}

	return domain.AbandonmentResult{ShouldAbandon: false}
}

func countDeclineCode(history []domain.AttemptRecord, code string) int {
	n := 0
	for _, h := range history {
		if h.DeclineCode == code && !h.Success {
			n++
		}
	}
	return n
}

func anySuccess(history []domain.AttemptRecord) bool {
	for _, h := range history {
		if h.Success {
			return true
		}
	}
	return false
}
