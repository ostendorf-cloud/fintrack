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

	"github.com/ostendorf-cloud/enablebanking-go"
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

	// EnableBanking is off, with only the URL settings filled, unless Enable
	// Banking is configured.
	EnableBanking EnableBanking
}

// sessionKeyBytes is the length of the key that encrypts a stored bank
// session id, an AES-256 key.
const sessionKeyBytes = 32

// EnableBanking holds the settings of the Enable Banking provider. It is on
// when any of the application id, the private key or the session key is set.
// Then all three are valid.
//
// The private key and the session key are secrets. String, GoString and
// LogValue redact them, so a log line or a failure message never shows them.
type EnableBanking struct {
	Enabled bool

	// AppID is the application id the API knows the key under.
	AppID string

	// PrivateKeyPEM is the PEM of the RSA application key. Load has checked
	// that the Enable Banking client accepts it.
	PrivateKeyPEM []byte

	// SessionKey encrypts the session id of a bank consent at rest. It is
	// exactly sessionKeyBytes long.
	SessionKey []byte

	// BaseURL overrides the API host. Empty means the client default. It is
	// https, or http for a loopback host.
	BaseURL string

	// CallbackURL is where the bank redirects the operator after the consent,
	// with the query parameters state and code. It is https, or http for a
	// loopback host. The default is the production SPA root. The sandbox
	// application uses a different redirect URL.
	CallbackURL string
}

// defaultCallbackURL is the production SPA root.
const defaultCallbackURL = "https://finance.ostendorf.cloud/"

// String implements fmt.Stringer without any secret.
func (e EnableBanking) String() string {
	return fmt.Sprintf("EnableBanking{enabled=%t base_url=%q callback_url=%q}", e.Enabled, e.BaseURL, e.CallbackURL)
}

// GoString implements fmt.GoStringer without any secret.
func (e EnableBanking) GoString() string { return e.String() }

// LogValue implements slog.LogValuer without any secret.
func (e EnableBanking) LogValue() slog.Value {
	return slog.GroupValue(
		slog.Bool("enabled", e.Enabled),
		slog.String("base_url", e.BaseURL),
		slog.String("callback_url", e.CallbackURL),
	)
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

	eb, ebProblems := loadEnableBanking(l)
	cfg.EnableBanking = eb
	problems = append(problems, ebProblems...)

	if err := errors.Join(append(problems, l.Err())...); err != nil {
		return Config{}, fmt.Errorf("config: load: %w", err)
	}

	return cfg, nil
}

// loadEnableBanking reads the Enable Banking settings. No problem text carries
// a value.
func loadEnableBanking(l *envconf.Loader) (EnableBanking, []error) {
	var problems []error

	appID := l.String("ENABLEBANKING_APP_ID", "")
	privateKey := l.SecretOrFile("ENABLEBANKING_PRIVATE_KEY")
	sessionKey := l.SecretOrFile("ENABLEBANKING_SESSION_KEY")

	var eb EnableBanking

	// The base URL alone does not switch the provider on, but a bad one is a
	// problem whenever it is set.
	if l.String("ENABLEBANKING_BASE_URL", "") != "" {
		if u := l.URL("ENABLEBANKING_BASE_URL", ""); u != nil {
			if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
				problems = append(problems, errors.New("ENABLEBANKING_BASE_URL: http is allowed for a loopback host only (the value is not shown)"))
			} else {
				eb.BaseURL = u.String()
			}
		}
	}

	// The callback URL is read even when Enable Banking is off, so a bad value
	// fails at startup. The default keeps it set.
	if u := l.URL("ENABLEBANKING_CALLBACK_URL", defaultCallbackURL); u != nil {
		if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
			problems = append(problems, errors.New("ENABLEBANKING_CALLBACK_URL: http is allowed for a loopback host only (the value is not shown)"))
		} else {
			// URL drops a trailing slash. The SPA root keeps its slash.
			if u.Path == "" {
				u.Path = "/"
			}

			eb.CallbackURL = u.String()
		}
	}

	if appID == "" && privateKey == "" && sessionKey == "" {
		return eb, problems
	}

	eb.Enabled = true
	eb.AppID = appID

	if appID == "" {
		problems = append(problems, errors.New("ENABLEBANKING_APP_ID: is required when Enable Banking is configured"))
	}

	if privateKey == "" {
		problems = append(problems, errors.New("ENABLEBANKING_PRIVATE_KEY or ENABLEBANKING_PRIVATE_KEY_FILE: is required when Enable Banking is configured"))
	} else if _, err := enablebanking.NewSigner("validate", []byte(privateKey)); err != nil {
		// The signer applies the rules of the client, so a key that passes here
		// is one the client accepts. Its error text is dropped on purpose.
		problems = append(problems, errors.New("ENABLEBANKING_PRIVATE_KEY: must be an RSA private key in PEM form (the value is not shown)"))
	} else {
		eb.PrivateKeyPEM = []byte(privateKey)
	}

	if sessionKey == "" {
		problems = append(problems, errors.New("ENABLEBANKING_SESSION_KEY or ENABLEBANKING_SESSION_KEY_FILE: is required when Enable Banking is configured"))

		return eb, problems
	}

	key, err := hex.DecodeString(sessionKey)

	switch {
	case err != nil:
		problems = append(problems, errors.New("ENABLEBANKING_SESSION_KEY: must be hex encoded (the value is not shown)"))
	case len(key) != sessionKeyBytes:
		problems = append(problems, fmt.Errorf("ENABLEBANKING_SESSION_KEY: decodes to %d bytes, exactly %d are required", len(key), sessionKeyBytes))
	default:
		eb.SessionKey = key
	}

	return eb, problems
}

// isLoopbackHost matches the hosts the Enable Banking client allows over plain
// HTTP.
func isLoopbackHost(host string) bool {
	return host == "127.0.0.1" || host == "::1" || host == "localhost"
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
