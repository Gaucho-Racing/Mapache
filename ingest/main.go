package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gaucho-racing/mapache/ingest/api"
	"github.com/gaucho-racing/mapache/ingest/config"
	"github.com/gaucho-racing/mapache/ingest/database"
	"github.com/gaucho-racing/mapache/ingest/mqtt"
)

func main() {
	config.Verify()
	config.PrintStartupBanner()
	database.Init()
	database.InitValkey()
	resolver, limiter := api.Init()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var consumer *mqtt.Consumer
	if config.MQTTURL != "" {
		var err error
		if consumer, err = mqtt.Start(resolver, limiter); err != nil {
			slog.Error("failed to start mqtt consumer", "error", err)
			os.Exit(1)
		}
	}
	go api.Run()

	<-ctx.Done()
	slog.Info("shutting down")
	if consumer != nil {
		shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		consumer.Shutdown(shutdown)
	}
}
