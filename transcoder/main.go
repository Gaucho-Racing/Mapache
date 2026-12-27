package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/gaucho-racing/mapache/pkg/jobs/queue"
	"github.com/gaucho-racing/mapache/transcoder/api"
	"github.com/gaucho-racing/mapache/transcoder/config"
	"github.com/gaucho-racing/mapache/transcoder/database"
	"github.com/gaucho-racing/mapache/transcoder/service"
	"github.com/gaucho-racing/mapache/transcoder/storage"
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

	setup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	store, err := storage.New(setup, storage.Config{
		Bucket:          config.S3Bucket,
		Region:          config.S3Region,
		Endpoint:        config.S3Endpoint,
		AccessKeyID:     config.S3AccessKeyID,
		SecretAccessKey: config.S3SecretAccessKey,
	})
	cancel()
	if err != nil {
		slog.Error("failed to configure storage", "error", err)
		os.Exit(1)
	}

	client, err := queue.NewClient(queue.Config{
		Brokers:  strings.Split(config.KafkaBrokers, ","),
		Username: config.KafkaUsername,
		Password: config.KafkaPassword,
		Service:  "transcoder",
	})
	if err != nil {
		slog.Error("failed to start jobs client", "error", err)
		os.Exit(1)
	}
	defer client.Close()
	deps := service.Deps{DB: database.DB, Store: store, Jobs: client, WorkDir: config.WorkDir, Threads: config.Threads,
		VAAPIDevice: config.VAAPIDevice}
	worker := queue.NewWorker(client, sqlDB)
	worker.Concurrency = config.Concurrency
	worker.Batch = config.Concurrency
	worker.Handle(jobs.TranscodeSegment, deps.Transcode)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var wg sync.WaitGroup
	wg.Go(func() {
		if err := worker.Run(ctx); err != nil {
			slog.Error("jobs worker stopped", "error", err)
			stop()
		}
	})
	wg.Go(func() { deps.Feed(ctx, config.PollInterval, config.MaxQueued, config.RequeueAfter) })
	if err := api.Run(ctx); err != nil {
		slog.Error("failed to start server", "error", err)
		stop()
	}
	wg.Wait()
}
