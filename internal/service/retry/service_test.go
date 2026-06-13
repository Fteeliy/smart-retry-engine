package retry_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/Fteeliy/smart-retry-engine/internal/domain"
	"github.com/Fteeliy/smart-retry-engine/internal/service"
	svcRetry "github.com/Fteeliy/smart-retry-engine/internal/service/retry"
)

// mockPatternService is a minimal stub that satisfies service.PatternService.
type mockPatternService struct {
	pattern *domain.IssuerPattern
}

func (m *mockPatternService) Learn(_ []domain.HistoricalTransaction)   {}
func (m *mockPatternService) Get(_ string) *domain.IssuerPattern       { return m.pattern }
func (m *mockPatternService) GetAll() map[string]*domain.IssuerPattern { return nil }

type RetrySuite struct {
	suite.Suite
	svc    service.RetryService // no learned patterns
	svcWin service.RetryService // with maintenance window 02:00–04:00 UTC
}

func (s *RetrySuite) SetupTest() {
	s.svc = svcRetry.New(&mockPatternService{})
	s.svcWin = svcRetry.New(&mockPatternService{
		pattern: &domain.IssuerPattern{
			MaintenanceWindows: []domain.TimeWindow{
				{StartHourUTC: 2, EndHourUTC: 4, SuccessRate: 0.05, SampleSize: 30},
			},
		},
	})
}

func TestRetrySuite(t *testing.T) {
	suite.Run(t, new(RetrySuite))
}

func (s *RetrySuite) TestHardDeclines_AreNotRetryable() {
	hardCodes := []string{
		"stolen_card",
		"lost_card",
		"expired_card",
		"invalid_card_number",
		"card_not_supported",
		"do_not_honor_permanent",
	}
	for _, code := range hardCodes {
		plan := s.svc.BuildPlan(domain.FailedAuthorization{
			TransactionID: "tx-hard",
			DeclineCode:   code,
			Timestamp:     time.Now(),
		})
		s.Equal("hard", plan.DeclineType, "code %s: wrong decline type", code)
		s.False(plan.Retryable, "code %s: should not be retryable", code)
		s.Nil(plan.Strategy, "code %s: hard decline must have no strategy", code)
	}
}

func (s *RetrySuite) TestInsufficientFunds_AtNight_SchedulesNextMorning() {
	// 23:00 UTC — next 09:00 is 10h away (> 6h threshold) → same-day 09:00 skipped, lands next day.
	ts := time.Date(2026, 6, 13, 23, 0, 0, 0, time.UTC)
	plan := s.svc.BuildPlan(domain.FailedAuthorization{
		TransactionID: "tx-insuf-night",
		DeclineCode:   "insufficient_funds",
		Timestamp:     ts,
	})
	s.Require().NotNil(plan.Strategy)
	s.Require().NotEmpty(plan.Strategy.RetrySchedule)
	first := plan.Strategy.RetrySchedule[0].UTC()
	s.Equal(9, first.Hour())
	s.Equal(14, first.Day()) // next day
}

func (s *RetrySuite) TestInsufficientFunds_AtMidnight_SchedulesSameDayAt9() {
	// 00:00 UTC — 09:00 same day is 9h away (> 6h threshold) → valid same-day slot.
	ts := time.Date(2026, 6, 13, 0, 0, 0, 0, time.UTC)
	plan := s.svc.BuildPlan(domain.FailedAuthorization{
		TransactionID: "tx-insuf-midnight",
		DeclineCode:   "insufficient_funds",
		Timestamp:     ts,
	})
	s.Require().NotNil(plan.Strategy)
	first := plan.Strategy.RetrySchedule[0].UTC()
	s.Equal(9, first.Hour())
	s.Equal(13, first.Day()) // same day
}

func (s *RetrySuite) TestInsufficientFunds_EarlyMorning_PushesToNextDay() {
	// 08:00 UTC — 09:00 same day is only 1h away (< 6h threshold) → pushed to next day 09:00.
	ts := time.Date(2026, 6, 13, 8, 0, 0, 0, time.UTC)
	plan := s.svc.BuildPlan(domain.FailedAuthorization{
		TransactionID: "tx-insuf-morning",
		DeclineCode:   "insufficient_funds",
		Timestamp:     ts,
	})
	s.Require().NotNil(plan.Strategy)
	first := plan.Strategy.RetrySchedule[0].UTC()
	s.Equal(9, first.Hour())
	s.Equal(14, first.Day()) // pushed to next day
}

func (s *RetrySuite) TestIssuerUnavailable_FirstRetryIn5Min() {
	ts := time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)
	plan := s.svc.BuildPlan(domain.FailedAuthorization{
		TransactionID: "tx-unavail",
		DeclineCode:   "issuer_unavailable",
		Timestamp:     ts,
	})
	s.Require().NotNil(plan.Strategy)
	s.Equal(5, plan.Strategy.MaxAttempts)
	s.Len(plan.Strategy.RetrySchedule, 5)
	s.Equal(5*time.Minute, plan.Strategy.RetrySchedule[0].Sub(ts))
}

func (s *RetrySuite) TestSuspectedFraud_Requires3DS() {
	plan := s.svc.BuildPlan(domain.FailedAuthorization{
		TransactionID: "tx-fraud",
		DeclineCode:   "suspected_fraud",
		Timestamp:     time.Now(),
	})
	s.Require().NotNil(plan.Strategy)
	s.Equal("require_3ds", plan.Strategy.SpecialHandling)
	s.Equal(2, plan.Strategy.MaxAttempts)
}

func (s *RetrySuite) TestUnknownCode_ConservativeRetry() {
	plan := s.svc.BuildPlan(domain.FailedAuthorization{
		TransactionID: "tx-unknown",
		DeclineCode:   "completely_new_issuer_code_xyz",
		Timestamp:     time.Now(),
	})
	s.True(plan.Retryable)
	s.Equal("soft", plan.DeclineType)
	s.Require().NotNil(plan.Strategy)
	s.Equal(2, plan.Strategy.MaxAttempts)
	s.Len(plan.Strategy.RetrySchedule, 2)
}

func (s *RetrySuite) TestAttemptHistory_ReducesRemainingSchedule() {
	ts := time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)
	history := []domain.AttemptRecord{
		{AttemptedAt: ts.Add(5 * time.Minute), DeclineCode: "issuer_unavailable", Success: false},
		{AttemptedAt: ts.Add(20 * time.Minute), DeclineCode: "issuer_unavailable", Success: false},
	}
	plan := s.svc.BuildPlan(domain.FailedAuthorization{
		TransactionID:  "tx-history",
		DeclineCode:    "issuer_unavailable",
		Timestamp:      ts,
		AttemptHistory: history,
	})
	s.Require().NotNil(plan.Strategy)
	// issuer_unavailable maxAttempts=5; 2 used → 3 remaining.
	s.Len(plan.Strategy.RetrySchedule, 3)
}

func (s *RetrySuite) TestAttemptHistory_Exhausted_NotRetryable() {
	ts := time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)
	history := make([]domain.AttemptRecord, 5) // maxAttempts=5 for issuer_unavailable
	for i := range history {
		history[i] = domain.AttemptRecord{DeclineCode: "issuer_unavailable", Success: false}
	}
	plan := s.svc.BuildPlan(domain.FailedAuthorization{
		TransactionID:  "tx-exhausted",
		DeclineCode:    "issuer_unavailable",
		Timestamp:      ts,
		AttemptHistory: history,
	})
	s.False(plan.Retryable)
	s.Nil(plan.Strategy)
}

func (s *RetrySuite) TestMaintenanceWindow_ShiftsFirstRetry() {
	// Window 02:00–04:00 UTC. Issue at 01:58 → +5min = 02:03 → inside window → shift to 04:00.
	ts := time.Date(2026, 6, 13, 1, 58, 0, 0, time.UTC)
	plan := s.svcWin.BuildPlan(domain.FailedAuthorization{
		TransactionID: "tx-window",
		DeclineCode:   "issuer_unavailable",
		IssuerID:      "PKO_BP",
		Timestamp:     ts,
	})
	s.Require().NotNil(plan.Strategy)
	first := plan.Strategy.RetrySchedule[0].UTC()
	s.GreaterOrEqual(first.Hour(), 4, "retry must be scheduled after the 04:00 UTC window end")
	s.NotEmpty(plan.Strategy.IssuerNote, "IssuerNote must explain the shift")
}
