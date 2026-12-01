package main

import (
	"context"
	"flag"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"teamflow/internal/infrastructure/config"
	"teamflow/internal/infrastructure/platform"

	"go.uber.org/zap"
)

func main() {
	path := flag.String("config", "", "YAML config path")
	flag.Parse()
	logger, err := zap.NewProduction()
	if err != nil {
		panic("initialize logger")
	}
	defer func() { _ = logger.Sync() }()
	cfg, err := config.Load(*path)
	if err != nil {
		logger.Fatal("load worker configuration", zap.Error(err))
	}
	if cfg.Messaging.URL == "" {
		logger.Fatal("RABBITMQ_URL is required for the notification worker")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	worker, err := platform.NewWorker(ctx, cfg, logger)
	if err != nil {
		logger.Fatal("initialize worker", zap.Error(err))
	}
	defer worker.Close()
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); worker.Relay(ctx) }()
	go func() { defer wg.Done(); worker.Consume(ctx) }()
	logger.Info("notification worker started")
	<-ctx.Done()
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
		logger.Info("notification worker stopped")
	case <-time.After(5 * time.Second):
		logger.Error("worker shutdown budget exceeded; unconfirmed deliveries will be recovered")
	}
}
