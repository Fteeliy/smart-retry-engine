package simulator

import (
	"fmt"
	"math/rand"

	"github.com/Fteeliy/smart-retry-engine/internal/domain"
	"github.com/Fteeliy/smart-retry-engine/internal/service"
)

const defaultSuccessProbability = 0.65

type simulatorService struct{}

func New() service.SimulatorService {
	return &simulatorService{}
}

func (s *simulatorService) Simulate(req domain.SimulateRequest) domain.SimResult {
	plan := req.Plan
	mockNow := req.MockCurrentTime
	prob := req.SuccessProbability
	if prob <= 0 || prob > 1 {
		prob = defaultSuccessProbability
	}

	if !plan.Retryable || plan.Strategy == nil {
		return domain.SimResult{Outcome: "not_retryable"}
	}

	schedule := plan.Strategy.RetrySchedule
	result := domain.SimResult{}
	rng := rand.New(rand.NewSource(mockNow.UnixNano()))

	successCount := 0
	var successSlot *int
	for i, slot := range schedule {
		trace := domain.AttemptTrace{
			AttemptNumber: i + 1,
			ScheduledAt:   slot,
		}

		if slot.After(mockNow) {
			trace.Note = fmt.Sprintf("scheduled in %s", slot.Sub(mockNow).Round(1e9))
			result.Attempts = append(result.Attempts, trace)
			result.Metrics.PendingAttempts++
			continue
		}

		trace.Fired = true
		result.Metrics.FiredAttempts++

		if rng.Float64() < prob {
			trace.Success = true
			successCount++
			trace.Note = "Authorization approved."
			result.Attempts = append(result.Attempts, trace)
			idx := i
			successSlot = &idx
			break
		}

		trace.Note = "Authorization declined — will try next scheduled slot."
		result.Attempts = append(result.Attempts, trace)
	}

	allFired := result.Metrics.PendingAttempts == 0

	switch {
	case successCount > 0:
		result.Outcome = "success"
		if successSlot != nil && len(schedule) > 0 {
			span := schedule[*successSlot].Sub(schedule[0]).String()
			result.TimeToSuccess = &span
		}
	case allFired:
		result.Outcome = "exhausted"
	default:
		result.Outcome = "pending"
	}

	result.TotalAttempts = len(result.Attempts)
	if result.Metrics.FiredAttempts > 0 {
		result.Metrics.SuccessRate = float64(successCount) / float64(result.Metrics.FiredAttempts)
	}
	if len(schedule) > 0 {
		if span := mockNow.Sub(schedule[0]); span > 0 {
			result.Metrics.TotalSpanSeconds = span.Seconds()
		}
	}

	return result
}
