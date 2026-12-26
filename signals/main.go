package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/gaucho-racing/mapache/pkg/jobs/queue"
	"github.com/gaucho-racing/mapache/signals/api"
	"github.com/gaucho-racing/mapache/signals/config"
	"github.com/gaucho-racing/mapache/signals/database"
)

func main() {
	config.Verify()
	config.PrintStartupBanner()
	database.Init()
	database.InitClickHouse()

	jobsClient, err := queue.NewClient(queue.Config{
		Brokers:  strings.Split(config.KafkaBrokers, ","),
		Username: config.KafkaUsername,
		Password: config.KafkaPassword,
		Service:  "signals",
	})
	if err != nil {
		slog.Error("failed to start jobs client", "error", err)
		os.Exit(1)
	}
	defer jobsClient.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := api.Run(ctx, jobsClient); err != nil {
		slog.Error("failed to start server", "error", err)
		os.Exit(1)
	}
}
