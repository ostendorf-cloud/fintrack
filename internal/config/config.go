// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package config loads the environment once at startup and validates it
// fully before anything listens.
//
// A secret comes from its own variable or from the file named by the same
// name with a _FILE suffix, never both. That is govue's envconf contract.
package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"time"

	"github.com/ostendorf-cloud/govue/clientip"
	"github.com/ostendorf-cloud/govue/envconf"
	"github.com/ostendorf-cloud/govue/logging"
	"github.com/ostendorf-cloud/govue/session"
)

// Config is every setting the service reads from the environment.
type Config struct {
	ListenAddr string
	// AdminListenAddr carries /healthz, /readyz and /metrics. They are
	// served there and nowhere on ListenAddr.
	AdminListenAddr string
	LogLevel        slog.Level

	// DatabaseURL holds no credentials. User and password are set apart so
	// no error path can echo the password.
	DatabaseURL      string
	DatabaseUser     string
	DatabasePassword string

	// CSRFKey derives the CSRF token from a session id.
	CSRFKey []byte

	// SessionAllowPlainHTTP drops the Secure cookie attribute for a local
	// run over plain HTTP. A real deployment leaves it false.
	SessionAllowPlainHTTP bool

	// AllowedOrigins lists origins that may call the API from a browser,
	// for a frontend served from another origin. Empty means same origin.
	AllowedOrigins []string
	TrustedProxies []netip.Prefix

	// RateLimitBurst and RateLimitPer are the general per client bucket.
	RateLimitBurst int
	RateLimitPer   time.Duration
	// LoginBurst and LoginPer are the stricter bucket of the login route.
	LoginBurst int
	LoginPer   time.Duration
}

// Load reads every setting through getenv and returns every problem at once.
// A nil getenv reads the process environment.
func Load(getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}

	l := envconf.New(getenv)

	var problems []error

	cfg := Config{
		ListenAddr:      l.String("LISTEN_ADDR", ":8080"),
		AdminListenAddr: l.String("ADMIN_LISTEN_ADDR", ":8081"),
	}

	level, err := logging.Level(l.String("LOG_LEVEL", "info"))
	if err != nil {
		problems = append(problems, fmt.Errorf("LOG_LEVEL: %w", err))
	}

	cfg.LogLevel = level

	cfg.DatabaseURL = l.Required("DATABASE_URL")
	cfg.DatabaseUser = l.Required("DATABASE_USER")
	cfg.DatabasePassword = l.RequiredSecretOrFile("DATABASE_PASSWORD")

	key, err := decodeHexKey("CSRF_KEY", l.SecretOrFile("CSRF_KEY"))
	if err != nil {
		problems = append(problems, err)
	}

	cfg.CSRFKey = key

	cfg.SessionAllowPlainHTTP = l.Bool("SESSION_ALLOW_PLAIN_HTTP", false)
	cfg.AllowedOrigins = l.List("ALLOWED_ORIGINS")

	proxies, err := clientip.ParseCIDRs(l.String("TRUSTED_PROXIES", ""))
	if err != nil {
		problems = append(problems, fmt.Errorf("TRUSTED_PROXIES: %w", err))
	}

	cfg.TrustedProxies = proxies

	cfg.RateLimitBurst = l.Int("RATE_LIMIT_BURST", 60, 1, 100_000)
	cfg.RateLimitPer = l.Duration("RATE_LIMIT_PER", time.Minute, time.Second, time.Hour)
	cfg.LoginBurst = l.Int("LOGIN_RATE_BURST", 5, 1, 1000)
	cfg.LoginPer = l.Duration("LOGIN_RATE_PER", time.Minute, time.Second, time.Hour)

	if err := errors.Join(append(problems, l.Err())...); err != nil {
		return Config{}, fmt.Errorf("config: load: %w", err)
	}

	return cfg, nil
}

// Database is the part of the configuration a command needs that only talks
// to the database.
type Database struct {
	URL      string
	User     string
	Password string
}

// LoadDatabase reads the database settings alone, so a command such as
// `operator create` needs no session or CSRF key.
func LoadDatabase(getenv func(string) string) (Database, error) {
	if getenv == nil {
		getenv = os.Getenv
	}

	l := envconf.New(getenv)

	db := Database{
		URL:      l.Required("DATABASE_URL"),
		User:     l.Required("DATABASE_USER"),
		Password: l.RequiredSecretOrFile("DATABASE_PASSWORD"),
	}

	if err := l.Err(); err != nil {
		return Database{}, fmt.Errorf("config: load database: %w", err)
	}

	return db, nil
}

// OperatorPassword reads OPERATOR_PASSWORD or the file named by
// OPERATOR_PASSWORD_FILE. A flag never carries it, so it stays out of the
// process list and the shell history.
func OperatorPassword(getenv func(string) string) (string, error) {
	if getenv == nil {
		getenv = os.Getenv
	}

	l := envconf.New(getenv)

	password := l.RequiredSecretOrFile("OPERATOR_PASSWORD")

	if err := l.Err(); err != nil {
		return "", fmt.Errorf("config: load operator password: %w", err)
	}

	return password, nil
}

// decodeHexKey decodes a generated key. An empty value fails the length
// check with a message that names the variable, so no separate required
// check is needed.
func decodeHexKey(name, raw string) ([]byte, error) {
	key, err := hex.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: must be hex encoded", name)
	}

	if len(key) < session.MinKeyBytes {
		return nil, fmt.Errorf("%s: decodes to %d bytes, at least %d are required", name, len(key), session.MinKeyBytes)
	}

	return key, nil
}
