package patterns_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/suite"

	"github.com/Fteeliy/smart-retry-engine/internal/domain"
	svcPatterns "github.com/Fteeliy/smart-retry-engine/internal/service/patterns"
)

type PatternSuite struct {
	suite.Suite
}

func TestPatternSuite(t *testing.T) {
	suite.Run(t, new(PatternSuite))
}

func txAt(issuerID string, hour int, success bool) domain.HistoricalTransaction {
	return domain.HistoricalTransaction{
		IssuerID:  issuerID,
		Timestamp: time.Date(2026, 6, 13, hour, 0, 0, 0, time.UTC),
		Success:   success,
	}
}

func (s *PatternSuite) TestLearn_ComputesHourlySuccessRates() {
	svc := svcPatterns.New()
	history := []domain.HistoricalTransaction{
		txAt("ING", 10, true),
		txAt("ING", 10, true),
		txAt("ING", 10, false),
		txAt("ING", 14, true),
		txAt("ING", 14, true),
		txAt("ING", 14, true),
	}
	svc.Learn(history)

	pattern := svc.Get("ING")
	s.Require().NotNil(pattern)
	s.InDelta(2.0/3.0, pattern.HourlySuccessRate[10], 0.001)
	s.InDelta(1.0, pattern.HourlySuccessRate[14], 0.001)
	s.Equal(6, pattern.TotalTransactions)
}

func (s *PatternSuite) TestLearn_DetectsSingleBadHourAsWindow() {
	svc := svcPatterns.New()

	var history []domain.HistoricalTransaction
	// Hour 2: 0% success (5 failures) → becomes a maintenance window.
	for i := 0; i < 5; i++ {
		history = append(history, txAt("PKO_BP", 2, false))
	}
	// Hour 10: healthy (5 successes) → no window.
	for i := 0; i < 5; i++ {
		history = append(history, txAt("PKO_BP", 10, true))
	}

	svc.Learn(history)
	pattern := svc.Get("PKO_BP")
	s.Require().NotNil(pattern)
	s.Len(pattern.MaintenanceWindows, 1)
	win := pattern.MaintenanceWindows[0]
	s.Equal(2, win.StartHourUTC)
	s.Equal(3, win.EndHourUTC)
}

func (s *PatternSuite) TestLearn_MergesConsecutiveBadHours() {
	svc := svcPatterns.New()

	// Hours 2 and 3 are both 0% success — must be merged into a single 2-hour window.
	var history []domain.HistoricalTransaction
	for i := 0; i < 5; i++ {
		history = append(history, txAt("MBANK", 2, false))
		history = append(history, txAt("MBANK", 3, false))
	}
	for i := 0; i < 5; i++ {
		history = append(history, txAt("MBANK", 10, true))
	}

	svc.Learn(history)
	pattern := svc.Get("MBANK")
	s.Require().NotNil(pattern)
	s.Len(pattern.MaintenanceWindows, 1)
	win := pattern.MaintenanceWindows[0]
	s.Equal(2, win.StartHourUTC)
	s.Equal(4, win.EndHourUTC) // consecutive hours merged into one span
}

func (s *PatternSuite) TestLearn_SkipsHoursWithInsufficientSamples() {
	svc := svcPatterns.New()
	// Only 2 samples — below the minimum of 3. Must not generate a maintenance window.
	history := []domain.HistoricalTransaction{
		txAt("EDGE_BANK", 1, false),
		txAt("EDGE_BANK", 1, false),
	}
	svc.Learn(history)

	pattern := svc.Get("EDGE_BANK")
	s.Require().NotNil(pattern)
	s.Empty(pattern.MaintenanceWindows)
}

func (s *PatternSuite) TestLearn_MultipleIssuers_IndependentPatterns() {
	svc := svcPatterns.New()
	var history []domain.HistoricalTransaction
	for i := 0; i < 5; i++ {
		history = append(history, txAt("BANK_A", 3, false))
		history = append(history, txAt("BANK_B", 5, false))
	}
	svc.Learn(history)

	all := svc.GetAll()
	s.Len(all, 2)
	s.Require().NotNil(all["BANK_A"])
	s.Require().NotNil(all["BANK_B"])
	s.Equal(3, all["BANK_A"].MaintenanceWindows[0].StartHourUTC)
	s.Equal(5, all["BANK_B"].MaintenanceWindows[0].StartHourUTC)
}

func (s *PatternSuite) TestGet_UnknownIssuer_ReturnsNil() {
	svc := svcPatterns.New()
	s.Nil(svc.Get("TOTALLY_UNKNOWN"))
}

func (s *PatternSuite) TestGetAll_ReturnsCopyNotInternalReference() {
	svc := svcPatterns.New()
	svc.Learn([]domain.HistoricalTransaction{txAt("SOLO", 10, true)})

	all := svc.GetAll()
	s.Len(all, 1)
	// Deleting from the returned map must not affect the service's internal state.
	delete(all, "SOLO")
	s.Len(svc.GetAll(), 1)
}
