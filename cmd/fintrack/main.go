// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Command fintrack runs the finance tracker service and its operator
// subcommands.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ostendorf-cloud/govue/account"
	"github.com/ostendorf-cloud/govue/health"
	"github.com/ostendorf-cloud/govue/httpserver"
	"github.com/ostendorf-cloud/govue/logging"
	"github.com/ostendorf-cloud/govue/session"

	"github.com/ostendorf-cloud/fintrack/internal/config"
	"github.com/ostendorf-cloud/fintrack/internal/httpapi"
	"github.com/ostendorf-cloud/fintrack/internal/storage/postgres"
	ledgersync "github.com/ostendorf-cloud/fintrack/internal/sync"
)

// maxSessions bounds the in memory session store. The app runs for one
// operator, so a handful of devices is the real load.
const maxSessions = 100

// syncDrain is how long shutdown waits for a running sync.
const syncDrain = 20 * time.Second

const usage = `usage:
  fintrack                  run the service
  fintrack operator create  create the operator (flags --email, --tenant-name)
`

func main() {
	os.Exit(exitWith(dispatch(os.Args[1:], os.Stdout, run)))
}

// exitWith prints the error and returns the process exit code.
func exitWith(err error) int {
	if err == nil {
		return 0
	}

	fmt.Fprintln(os.Stderr, err)

	return 1
}

// dispatch picks the command. serve runs when no subcommand is given.
func dispatch(args []string, stdout io.Writer, serve func() error) error {
	if len(args) == 0 {
		return serve()
	}

	switch {
	case len(args) >= 2 && args[0] == "operator" && args[1] == "create":
		return operatorCreate(args[2:], os.Getenv, stdout)
	case args[0] == "-h" || args[0] == "--help" || args[0] == "help":
		_, err := io.WriteString(stdout, usage)

		return err
	default:
		return fmt.Errorf("fintrack: unknown command %q\n%s", args[0], usage)
	}
}

func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	logger := logging.New(os.Stdout, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL, cfg.DatabaseUser, cfg.DatabasePassword)
	if err != nil {
		return fmt.Errorf("fintrack: open database: %w", err)
	}
	defer pool.Close()

	store := postgres.NewStore(pool)

	// The sessions live in memory. A restart logs the operator out, which is
	// acceptable for one operator and keeps the session out of the database.
	sessions, err := session.New(session.Config{
		Store:          session.NewMemoryStore(nil, maxSessions),
		AllowPlainHTTP: cfg.SessionAllowPlainHTTP,
	})
	if err != nil {
		return fmt.Errorf("fintrack: build session manager: %w", err)
	}

	hasher, err := account.NewHasher(account.HasherConfig{})
	if err != nil {
		return fmt.Errorf("fintrack: build password hasher: %w", err)
	}

	healthRegistry := health.New()
	healthRegistry.Add("database", 0, store.Ping)

	factory := ledgersync.MockFactory(time.Now)

	var (
		bank       httpapi.EnableBankingClient
		sessionKey []byte
	)

	if cfg.EnableBanking.Enabled {
		client, err := newEnableBankingClient(cfg.EnableBanking)
		if err != nil {
			return fmt.Errorf("fintrack: enable banking: %w", err)
		}

		bank, sessionKey = client, cfg.EnableBanking.SessionKey
		factory = ledgersync.EnableBankingFactory(client, sessionKey, time.Now)
	}

	syncer := ledgersync.New(store, factory, logger, time.Now)

	handlers, err := httpapi.NewHandler(httpapi.Deps{
		EnableBanking:  bank,
		SessionKey:     sessionKey,
		CallbackURL:    cfg.EnableBanking.CallbackURL,
		Logger:         logger,
		Store:          store,
		Sessions:       sessions,
		Hasher:         hasher,
		Health:         healthRegistry,
		Sync:           syncer,
		CSRFKey:        cfg.CSRFKey,
		AllowedOrigins: cfg.AllowedOrigins,
		TrustedProxies: cfg.TrustedProxies,
		AllowPlainHTTP: cfg.SessionAllowPlainHTTP,
		RateLimitBurst: cfg.RateLimitBurst,
		RateLimitPer:   cfg.RateLimitPer,
		LoginBurst:     cfg.LoginBurst,
		LoginPer:       cfg.LoginPer,
	})
	if err != nil {
		return fmt.Errorf("fintrack: build http handler: %w", err)
	}

	err = httpserver.RunMetrics(ctx, httpserver.Config{
		Addr:    cfg.ListenAddr,
		Handler: handlers.Public,
		Logger:  logger,
		// Failing readiness first lets a load balancer stop sending traffic
		// before either listener stops accepting connections.
		BeforeShutdown: healthRegistry.Drain,
	}, httpserver.MetricsConfig{
		Addr:    cfg.AdminListenAddr,
		Handler: handlers.Admin,
	})
	// A sync that runs at shutdown gets a moment to finish its page.
	drain, cancel := context.WithTimeout(context.Background(), syncDrain)
	defer cancel()

	if werr := syncer.Wait(drain); werr != nil {
		logger.Warn("sync runs did not finish before shutdown", "error", werr)
	}

	if err != nil && !errors.Is(err, context.Canceled) {
		return fmt.Errorf("fintrack: serve: %w", err)
	}

	return nil
}
