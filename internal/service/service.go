package service

import "github.com/Fteeliy/smart-retry-engine/internal/domain"

type RetryService interface {
	BuildPlan(fa domain.FailedAuthorization) domain.RetryPlan
}

type SimulatorService interface {
	Simulate(req domain.SimulateRequest) domain.SimResult
}

type PatternService interface {
	Learn(history []domain.HistoricalTransaction)
	Get(issuerID string) *domain.IssuerPattern
	GetAll() map[string]*domain.IssuerPattern
}

type AbandonmentService interface {
	Check(req domain.AbandonmentCheckRequest) domain.AbandonmentResult
}
