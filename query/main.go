package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/gaucho-racing/mapache/query/api"
	"github.com/gaucho-racing/mapache/query/config"
	"github.com/gaucho-racing/mapache/query/database"
	"github.com/gaucho-racing/mapache/query/service"
)

func main() {
	config.Verify()
	config.PrintStartupBanner()
	database.InitClickHouse()
	database.InitValkey()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := api.Run(ctx, service.NewHub(database.Valkey)); err != nil {
		slog.Error("failed to start server", "error", err)
		os.Exit(1)
	}
}
