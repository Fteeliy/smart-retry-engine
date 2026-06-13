package main

import (
	"context"
	"os/signal"
	"syscall"

	"github.com/Fteeliy/smart-retry-engine/internal/app"
	"github.com/Fteeliy/smart-retry-engine/internal/config"
	"github.com/Fteeliy/smart-retry-engine/pkg/closer"
	"github.com/Fteeliy/smart-retry-engine/pkg/logger"
)

func main() {
	cfg := config.Load()

	logger.Init(cfg.Log().Level(), formatStr(cfg.Log().JSON()))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	a, err := app.New(ctx, cfg)
	if err != nil {
		logger.Error(ctx, "failed to initialize application", "error", err)
		return
	}

	if err := a.Run(ctx); err != nil {
		logger.Error(ctx, "server error", "error", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server().ShutdownTimeout())
	defer cancel()

	if err := closer.CloseAll(shutdownCtx); err != nil {
		logger.Error(shutdownCtx, "graceful shutdown error", "error", err)
		return
	}

	logger.Info(shutdownCtx, "server stopped gracefully")
}

func formatStr(json bool) string {
	if json {
		return "json"
	}
	return "text"
}
