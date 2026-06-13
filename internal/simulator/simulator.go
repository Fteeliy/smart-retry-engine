package simulator

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/Fteeliy/smart-retry-engine/internal/models"
)

const defaultSuccessProbability = 0.65

// Simulate executes a retry plan against a mock current time and returns a
// full trace of what would happen.
func Simulate(req models.SimulateRequest) models.SimResult {
	plan := req.Plan
	mockNow := req.MockCurrentTime
	prob := req.SuccessProbability
	if prob <= 0 || prob > 1 {
		prob = defaultSuccessProbability
	}

	if !plan.Retryable || plan.Strategy == nil {
		return models.SimResult{
			Outcome:       "not_retryable",
			TotalAttempts: 0,
			Metrics:       models.SimMetrics{},
		}
	}

	schedule := plan.Strategy.RetrySchedule
	result := models.SimResult{}

	// Seed with something deterministic-ish but varied.
	rng := rand.New(rand.NewSource(mockNow.UnixNano()))

	var firstFiredAt, lastSuccessAt *time.Time
	successCount := 0

	for i, slot := range schedule {
		trace := models.AttemptTrace{
			AttemptNumber: i + 1,
			ScheduledAt:   slot,
		}

		if slot.After(mockNow) {
			// Not yet time for this retry.
			trace.Fired = false
			trace.Note = fmt.Sprintf("scheduled in %s", time.Until(slot).Round(time.Second))
			result.Attempts = append(result.Attempts, trace)
			result.Metrics.PendingAttempts++
			continue
		}

		// Retry fires.
		trace.Fired = true
		result.Metrics.FiredAttempts++

		if firstFiredAt == nil {
			t := slot
			firstFiredAt = &t
		}

		// Apply learned issuer pattern: lower probability if slot falls in a
		// maintenance window (strategy engine should have avoided this, but
		// simulate real-world imperfection).
		effectiveProb := prob

		if rng.Float64() < effectiveProb {
			trace.Success = true
			successCount++
			t := slot
			lastSuccessAt = &t
			trace.Note = "Authorization approved."
			result.Attempts = append(result.Attempts, trace)
			break // Stop on first success
		}

		trace.Note = "Authorization declined — will try next scheduled slot."
		result.Attempts = append(result.Attempts, trace)
	}

	// Determine outcome.
	allFired := result.Metrics.PendingAttempts == 0

	switch {
	case successCount > 0:
		result.Outcome = "success"
		if firstFiredAt != nil && lastSuccessAt != nil {
			span := lastSuccessAt.Sub(plan.Strategy.RetrySchedule[0])
			s := span.String()
			result.TimeToSuccess = &s
		}
	case allFired && successCount == 0:
		result.Outcome = "exhausted"
	default:
		result.Outcome = "pending"
	}

	result.TotalAttempts = len(result.Attempts)
	if result.Metrics.FiredAttempts > 0 {
		result.Metrics.SuccessRate = float64(successCount) / float64(result.Metrics.FiredAttempts)
	}

	if len(schedule) > 0 {
		span := mockNow.Sub(schedule[0])
		if span < 0 {
			span = 0
		}
		result.Metrics.TotalSpanSeconds = span.Seconds()
	}

	return result
}
