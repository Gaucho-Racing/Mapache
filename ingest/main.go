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

	"github.com/gaucho-racing/mapache/ingest/api"
	"github.com/gaucho-racing/mapache/ingest/config"
	"github.com/gaucho-racing/mapache/ingest/database"
	"github.com/gaucho-racing/mapache/ingest/kafka"
	"github.com/gaucho-racing/mapache/ingest/mqtt"
	"github.com/gaucho-racing/mapache/ingest/service"
	"github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/gaucho-racing/mapache/pkg/jobs/queue"
)

func main() {
	config.Verify()
	config.PrintStartupBanner()
	database.Init()
	database.InitValkey()
	resolver, limiter, recorder, schemas := api.Init()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	liveFeed := service.NewLive(database.Valkey)
	service.SetLive(liveFeed)
	go liveFeed.Run(ctx)

	var consumer *mqtt.Consumer
	if config.MQTTURL != "" {
		var err error
		if consumer, err = mqtt.Start(resolver, limiter, recorder, schemas); err != nil {
			slog.Error("failed to start mqtt consumer", "error", err)
			os.Exit(1)
		}
	}
	var kafkaConsumer *kafka.Consumer
	if config.KafkaBrokers != "" {
		var err error
		if kafkaConsumer, err = kafka.Start(resolver, limiter, recorder, schemas); err != nil {
			slog.Error("failed to start kafka consumer", "error", err)
			os.Exit(1)
		}
	}
	go api.Run(kafkaConsumer)

	var touchesDone chan struct{}
	var t *service.Touches
	if config.KafkaBrokers != "" {
		jobsClient, err := queue.NewClient(queue.Config{
			Brokers:  strings.Split(config.KafkaBrokers, ","),
			Username: config.KafkaUsername,
			Password: config.KafkaPassword,
			Service:  "ingest",
		})
		if err != nil {
			slog.Error("failed to start jobs client", "error", err)
			os.Exit(1)
		}
		defer jobsClient.Close()
		t = service.NewTouches(func(ctx context.Context, p jobs.InferSessionsPayload) error {
			_, err := jobsClient.Enqueue(ctx, jobs.InferSessions, p.VehicleID, p)
			return err
		})
		service.SetTouches(t)
		touchesDone = make(chan struct{})
		go func() {
			defer close(touchesDone)
			t.Run(ctx, config.SessionsFlushInterval)
		}()
	}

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
	if touchesDone != nil {
		<-touchesDone
		t.Flush(shutdown)
	}
}
