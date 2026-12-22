package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gaucho-racing/mapache/ingest/api"
	"github.com/gaucho-racing/mapache/ingest/config"
	"github.com/gaucho-racing/mapache/ingest/database"
	"github.com/gaucho-racing/mapache/ingest/kafka"
	"github.com/gaucho-racing/mapache/ingest/mqtt"
)

func main() {
	config.Verify()
	config.PrintStartupBanner()
	database.Init()
	database.InitValkey()
	resolver, limiter, recorder := api.Init()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var consumer *mqtt.Consumer
	if config.MQTTURL != "" {
		var err error
		if consumer, err = mqtt.Start(resolver, limiter, recorder); err != nil {
			slog.Error("failed to start mqtt consumer", "error", err)
			os.Exit(1)
		}
	}
	var kafkaConsumer *kafka.Consumer
	if config.KafkaBrokers != "" {
		var err error
		if kafkaConsumer, err = kafka.Start(resolver, limiter, recorder); err != nil {
			slog.Error("failed to start kafka consumer", "error", err)
			os.Exit(1)
		}
	}
	go api.Run(kafkaConsumer)

	<-ctx.Done()
	slog.Info("shutting down")
	shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	if consumer != nil {
		wg.Go(func() { consumer.Shutdown(shutdown) })
	}
	if kafkaConsumer != nil {
		wg.Go(func() { kafkaConsumer.Shutdown(shutdown) })
	}
	wg.Wait()
	recorder.Shutdown(shutdown)
}
