package abandonment_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/Fteeliy/smart-retry-engine/internal/domain"
	svcAbandonment "github.com/Fteeliy/smart-retry-engine/internal/service/abandonment"
)

type AbandonmentSuite struct {
	suite.Suite
}

func TestAbandonmentSuite(t *testing.T) {
	suite.Run(t, new(AbandonmentSuite))
}

func (s *AbandonmentSuite) TestCartLifetime_Exceeded_ShouldAbandon() {
	svc := svcAbandonment.New()
	result := svc.Check(domain.AbandonmentCheckRequest{
		ElapsedSeconds: (49 * time.Hour).Seconds(),
	})
	s.True(result.ShouldAbandon)
	s.Contains(result.Reason, "Cart lifetime exceeded")
}

func (s *AbandonmentSuite) TestImpulsePurchase_LowValue_WindowClosed() {
	svc := svcAbandonment.New()
	result := svc.Check(domain.AbandonmentCheckRequest{
		Amount:         9.99,
		ElapsedSeconds: (7 * time.Hour).Seconds(),
	})
	s.True(result.ShouldAbandon)
	s.Contains(result.Reason, "Impulse-purchase")
}

func (s *AbandonmentSuite) TestImpulsePurchase_HighValue_NotAbandoned() {
	// Amount is above the €20 impulse threshold — rule 2 must not fire.
	svc := svcAbandonment.New()
	result := svc.Check(domain.AbandonmentCheckRequest{
		Amount:         150.0,
		ElapsedSeconds: (7 * time.Hour).Seconds(),
	})
	s.False(result.ShouldAbandon)
}

func (s *AbandonmentSuite) TestImpulsePurchase_LowValue_RecentDecline_NotAbandoned() {
	// Amount qualifies but elapsed is under 6h — rule 2 must not fire.
	svc := svcAbandonment.New()
	result := svc.Check(domain.AbandonmentCheckRequest{
		Amount:         5.00,
		ElapsedSeconds: (2 * time.Hour).Seconds(),
	})
	s.False(result.ShouldAbandon)
}

func (s *AbandonmentSuite) TestDoNotHonor_Persistent_ShouldAbandon() {
	svc := svcAbandonment.New()
	result := svc.Check(domain.AbandonmentCheckRequest{
		ElapsedSeconds: (5 * time.Hour).Seconds(),
		AttemptHistory: []domain.AttemptRecord{
			{DeclineCode: "do_not_honor", Success: false},
			{DeclineCode: "do_not_honor", Success: false},
		},
	})
	s.True(result.ShouldAbandon)
	s.Contains(result.Reason, "do_not_honor")
}

func (s *AbandonmentSuite) TestDoNotHonor_OnlyOnce_NotAbandoned() {
	// Rule 3 requires >= 2 do_not_honor declines; a single occurrence should not trigger it.
	svc := svcAbandonment.New()
	result := svc.Check(domain.AbandonmentCheckRequest{
		ElapsedSeconds: (5 * time.Hour).Seconds(),
		AttemptHistory: []domain.AttemptRecord{
			{DeclineCode: "do_not_honor", Success: false},
		},
	})
	s.False(result.ShouldAbandon)
}

func (s *AbandonmentSuite) TestSuspectedFraud_PersistsOnRetry_ShouldAbandon() {
	svc := svcAbandonment.New()
	result := svc.Check(domain.AbandonmentCheckRequest{
		AttemptHistory: []domain.AttemptRecord{
			{DeclineCode: "suspected_fraud", Success: false}, // original attempt
			{DeclineCode: "suspected_fraud", Success: false}, // retry also returned fraud
		},
	})
	s.True(result.ShouldAbandon)
	s.Contains(result.Reason, "suspected_fraud")
}

func (s *AbandonmentSuite) TestSuspectedFraud_FirstAttemptOnly_NotAbandoned() {
	// With only one history entry we cannot confirm the retry also returned fraud — do not abandon.
	svc := svcAbandonment.New()
	result := svc.Check(domain.AbandonmentCheckRequest{
		AttemptHistory: []domain.AttemptRecord{
			{DeclineCode: "suspected_fraud", Success: false},
		},
	})
	s.False(result.ShouldAbandon)
}

func (s *AbandonmentSuite) TestAllSlotsExhausted_ShouldAbandon() {
	svc := svcAbandonment.New()
	now := time.Date(2026, 6, 13, 18, 0, 0, 0, time.UTC)
	past := now.Add(-23 * time.Hour)
	plan := domain.RetryPlan{
		Retryable: true,
		Strategy: &domain.Strategy{
			MaxAttempts: 2,
			RetrySchedule: []time.Time{
				past.Add(1 * time.Hour),
				past.Add(5 * time.Hour),
			},
		},
	}
	result := svc.Check(domain.AbandonmentCheckRequest{
		Plan: plan,
		AttemptHistory: []domain.AttemptRecord{
			{DeclineCode: "do_not_honor", Success: false},
			{DeclineCode: "do_not_honor", Success: false},
		},
		CurrentTime: now,
	})
	s.True(result.ShouldAbandon)
	s.Contains(result.Reason, "exhausted")
}

func (s *AbandonmentSuite) TestNoAbandonment_AllCriteriaClear() {
	svc := svcAbandonment.New()
	result := svc.Check(domain.AbandonmentCheckRequest{
		Amount:         50.0,
		ElapsedSeconds: (1 * time.Hour).Seconds(),
		AttemptHistory: []domain.AttemptRecord{
			{DeclineCode: "issuer_unavailable", Success: false},
		},
	})
	s.False(result.ShouldAbandon)
	s.Empty(result.Reason)
}
