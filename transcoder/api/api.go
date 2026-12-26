package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gaucho-racing/mapache/pkg/buildinfo"
	"github.com/gaucho-racing/mapache/pkg/dbversion"
	"github.com/gaucho-racing/mapache/transcoder/config"
	"github.com/gaucho-racing/mapache/transcoder/database"
)

// Run serves the transcoder's ping, its only route, until ctx is done.
func Run(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("GET /%s/ping", config.Service.PathPrefix()), ping)
	server := &http.Server{Addr: ":" + config.Port, Handler: mux, ReadHeaderTimeout: 30 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			slog.Warn("http shutdown", "error", err)
		}
	}()
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func ping(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	sqlDB, err := database.DB.DB()
	if err == nil {
		err = dbversion.Require(ctx, sqlDB, config.SchemaVersion)
	}
	if err != nil {
		reply(w, http.StatusServiceUnavailable, map[string]any{"message": err.Error()})
		return
	}
	reply(w, http.StatusOK, map[string]any{"message": config.Service.FormattedNameWithVersion() + " is online!", "build": buildinfo.Get()})
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
