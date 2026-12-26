package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/gaucho-racing/mapache/pkg/jobs/queue"
	"github.com/gaucho-racing/mapache/sessions/api"
	"github.com/gaucho-racing/mapache/sessions/config"
	"github.com/gaucho-racing/mapache/sessions/database"
	"github.com/gaucho-racing/mapache/sessions/service"
	"github.com/gaucho-racing/mapache/sessions/signals"
)

func main() {
	config.Verify()
	config.PrintStartupBanner()
	database.Init()
	sqlDB, err := database.DB.DB()
	if err != nil {
		slog.Error("failed to get database handle", "error", err)
		os.Exit(1)
	}

	client, err := queue.NewClient(queue.Config{
		Brokers:  strings.Split(config.KafkaBrokers, ","),
		Username: config.KafkaUsername,
		Password: config.KafkaPassword,
		Service:  "sessions",
	})
	if err != nil {
		slog.Error("failed to start jobs client", "error", err)
		os.Exit(1)
	}
	defer client.Close()
	worker := queue.NewWorker(client, sqlDB)
	deps := service.Deps{DB: database.DB, Signals: signals.NewClient(config.SignalsServiceURL), Jobs: client}
	worker.Handle(jobs.Prune, queue.Prune(sqlDB))
	worker.HandleMerged(jobs.InferSessions, deps.Infer, service.MergeInfer)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var wg sync.WaitGroup
	wg.Go(func() {
		if err := worker.Run(ctx); err != nil {
			slog.Error("jobs worker stopped", "error", err)
			stop()
		}
	})
	if err := api.Run(ctx, deps); err != nil {
		slog.Error("failed to start server", "error", err)
		stop()
	}
	wg.Wait()
}
