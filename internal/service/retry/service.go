package retry

import (
	"fmt"
	"time"

	"github.com/Fteeliy/smart-retry-engine/internal/domain"
	"github.com/Fteeliy/smart-retry-engine/internal/service"
)

type declineConfig struct {
	isHard          bool
	maxAttempts     int
	backoffSeconds  []int  // gap before each successive attempt
	specialHandling string // e.g. "require_3ds", "alert_fraud_team"
	reason          string
}

var declineTable = map[string]declineConfig{
	// ── Hard declines ──────────────────────────────────────────────────────
	"stolen_card": {
		isHard:          true,
		specialHandling: "alert_fraud_team",
		reason:          "Card reported stolen — retrying would trigger additional fraud alerts.",
	},
	"lost_card": {
		isHard:          true,
		specialHandling: "alert_fraud_team",
		reason:          "Card reported lost — retrying is pointless and may cause fraud escalation.",
	},
	"expired_card": {
		isHard: true,
		reason: "Card is past expiration — merchant should prompt customer to update payment method.",
	},
	"invalid_card_number": {
		isHard: true,
		reason: "Card number is structurally invalid — no retry will succeed without correction.",
	},
	"card_not_supported": {
		isHard: true,
		reason: "Card type is not supported by this processor — routing change required.",
	},
	"do_not_honor_permanent": {
		isHard: true,
		reason: "Issuer has permanently blocked this card.",
	},

	// ── Soft declines ──────────────────────────────────────────────────────
	// insufficient_funds: first retry uses payroll-window logic, not raw backoff
	"insufficient_funds": {
		isHard:         false,
		maxAttempts:    3,
		backoffSeconds: []int{28800, 86400, 86400}, // fallback 8h, 24h, 24h
		reason:         "Temporary lack of funds. Retry window aligned to likely payroll deposit times.",
	},
	"do_not_honor": {
		isHard:         false,
		maxAttempts:    4,
		backoffSeconds: []int{1800, 7200, 86400, 172800}, // 30m, 2h, 24h, 48h
		reason:         "Generic issuer rejection — usually transient. Escalating backoff avoids repeated declines.",
	},
	"issuer_unavailable": {
		isHard:         false,
		maxAttempts:    5,
		backoffSeconds: []int{300, 900, 3600, 14400, 86400}, // 5m, 15m, 1h, 4h, 24h
		reason:         "Bank system unreachable — short initial retries catch transient outages quickly.",
	},
	"suspected_fraud": {
		isHard:          false,
		maxAttempts:     2,
		backoffSeconds:  []int{900, 7200}, // 15m, 2h
		specialHandling: "require_3ds",
		reason:          "Issuer's fraud system flagged the transaction. Retry with 3DS authentication to provide stronger cardholder proof.",
	},
	"try_again_later": {
		isHard:         false,
		maxAttempts:    3,
		backoffSeconds: []int{900, 3600, 21600}, // 15m, 1h, 6h
		reason:         "Issuer is rate-limiting requests. Increasing backoff prevents further throttling.",
	},
	"authentication_required": {
		isHard:          false,
		maxAttempts:     2,
		backoffSeconds:  []int{600, 3600},
		specialHandling: "require_3ds",
		reason:          "Issuer requires SCA/3DS. Retry with strong customer authentication.",
	},
	"transaction_not_permitted": {
		isHard:         false,
		maxAttempts:    2,
		backoffSeconds: []int{3600, 86400},
		reason:         "Possibly a velocity or merchant-category restriction. Retry after a cooling-off period.",
	},
}

type retryService struct {
	patterns service.PatternService
}

func New(patterns service.PatternService) service.RetryService {
	return &retryService{patterns: patterns}
}

func (s *retryService) BuildPlan(fa domain.FailedAuthorization) domain.RetryPlan {
	cfg, known := declineTable[fa.DeclineCode]
	if !known {
		cfg = declineConfig{
			isHard:         false,
			maxAttempts:    2,
			backoffSeconds: []int{1800, 7200},
			reason:         fmt.Sprintf("Unknown decline code '%s'. Conservative retry schedule applied.", fa.DeclineCode),
		}
	}

	plan := domain.RetryPlan{
		TransactionID: fa.TransactionID,
		Retryable:     !cfg.isHard,
		Reason:        cfg.reason,
	}

	if cfg.isHard {
		plan.DeclineType = "hard"
		return plan
	}

	plan.DeclineType = "soft"

	attemptsUsed := len(fa.AttemptHistory)
	remainingAttempts := cfg.maxAttempts - attemptsUsed
	if remainingAttempts <= 0 {
		plan.Retryable = false
		plan.Reason = fmt.Sprintf("Maximum retry attempts (%d) already exhausted.", cfg.maxAttempts)
		return plan
	}

	backoffs := cfg.backoffSeconds
	if attemptsUsed < len(backoffs) {
		backoffs = backoffs[attemptsUsed:]
	}
	if len(backoffs) > remainingAttempts {
		backoffs = backoffs[:remainingAttempts]
	}

	schedule, issuerNote := s.buildSchedule(fa, backoffs)

	plan.Strategy = &domain.Strategy{
		MaxAttempts:     cfg.maxAttempts,
		RetrySchedule:   schedule,
		BackoffSeconds:  backoffs,
		SpecialHandling: cfg.specialHandling,
		IssuerNote:      issuerNote,
	}

	return plan
}

func (s *retryService) buildSchedule(fa domain.FailedAuthorization, backoffs []int) ([]time.Time, string) {
	base := fa.Timestamp
	var schedule []time.Time
	var issuerNote string

	if fa.DeclineCode == "insufficient_funds" {
		// First slot: payroll-aligned, then skip maintenance window for that issuer.
		firstRetry := s.skipMaintenanceWindow(nextPayrollWindow(base), fa.IssuerID)
		schedule = append(schedule, firstRetry)
		current := firstRetry
		for i := 1; i < len(backoffs); i++ {
			current = s.skipMaintenanceWindow(current.Add(time.Duration(backoffs[i])*time.Second), fa.IssuerID)
			schedule = append(schedule, current)
		}
		return schedule, issuerNote
	}

	current := base
	for i, backoff := range backoffs {
		candidate := current.Add(time.Duration(backoff) * time.Second)
		candidate, note := s.skipMaintenanceWindowWithNote(candidate, fa.IssuerID)
		if i == 0 && note != "" {
			issuerNote = note
		}
		schedule = append(schedule, candidate)
		current = candidate
	}

	return schedule, issuerNote
}

// skipMaintenanceWindowWithNote advances t past a known bad window and returns a
// human-readable note explaining the shift (empty if no shift occurred).
func (s *retryService) skipMaintenanceWindowWithNote(t time.Time, issuerID string) (time.Time, string) {
	pattern := s.patterns.Get(issuerID)
	if pattern == nil {
		return t, ""
	}
	h := t.UTC().Hour()
	for _, win := range pattern.MaintenanceWindows {
		if h >= win.StartHourUTC && h < win.EndHourUTC && win.SuccessRate < 0.15 {
			shifted := t.Add(time.Duration(win.EndHourUTC-h) * time.Hour)
			note := fmt.Sprintf(
				"Retry shifted past issuer %s maintenance window (%02d:00–%02d:00 UTC, %.0f%% success rate).",
				issuerID, win.StartHourUTC, win.EndHourUTC, win.SuccessRate*100,
			)
			return shifted, note
		}
	}
	return t, ""
}

// nextPayrollWindow returns the next 09:00 UTC, minimum 6 hours out.
func nextPayrollWindow(from time.Time) time.Time {
	from = from.UTC()
	candidate := time.Date(from.Year(), from.Month(), from.Day(), 9, 0, 0, 0, time.UTC)
	if !candidate.After(from.Add(6 * time.Hour)) {
		candidate = candidate.Add(24 * time.Hour)
	}
	return candidate
}

func (s *retryService) skipMaintenanceWindow(t time.Time, issuerID string) time.Time {
	shifted, _ := s.skipMaintenanceWindowWithNote(t, issuerID)
	return shifted
}
