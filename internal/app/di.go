package app

import (
	"context"

	apiV1 "github.com/Fteeliy/smart-retry-engine/internal/api/v1"
	"github.com/Fteeliy/smart-retry-engine/internal/config"
	"github.com/Fteeliy/smart-retry-engine/internal/service"
	svcAbandonment "github.com/Fteeliy/smart-retry-engine/internal/service/abandonment"
	svcPatterns "github.com/Fteeliy/smart-retry-engine/internal/service/patterns"
	svcRetry "github.com/Fteeliy/smart-retry-engine/internal/service/retry"
	svcSimulator "github.com/Fteeliy/smart-retry-engine/internal/service/simulator"
)

type di struct {
	cfg             config.Config
	patternSvc      service.PatternService
	retrySvc        service.RetryService
	simulatorSvc    service.SimulatorService
	abandonmentSvc  service.AbandonmentService
	handler         *apiV1.Handler
}

func newDI(cfg config.Config) *di {
	return &di{cfg: cfg}
}

func (d *di) PatternService(_ context.Context) service.PatternService {
	if d.patternSvc == nil {
		d.patternSvc = svcPatterns.New()
	}
	return d.patternSvc
}

func (d *di) RetryService(ctx context.Context) service.RetryService {
	if d.retrySvc == nil {
		d.retrySvc = svcRetry.New(d.PatternService(ctx))
	}
	return d.retrySvc
}

func (d *di) SimulatorService(_ context.Context) service.SimulatorService {
	if d.simulatorSvc == nil {
		d.simulatorSvc = svcSimulator.New()
	}
	return d.simulatorSvc
}

func (d *di) AbandonmentService(_ context.Context) service.AbandonmentService {
	if d.abandonmentSvc == nil {
		d.abandonmentSvc = svcAbandonment.New()
	}
	return d.abandonmentSvc
}

func (d *di) Handler(ctx context.Context) *apiV1.Handler {
	if d.handler == nil {
		d.handler = apiV1.NewHandler(
			d.RetryService(ctx),
			d.SimulatorService(ctx),
			d.PatternService(ctx),
			d.AbandonmentService(ctx),
		)
	}
	return d.handler
}
