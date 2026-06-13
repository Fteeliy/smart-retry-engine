package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	apiV1 "github.com/Fteeliy/smart-retry-engine/internal/api/v1"
	"github.com/Fteeliy/smart-retry-engine/internal/config"
	"github.com/Fteeliy/smart-retry-engine/pkg/closer"
	"github.com/Fteeliy/smart-retry-engine/pkg/logger"
)

type App struct {
	di     *di
	server *http.Server
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	a := &App{di: newDI(cfg)}
	if err := a.initHTTPServer(ctx, cfg); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *App) initHTTPServer(ctx context.Context, cfg config.Config) error {
	router := apiV1.NewRouter(a.di.Handler(ctx))

	a.server = &http.Server{
		Addr:              cfg.Server().Address(),
		Handler:           router,
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       cfg.Server().ReadTimeout(),
		WriteTimeout:      cfg.Server().WriteTimeout(),
	}

	closer.AddNamed("http-server", func(ctx context.Context) error {
		return a.server.Shutdown(ctx)
	})

	return nil
}

// Run starts the HTTP server and blocks until ctx is cancelled or a fatal server
// error occurs. Returns a non-nil error only on unexpected ListenAndServe failure.
func (a *App) Run(ctx context.Context) error {
	errCh := make(chan error, 1)

	go func() {
		logger.Info(ctx, "server started", "addr", a.server.Addr)
		if err := a.server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		logger.Info(ctx, "shutdown signal received")
		return nil
	case err := <-errCh:
		return err
	}
}
