// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/config"
)

// testKey is 32 bytes of hex, a fixture and not a secret.
const testKey = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func validEnv() map[string]string {
	return map[string]string{
		"DATABASE_URL":      "postgres://db.internal:5432/fintrack?sslmode=disable",
		"DATABASE_USER":     "fintrack_app",
		"DATABASE_PASSWORD": "fixture-password",
		"CSRF_KEY":          testKey,
	}
}

func TestLoad_defaults(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load(env(validEnv()))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.ListenAddr != ":8080" || cfg.AdminListenAddr != ":8081" {
		t.Errorf("addresses = %q, %q, want :8080 and :8081", cfg.ListenAddr, cfg.AdminListenAddr)
	}

	if cfg.SessionAllowPlainHTTP {
		t.Error("plain HTTP sessions are on by default")
	}

	if cfg.RateLimitPer != time.Minute {
		t.Errorf("RateLimitPer = %s, want 1m", cfg.RateLimitPer)
	}
}

func TestLoad_emptyEnvironmentReportsEveryMissingValue(t *testing.T) {
	t.Parallel()

	_, err := config.Load(env(nil))
	if err == nil {
		t.Fatal("Load accepted an empty environment")
	}

	for _, name := range []string{"DATABASE_URL", "DATABASE_USER", "DATABASE_PASSWORD", "CSRF_KEY"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error does not name %s: %v", name, err)
		}
	}
}

func TestLoad_invalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		set  map[string]string
		want string
	}{
		{"short key", map[string]string{"CSRF_KEY": "0011"}, "CSRF_KEY"},
		{"key is not hex", map[string]string{"CSRF_KEY": "zz"}, "CSRF_KEY"},
		{"bad log level", map[string]string{"LOG_LEVEL": "loud"}, "LOG_LEVEL"},
		{"bad proxy list", map[string]string{"TRUSTED_PROXIES": "not-a-cidr"}, "TRUSTED_PROXIES"},
		{"login burst below one", map[string]string{"LOGIN_RATE_BURST": "0"}, "LOGIN_RATE_BURST"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := validEnv()
			for k, v := range tt.set {
				m[k] = v
			}

			_, err := config.Load(env(m))
			if err == nil {
				t.Fatal("Load accepted an invalid value")
			}

			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not name %q", err, tt.want)
			}
		})
	}
}

func TestLoad_errorNeverCarriesTheSecret(t *testing.T) {
	t.Parallel()

	m := validEnv()
	m["CSRF_KEY"] = "zz-secret-looking-value"

	_, err := config.Load(env(m))
	if err == nil {
		t.Fatal("Load accepted a bad key")
	}

	if strings.Contains(err.Error(), "zz-secret-looking-value") {
		t.Errorf("error carries the key value: %v", err)
	}
}

func TestLoad_secretFromFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(path, []byte("file-password\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	m := validEnv()
	delete(m, "DATABASE_PASSWORD")
	m["DATABASE_PASSWORD_FILE"] = path

	cfg, err := config.Load(env(m))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.DatabasePassword != "file-password" {
		t.Errorf("password = %q, want the trimmed file content", cfg.DatabasePassword)
	}
}

func TestLoadDatabase(t *testing.T) {
	t.Parallel()

	db, err := config.LoadDatabase(env(validEnv()))
	if err != nil {
		t.Fatalf("LoadDatabase: %v", err)
	}

	if db.User != "fintrack_app" || db.Password != "fixture-password" {
		t.Errorf("db = %+v", db)
	}

	if _, err := config.LoadDatabase(env(nil)); err == nil {
		t.Error("LoadDatabase accepted an empty environment")
	}
}

func TestOperatorPassword(t *testing.T) {
	t.Parallel()

	got, err := config.OperatorPassword(env(map[string]string{"OPERATOR_PASSWORD": "a long fixture passphrase"}))
	if err != nil || got != "a long fixture passphrase" {
		t.Errorf("OperatorPassword = %q, %v", got, err)
	}

	if _, err := config.OperatorPassword(env(nil)); err == nil {
		t.Error("OperatorPassword accepted an empty environment")
	}
}

func TestLoad_secretFromBothSourcesIsRefused(t *testing.T) {
	t.Parallel()

	m := validEnv()
	m["DATABASE_PASSWORD_FILE"] = filepath.Join(t.TempDir(), "password")

	if _, err := config.Load(env(m)); err == nil {
		t.Fatal("Load accepted a value and a file for one secret")
	}
}
