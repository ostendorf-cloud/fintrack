// SPDX-License-Identifier: Elastic-2.0

// Command cashflut is the API server: `serve`, `migrate`, `healthcheck` and `version`.
package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"go.opentelemetry.io/otel"

	"github.com/ostendorf-cloud/cashflut/internal/account"
	"github.com/ostendorf-cloud/cashflut/internal/ai"
	"github.com/ostendorf-cloud/cashflut/internal/auth"
	"github.com/ostendorf-cloud/cashflut/internal/bank/enablebanking"
	"github.com/ostendorf-cloud/cashflut/internal/budget"
	"github.com/ostendorf-cloud/cashflut/internal/category"
	"github.com/ostendorf-cloud/cashflut/internal/config"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
	"github.com/ostendorf-cloud/cashflut/internal/contract"
	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/dbwait"
	"github.com/ostendorf-cloud/cashflut/internal/events"
	"github.com/ostendorf-cloud/cashflut/internal/export"
	"github.com/ostendorf-cloud/cashflut/internal/forecast"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/household"
	"github.com/ostendorf-cloud/cashflut/internal/httpserver"
	"github.com/ostendorf-cloud/cashflut/internal/metrics"
	"github.com/ostendorf-cloud/cashflut/internal/project"
	"github.com/ostendorf-cloud/cashflut/internal/push"
	"github.com/ostendorf-cloud/cashflut/internal/question"
	"github.com/ostendorf-cloud/cashflut/internal/seal"
	"github.com/ostendorf-cloud/cashflut/internal/statement"
	"github.com/ostendorf-cloud/cashflut/internal/statistics"
	"github.com/ostendorf-cloud/cashflut/internal/suggestion"
	"github.com/ostendorf-cloud/cashflut/internal/telemetry"
	"github.com/ostendorf-cloud/cashflut/internal/worker"
)

// Set by the linker: -X main.version=... -X main.revision=...
var (
	version  = "dev"
	revision = "unknown"
)

const (
	program = "cashflut"
	usage   = "usage: " + program + " <serve|migrate|healthcheck|version|--version>"
)

// versionLine is what `version` and `--version` print.
func versionLine() string { return fmt.Sprintf("%s %s (%s)", program, version, revision) }

// say prints one line. A failed write to the terminal has nowhere to go.
func say(w io.Writer, line string) { _, _ = fmt.Fprintln(w, line) }

func main() {
	os.Exit(run(os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr))
}

func run(args []string, getenv config.Getenv, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		say(stderr, usage)
		return 2
	}
	command := args[0]
	if command == "--version" {
		command = "version"
	}
	switch command {
	case "serve", "migrate", "healthcheck", "version":
	default:
		say(stderr, usage)
		return 2
	}
	if command == "version" {
		say(stdout, versionLine())
		return 0
	}

	// The first signal starts a clean shutdown. After it the default action is back, so a second
	// signal ends the process at once.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	go func() {
		<-ctx.Done()
		stop()
	}()

	logger := slog.New(slog.NewJSONHandler(stdout, nil))
	if err := execute(ctx, command, getenv, stdout); err != nil {
		logger.ErrorContext(ctx, "command failed", "command", command, "error", err)
		return 1
	}
	return 0
}

// flushTimeout is how long the last export over OTLP may take. It fits into the time a pod has
// left after the drain delay and the shutdown of the server.
const flushTimeout = 3 * time.Second

// healthcheckWait is how long `healthcheck` tries again, from CASHFLUT_HEALTHCHECK_WAIT, for example
// 15s. A missing or invalid value means no wait.
func healthcheckWait(getenv config.Getenv) time.Duration {
	value, _ := getenv(config.Prefix + "HEALTHCHECK_WAIT")
	wait, err := time.ParseDuration(value)
	if err != nil || wait < 0 {
		return 0
	}
	return wait
}

func execute(ctx context.Context, command string, getenv config.Getenv, stdout io.Writer) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	if command == "healthcheck" {
		return httpserver.HealthcheckWithin(ctx, cfg.ListenAddr, healthcheckWait(getenv))
	}

	logger := slog.New(telemetry.NewLogHandler(slog.NewJSONHandler(stdout, &slog.HandlerOptions{Level: cfg.LogLevel})))
	if command == "migrate" {
		database, err := config.LoadDatabase(getenv)
		if err != nil {
			return err
		}
		return db.Migrate(ctx, database.URL.Reveal(), logger, db.WithWait(dbwait.Default(database.Wait, logger)))
	}
	service, err := config.LoadService(getenv)
	if err != nil {
		return err
	}
	logger.InfoContext(ctx, "starting", "version", version, "revision", revision)
	return serve(ctx, logger, getenv, cfg, service)
}

// flush sends the last telemetry. A failure does not change how the process ends.
func flush(ctx context.Context, logger *slog.Logger, shutdown func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), flushTimeout)
	defer cancel()
	if err := shutdown(ctx); err != nil {
		logger.WarnContext(ctx, "telemetry flush failed", "error", err)
	}
}

func serve(ctx context.Context, logger *slog.Logger, getenv config.Getenv, cfg config.Config, service config.Service) error {
	// Without a handler a failed export is plain text on stderr.
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		logger.WarnContext(ctx, "telemetry failed", "error", err)
	}))
	tel, err := telemetry.Setup(ctx, getenv, program)
	if err != nil {
		return err
	}
	defer flush(ctx, logger, tel.Shutdown)
	counters, err := metrics.New(tel.MeterProvider)
	if err != nil {
		return err
	}

	wait := dbwait.Default(service.Database.Wait, logger)
	pool, err := db.Connect(ctx, service.Database.URL.Reveal(), db.WithWait(wait))
	if err != nil {
		return err
	}
	defer pool.Close()
	// Row-level security is worth nothing for a role that bypasses it.
	if err := db.CheckRole(ctx, pool); err != nil {
		return err
	}
	cipher, err := seal.New(service.EncryptionKey)
	if err != nil {
		return err
	}

	signIn := auth.New(auth.Options{
		Pool: pool, Issuer: service.OIDCIssuer, ClientID: service.OIDCClientID, ClientSecret: service.OIDCClientSecret,
		AllowedEmails: service.AllowedEmails, PublicURL: service.PublicURL, InsecureCookies: service.InsecureCookies,
		SessionTTL: service.SessionTTL,
	})
	bus := events.NewBus(pool, logger)
	connections := connection.New(connection.Options{
		Pool: pool, Cipher: cipher, Provider: enablebanking.New(service.EnableBankingURL, nil),
		PublicURL: service.PublicURL, Logger: logger, Allowed: signIn.Allowed,
	})
	syncs := worker.New(worker.Options{Pool: pool, Cipher: cipher, Connections: connections, Metrics: counters, Logger: logger})

	notifications := push.New(push.Options{
		Pool: pool, PublicKey: service.VAPID.PublicKey, PrivateKey: service.VAPID.PrivateKey, Subject: service.VAPID.Subject,
		Allowed: signIn.Allowed, Logger: logger,
	})

	var model ai.Provider
	if service.AI.Enabled() {
		model = ai.NewOpenAI(service.AI.URL, service.AI.Token)
	}
	suggestions := suggestion.New(suggestion.Options{
		Pool: pool, Provider: model, Model: service.AI.Model, DailyTokens: service.AI.DailyTokens,
		Allowed: signIn.Allowed, Metrics: counters, Logger: logger,
	})

	contracts, figures := contract.New(pool, nil), statistics.New(pool, nil)
	questions := question.New(question.Options{
		Pool: pool, Provider: model, Model: service.AI.Model, DailyTokens: service.AI.DailyTokens,
		Statistics: figures, Contracts: contracts, Metrics: counters, Logger: logger,
	})

	lifecycle := httpserver.NewLifecycle()
	handler := httpserver.New(httpserver.Options{
		Logger: logger, MeterProvider: tel.MeterProvider, Lifecycle: lifecycle, Pool: pool, Auth: signIn,
		Households: household.New(pool, nil), Accounts: account.New(pool, cipher, nil), Connections: connections, Categories: category.New(pool), Contracts: contracts, Budgets: budget.New(pool, nil), Goals: goal.New(pool, nil), Projects: project.New(pool), Forecasts: forecast.New(pool, contracts, nil), Statistics: figures, Events: bus,
		Statements: statement.New(pool, cipher), Exports: export.New(pool), Push: notifications, Suggestions: suggestions, Questions: questions,
		AppURL: service.AppURL, AllowedHosts: service.AllowedHosts, TrustedProxyHeader: service.TrustedProxyHeader,
	})

	api, err := httpserver.Listen(ctx, httpserver.NewServer(cfg.ListenAddr, handler))
	if err != nil {
		return err
	}
	metricsServer, err := httpserver.Listen(ctx, httpserver.NewMetricsServer(cfg.MetricsAddr, tel.MetricsHandler))
	if err != nil {
		_ = api.Listener.Close()
		return err
	}

	background, stop := context.WithCancel(ctx)
	var jobs sync.WaitGroup
	jobs.Go(func() { bus.Run(background) })
	jobs.Go(func() { syncs.Run(background) })
	jobs.Go(func() { notifications.Run(background) })
	jobs.Go(func() { suggestions.Run(background) })
	jobs.Go(func() { questions.Run(background) })
	// The jobs end before the pool closes.
	defer jobs.Wait()
	defer stop()

	return httpserver.Run(ctx, logger, cfg.ShutdownTimeout, cfg.ShutdownDrainDelay, lifecycle, api, metricsServer)
}
