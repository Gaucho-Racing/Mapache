package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/gaucho-racing/mapache/signals/api"
	"github.com/gaucho-racing/mapache/signals/config"
	"github.com/gaucho-racing/mapache/signals/database"
)

func main() {
	config.Verify()
	config.PrintStartupBanner()
	database.Init()
	database.InitClickHouse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := api.Run(ctx); err != nil {
		slog.Error("failed to start server", "error", err)
		os.Exit(1)
	}
}
