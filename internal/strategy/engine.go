package strategy

import (
	"fmt"
	"sync"
	"time"

	"github.com/Fteeliy/smart-retry-engine/internal/models"
)

// declineConfig holds the retry parameters for a specific decline code.
type declineConfig struct {
	isHard          bool
	maxAttempts     int
	backoffSeconds  []int  // gap before each successive attempt
	specialHandling string // e.g. "require_3ds", "alert_fraud_team"
	reason          string // human-readable explanation
}

var declineTable = map[string]declineConfig{
	// ── Hard declines ────────────────────────────────────────────────────────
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
		isHard:  true,
		reason:  "Card is past expiration — merchant should prompt customer to update payment method.",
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

	// ── Soft declines ────────────────────────────────────────────────────────
	// insufficient_funds: backoff is dynamic — computed at runtime based on time of day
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

// issuerPatternStore holds learned issuer patterns (populated by pattern learner).
var (
	issuerPatternMu   sync.RWMutex
	issuerPatternData = map[string]*models.IssuerPattern{}
)

// RegisterIssuerPatterns stores learned patterns so the engine can consult them.
func RegisterIssuerPatterns(patterns map[string]*models.IssuerPattern) {
	issuerPatternMu.Lock()
	defer issuerPatternMu.Unlock()
	for k, v := range patterns {
		issuerPatternData[k] = v
	}
}

// GetIssuerPattern returns learned data for an issuer (nil if unknown).
func GetIssuerPattern(issuerID string) *models.IssuerPattern {
	issuerPatternMu.RLock()
	defer issuerPatternMu.RUnlock()
	return issuerPatternData[issuerID]
}

// BuildRetryPlan is the core decision engine. It accepts a failed authorization
// and returns a structured retry plan (or a hard-decline verdict with no plan).
func BuildRetryPlan(fa models.FailedAuthorization) models.RetryPlan {
	cfg, known := declineTable[fa.DeclineCode]
	if !known {
		// Unknown code — treat conservatively as soft with minimal retries
		cfg = declineConfig{
			isHard:         false,
			maxAttempts:    2,
			backoffSeconds: []int{1800, 7200},
			reason:         fmt.Sprintf("Unknown decline code '%s'. Conservative retry schedule applied.", fa.DeclineCode),
		}
	}

	plan := models.RetryPlan{
		TransactionID: fa.TransactionID,
		Retryable:     !cfg.isHard,
		Reason:        cfg.reason,
	}

	if cfg.isHard {
		plan.DeclineType = "hard"
		return plan
	}

	plan.DeclineType = "soft"

	// Respect already-consumed attempts.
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

	schedule, issuerNote := buildSchedule(fa, backoffs)

	plan.Strategy = &models.Strategy{
		MaxAttempts:     cfg.maxAttempts,
		RetrySchedule:   schedule,
		BackoffSeconds:  backoffs,
		SpecialHandling: cfg.specialHandling,
		IssuerNote:      issuerNote,
	}

	return plan
}

// buildSchedule computes absolute retry timestamps, applying time-of-day and
// issuer-pattern intelligence.
func buildSchedule(fa models.FailedAuthorization, backoffs []int) ([]time.Time, string) {
	base := fa.Timestamp
	var schedule []time.Time
	var issuerNote string

	// Time-of-day awareness for insufficient_funds.
	if fa.DeclineCode == "insufficient_funds" {
		firstRetry := nextPayrollWindow(base)
		schedule = append(schedule, firstRetry)
		current := firstRetry
		for i := 1; i < len(backoffs); i++ {
			current = current.Add(time.Duration(backoffs[i]) * time.Second)
			current = skipMaintenanceWindow(current, fa.IssuerID)
			schedule = append(schedule, current)
		}
		return schedule, issuerNote
	}

	current := base
	pattern := GetIssuerPattern(fa.IssuerID)

	for i, backoff := range backoffs {
		candidate := current.Add(time.Duration(backoff) * time.Second)
		candidate = skipMaintenanceWindow(candidate, fa.IssuerID)

		if pattern != nil && i == 0 {
			// Check if the first retry falls in a known maintenance window.
			for _, win := range pattern.MaintenanceWindows {
				h := candidate.UTC().Hour()
				if h >= win.StartHourUTC && h < win.EndHourUTC && win.SuccessRate < 0.15 {
					skipHours := win.EndHourUTC - h
					candidate = candidate.Add(time.Duration(skipHours) * time.Hour)
					issuerNote = fmt.Sprintf(
						"First retry shifted past issuer %s maintenance window (%02d:00–%02d:00 UTC, %.0f%% success rate).",
						fa.IssuerID, win.StartHourUTC, win.EndHourUTC, win.SuccessRate*100,
					)
					break
				}
			}
		}

		schedule = append(schedule, candidate)
		current = candidate
	}

	return schedule, issuerNote
}

// nextPayrollWindow returns 09:00 UTC the next day (or same day if before 09:00),
// but never sooner than 6 hours from now.
func nextPayrollWindow(from time.Time) time.Time {
	from = from.UTC()
	candidate := time.Date(from.Year(), from.Month(), from.Day(), 9, 0, 0, 0, time.UTC)
	if !candidate.After(from.Add(6 * time.Hour)) {
		candidate = candidate.Add(24 * time.Hour)
	}
	return candidate
}

// skipMaintenanceWindow advances a timestamp past a known issuer maintenance
// window if the learned success rate is very low there.
func skipMaintenanceWindow(t time.Time, issuerID string) time.Time {
	pattern := GetIssuerPattern(issuerID)
	if pattern == nil {
		return t
	}
	h := t.UTC().Hour()
	for _, win := range pattern.MaintenanceWindows {
		if h >= win.StartHourUTC && h < win.EndHourUTC && win.SuccessRate < 0.15 {
			skipHours := win.EndHourUTC - h
			return t.Add(time.Duration(skipHours) * time.Hour)
		}
	}
	return t
}

// IsHardDecline returns true if the decline code is classified as hard.
func IsHardDecline(code string) bool {
	cfg, known := declineTable[code]
	if !known {
		return false
	}
	return cfg.isHard
}
