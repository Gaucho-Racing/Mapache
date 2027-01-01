package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/gaucho-racing/mapache/media/api"
	"github.com/gaucho-racing/mapache/media/config"
	"github.com/gaucho-racing/mapache/media/database"
	"github.com/gaucho-racing/mapache/media/service"
	"github.com/gaucho-racing/mapache/media/storage"
)

func main() {
	config.Verify()
	config.PrintStartupBanner()
	database.Init()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store, err := storage.New(ctx, storage.Config{
		Bucket:          config.S3Bucket,
		Region:          config.S3Region,
		Endpoint:        config.S3Endpoint,
		PublicEndpoint:  config.S3PublicEndpoint,
		AccessKeyID:     config.S3AccessKeyID,
		SecretAccessKey: config.S3SecretAccessKey,
	})
	if err != nil {
		slog.Error("failed to configure storage", "error", err)
		os.Exit(1)
	}
	if !config.IsProduction() {
		ensureLocalBucket(store)
	}
	go service.SweepVideos(context.Background(), store)
	api.Run(store)
}

// ensureLocalBucket waits for local storage, which opens its S3 port a few
// seconds after its container starts.
func ensureLocalBucket(store *storage.Store) {
	for attempt := 1; ; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := store.EnsureBucket(ctx)
		cancel()
		if err == nil {
			return
		}
		if attempt == 30 {
			slog.Error("failed to create the local bucket", "bucket", config.S3Bucket, "error", err)
			os.Exit(1)
		}
		slog.Info("local storage is not ready, retrying in 2s...", "error", err)
		time.Sleep(2 * time.Second)
	}
}
