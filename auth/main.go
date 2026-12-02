package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gaucho-racing/mapache/auth/api"
	"github.com/gaucho-racing/mapache/auth/config"
	"github.com/gaucho-racing/mapache/auth/service"
	"github.com/gaucho-racing/mapache/auth/token"
	"github.com/gaucho-racing/mapache/pkg/logger"
	"golang.org/x/term"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// schemaVersion is the Postgres migration this build needs; /readyz fails
// until the migrator has applied it.
const schemaVersion = 2

const accessTTL = 15 * time.Minute

const usage = `usage: auth [command]

commands:
  serve        run the HTTP server (default)
  create-user  -email <email> -name <name>
               create a password user; the password is read from stdin

environment:
  DATABASE_URL        postgres connection string (required)
  AUTH_SIGNING_KEY    base64 Ed25519 seed, e.g. openssl rand -base64 32
                      (required when ENV=PROD; random per process otherwise)
  PORT                listen port (default 8080)
  TRUSTED_PROXY_HOPS  reverse proxies in front of the service (default 0)
  ENV                 set to PROD for JSON logs
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	args := os.Args[1:]
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}

	var err error
	switch cmd {
	case "serve":
		err = serve(ctx)
	case "create-user":
		err = createUser(ctx, args, os.Stdin, os.Stdout)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "auth:", err)
		os.Exit(1)
	}
}

func setup() (config.Config, *slog.Logger, *gorm.DB, *service.Service, error) {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return cfg, nil, nil, nil, err
	}
	log := logger.New("auth", cfg.Production)
	db, err := gorm.Open(postgres.Open(cfg.DatabaseURL), &gorm.Config{
		Logger:         gormlogger.Discard,
		TranslateError: true,
	})
	if err != nil {
		return cfg, nil, nil, nil, fmt.Errorf("open postgres: %w", err)
	}
	svc, err := service.New(db, token.NewSigner(cfg.SigningKey, accessTTL), log)
	if err != nil {
		return cfg, nil, nil, nil, err
	}
	return cfg, log, db, svc, nil
}

func serve(ctx context.Context) error {
	cfg, log, db, svc, err := setup()
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return fmt.Errorf("get sql handle: %w", err)
	}
	defer sqlDB.Close()

	if cfg.EphemeralKey {
		log.Warn("AUTH_SIGNING_KEY not set; using a random signing key, so access tokens won't survive a restart")
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           api.New(svc, sqlDB, log, cfg.TrustedProxyHops, schemaVersion).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func createUser(ctx context.Context, args []string, stdin *os.File, out io.Writer) error {
	fs := flag.NewFlagSet("create-user", flag.ContinueOnError)
	email := fs.String("email", "", "email address")
	name := fs.String("name", "", "display name")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *email == "" || *name == "" {
		return errors.New("create-user: -email and -name are required")
	}

	pw, err := readPassword(stdin, out)
	if err != nil {
		return err
	}

	_, _, db, svc, err := setup()
	if err != nil {
		return err
	}
	if sqlDB, err := db.DB(); err == nil {
		defer sqlDB.Close()
	}

	user, err := svc.CreateUser(ctx, *email, *name, pw)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "created user %s (%s)\n", user.ID, user.Email)
	return nil
}

func readPassword(stdin *os.File, out io.Writer) (string, error) {
	fd := int(stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read password: %w", err)
		}
		return strings.TrimRight(line, "\r\n"), nil
	}

	fmt.Fprint(out, "Password: ")
	first, err := term.ReadPassword(fd)
	fmt.Fprintln(out)
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	fmt.Fprint(out, "Confirm password: ")
	second, err := term.ReadPassword(fd)
	fmt.Fprintln(out)
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	if string(first) != string(second) {
		return "", errors.New("passwords do not match")
	}
	return string(first), nil
}
