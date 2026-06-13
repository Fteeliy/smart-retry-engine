package simulator_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/Fteeliy/smart-retry-engine/internal/domain"
	svcSimulator "github.com/Fteeliy/smart-retry-engine/internal/service/simulator"
)

type SimulatorSuite struct {
	suite.Suite
}

func TestSimulatorSuite(t *testing.T) {
	suite.Run(t, new(SimulatorSuite))
}

// slots builds a RetrySchedule relative to base using the given offsets.
func slots(base time.Time, offsets ...time.Duration) []time.Time {
	out := make([]time.Time, len(offsets))
	for i, d := range offsets {
		out[i] = base.Add(d)
	}
	return out
}

func (s *SimulatorSuite) TestNotRetryable_ImmediateOutcome() {
	svc := svcSimulator.New()
	result := svc.Simulate(domain.SimulateRequest{
		Plan:            domain.RetryPlan{Retryable: false},
		MockCurrentTime: time.Now(),
	})
	s.Equal("not_retryable", result.Outcome)
	s.Zero(result.TotalAttempts)
}

func (s *SimulatorSuite) TestNilStrategy_NotRetryable() {
	svc := svcSimulator.New()
	result := svc.Simulate(domain.SimulateRequest{
		Plan:            domain.RetryPlan{Retryable: true, Strategy: nil},
		MockCurrentTime: time.Now(),
	})
	s.Equal("not_retryable", result.Outcome)
}

func (s *SimulatorSuite) TestAllFutureSlots_Pending() {
	svc := svcSimulator.New()
	now := time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)
	plan := domain.RetryPlan{
		Retryable: true,
		Strategy: &domain.Strategy{
			MaxAttempts:   3,
			RetrySchedule: slots(now, 1*time.Hour, 2*time.Hour, 4*time.Hour),
		},
	}
	result := svc.Simulate(domain.SimulateRequest{
		Plan:               plan,
		MockCurrentTime:    now,
		SuccessProbability: 1.0,
	})
	s.Equal("pending", result.Outcome)
	s.Equal(0, result.Metrics.FiredAttempts)
	s.Equal(3, result.Metrics.PendingAttempts)
}

func (s *SimulatorSuite) TestGuaranteedSuccess_FirstFiredSlot() {
	svc := svcSimulator.New()
	now := time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)
	past := now.Add(-6 * time.Hour)
	plan := domain.RetryPlan{
		Retryable: true,
		Strategy: &domain.Strategy{
			MaxAttempts:   3,
			RetrySchedule: slots(past, 1*time.Hour, 2*time.Hour, 3*time.Hour),
		},
	}
	result := svc.Simulate(domain.SimulateRequest{
		Plan:               plan,
		MockCurrentTime:    now,
		SuccessProbability: 1.0, // guaranteed success on the first fired slot
	})
	s.Equal("success", result.Outcome)
	s.Equal(1, result.Metrics.FiredAttempts)
	s.NotNil(result.TimeToSuccess)
}

func (s *SimulatorSuite) TestAllPastSlots_AllFired() {
	// With prob=0.0001 (effectively never succeeds with a deterministic seed), all 3 slots fire.
	svc := svcSimulator.New()
	now := time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)
	past := now.Add(-6 * time.Hour)
	plan := domain.RetryPlan{
		Retryable: true,
		Strategy: &domain.Strategy{
			MaxAttempts:   3,
			RetrySchedule: slots(past, 1*time.Hour, 2*time.Hour, 3*time.Hour),
		},
	}
	result := svc.Simulate(domain.SimulateRequest{
		Plan:               plan,
		MockCurrentTime:    now,
		SuccessProbability: 0.0001,
	})
	// All slots are in the past, so regardless of success/failure nothing can be "pending".
	s.NotEqual("pending", result.Outcome)
	s.Equal(0, result.Metrics.PendingAttempts)
}

func (s *SimulatorSuite) TestMixedSchedule_RemainingSlotsPending() {
	svc := svcSimulator.New()
	now := time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)
	plan := domain.RetryPlan{
		Retryable: true,
		Strategy: &domain.Strategy{
			MaxAttempts: 4,
			RetrySchedule: []time.Time{
				now.Add(-4 * time.Hour), // fired (past)
				now.Add(-2 * time.Hour), // fired (past)
				now.Add(2 * time.Hour),  // pending (future)
				now.Add(4 * time.Hour),  // pending (future)
			},
		},
	}
	result := svc.Simulate(domain.SimulateRequest{
		Plan:               plan,
		MockCurrentTime:    now,
		SuccessProbability: 0.0001, // both past slots fail
	})
	s.Equal("pending", result.Outcome)
	s.Equal(2, result.Metrics.PendingAttempts)
	s.Equal(2, result.Metrics.FiredAttempts)
}

func (s *SimulatorSuite) TestSuccessRateMetric_ReflectsFiredAttempts() {
	svc := svcSimulator.New()
	now := time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)
	past := now.Add(-6 * time.Hour)
	plan := domain.RetryPlan{
		Retryable: true,
		Strategy: &domain.Strategy{
			MaxAttempts:   2,
			RetrySchedule: slots(past, 1*time.Hour, 2*time.Hour),
		},
	}
	result := svc.Simulate(domain.SimulateRequest{
		Plan:               plan,
		MockCurrentTime:    now,
		SuccessProbability: 1.0,
	})
	s.Equal("success", result.Outcome)
	s.InDelta(1.0, result.Metrics.SuccessRate, 0.001)
}
