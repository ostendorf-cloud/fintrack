// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/config"
)

// fakeKeyPEM generates one RSA key per test binary. It is a fixture and
// protects nothing.
var fakeKeyPEM = sync.OnceValue(func() string {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
})

// secretMarker is a value no error, string or log line may carry.
const secretMarker = "marker-not-a-real-secret"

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

func enableBankingEnv() map[string]string {
	m := validEnv()
	m["ENABLEBANKING_APP_ID"] = "00000000-fake-app-id"
	m["ENABLEBANKING_PRIVATE_KEY"] = fakeKeyPEM()
	m["ENABLEBANKING_SESSION_KEY"] = testKey

	return m
}

func TestLoad_enableBankingOff(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load(env(validEnv()))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.EnableBanking.Enabled || cfg.EnableBanking.PrivateKeyPEM != nil || cfg.EnableBanking.SessionKey != nil {
		t.Errorf("EnableBanking = %v, want the zero value", cfg.EnableBanking)
	}
}

func TestLoad_enableBankingOn(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	keyPath := filepath.Join(dir, "key.pem")

	if err := os.WriteFile(keyPath, []byte(fakeKeyPEM()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		set     func(m map[string]string)
		wantURL string
	}{
		{"all three set", func(map[string]string) {}, ""},
		{"key from file", func(m map[string]string) {
			delete(m, "ENABLEBANKING_PRIVATE_KEY")
			m["ENABLEBANKING_PRIVATE_KEY_FILE"] = keyPath
		}, ""},
		{"https base url", func(m map[string]string) {
			m["ENABLEBANKING_BASE_URL"] = "https://sandbox.example.test/"
		}, "https://sandbox.example.test"},
		{"loopback http base url", func(m map[string]string) {
			m["ENABLEBANKING_BASE_URL"] = "http://127.0.0.1:9000"
		}, "http://127.0.0.1:9000"},
		{"localhost http base url", func(m map[string]string) {
			m["ENABLEBANKING_BASE_URL"] = "http://localhost:9000"
		}, "http://localhost:9000"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := enableBankingEnv()
			tt.set(m)

			cfg, err := config.Load(env(m))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}

			eb := cfg.EnableBanking
			if !eb.Enabled || eb.AppID != "00000000-fake-app-id" {
				t.Errorf("EnableBanking = %v, want enabled with the app id", eb)
			}

			if !bytes.Contains(eb.PrivateKeyPEM, []byte("RSA PRIVATE KEY")) {
				t.Error("PrivateKeyPEM does not hold the key")
			}

			if len(eb.SessionKey) != 32 {
				t.Errorf("SessionKey has %d bytes, want 32", len(eb.SessionKey))
			}

			if eb.BaseURL != tt.wantURL {
				t.Errorf("BaseURL = %q, want %q", eb.BaseURL, tt.wantURL)
			}
		})
	}
}

func TestLoad_enableBankingInvalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		set  map[string]string
		del  []string
		want []string
	}{
		{
			"only app id", nil,
			[]string{"ENABLEBANKING_PRIVATE_KEY", "ENABLEBANKING_SESSION_KEY"},
			[]string{"ENABLEBANKING_PRIVATE_KEY", "ENABLEBANKING_SESSION_KEY"},
		},
		{
			"only private key", nil,
			[]string{"ENABLEBANKING_APP_ID", "ENABLEBANKING_SESSION_KEY"},
			[]string{"ENABLEBANKING_APP_ID", "ENABLEBANKING_SESSION_KEY"},
		},
		{
			"only session key", nil,
			[]string{"ENABLEBANKING_APP_ID", "ENABLEBANKING_PRIVATE_KEY"},
			[]string{"ENABLEBANKING_APP_ID", "ENABLEBANKING_PRIVATE_KEY"},
		},
		{
			"private key is not pem",
			map[string]string{"ENABLEBANKING_PRIVATE_KEY": secretMarker},
			nil,
			[]string{"ENABLEBANKING_PRIVATE_KEY"},
		},
		{
			"session key is not hex",
			map[string]string{"ENABLEBANKING_SESSION_KEY": "zz" + secretMarker},
			nil,
			[]string{"ENABLEBANKING_SESSION_KEY"},
		},
		{
			"session key too short",
			map[string]string{"ENABLEBANKING_SESSION_KEY": "0011"},
			nil,
			[]string{"ENABLEBANKING_SESSION_KEY"},
		},
		{
			"session key too long",
			map[string]string{"ENABLEBANKING_SESSION_KEY": testKey + "00"},
			nil,
			[]string{"ENABLEBANKING_SESSION_KEY"},
		},
		{
			"base url over plain http",
			map[string]string{"ENABLEBANKING_BASE_URL": "http://bank.example.test"},
			nil,
			[]string{"ENABLEBANKING_BASE_URL"},
		},
		{
			"base url with credentials",
			map[string]string{"ENABLEBANKING_BASE_URL": "https://user:" + secretMarker + "@bank.example.test"},
			nil,
			[]string{"ENABLEBANKING_BASE_URL"},
		},
		{
			"base url is not a url",
			map[string]string{"ENABLEBANKING_BASE_URL": "not a url " + secretMarker},
			nil,
			[]string{"ENABLEBANKING_BASE_URL"},
		},
		{
			"base url with other scheme",
			map[string]string{"ENABLEBANKING_BASE_URL": "ftp://bank.example.test"},
			nil,
			[]string{"ENABLEBANKING_BASE_URL"},
		},
		{
			"key file missing",
			map[string]string{"ENABLEBANKING_PRIVATE_KEY_FILE": "/nonexistent/" + secretMarker},
			[]string{"ENABLEBANKING_PRIVATE_KEY"},
			[]string{"ENABLEBANKING_PRIVATE_KEY"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := enableBankingEnv()
			for _, k := range tt.del {
				delete(m, k)
			}

			for k, v := range tt.set {
				m[k] = v
			}

			_, err := config.Load(env(m))
			if err == nil {
				t.Fatal("Load accepted an invalid Enable Banking setting")
			}

			for _, name := range tt.want {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("error does not name %s: %v", name, err)
				}
			}

			if strings.Contains(err.Error(), secretMarker) || strings.Contains(err.Error(), "PRIVATE KEY-----") {
				t.Errorf("error carries a value: %v", err)
			}
		})
	}
}

func TestLoad_callbackURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
		want  string
	}{
		{"default", "", "https://finance.ostendorf.cloud/"},
		{"https root", "https://sandbox.example.test", "https://sandbox.example.test/"},
		{"https root with slash", "https://sandbox.example.test/", "https://sandbox.example.test/"},
		{"https with path", "https://sandbox.example.test/return", "https://sandbox.example.test/return"},
		{"loopback http", "http://127.0.0.1:5173/", "http://127.0.0.1:5173/"},
		{"localhost http", "http://localhost:5173/", "http://localhost:5173/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Enable Banking stays off: the setting applies either way.
			m := validEnv()
			if tt.value != "" {
				m["ENABLEBANKING_CALLBACK_URL"] = tt.value
			}

			cfg, err := config.Load(env(m))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}

			if got := cfg.EnableBanking.CallbackURL; got != tt.want {
				t.Errorf("CallbackURL = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoad_callbackURLInvalid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
	}{
		{"http for a remote host", "http://bank.example.test/"},
		{"other scheme", "ftp://bank.example.test/"},
		{"not a url", "not a url " + secretMarker},
		{"no host", "https:///" + secretMarker},
		{"credentials", "https://user:" + secretMarker + "@bank.example.test/"},
		{"query", "https://bank.example.test/?x=" + secretMarker},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := validEnv()
			m["ENABLEBANKING_CALLBACK_URL"] = tt.value

			_, err := config.Load(env(m))
			if err == nil {
				t.Fatal("Load accepted an invalid callback URL")
			}

			if !strings.Contains(err.Error(), "ENABLEBANKING_CALLBACK_URL") {
				t.Errorf("error does not name the setting: %v", err)
			}

			if strings.Contains(err.Error(), secretMarker) || strings.Contains(err.Error(), "bank.example.test") {
				t.Errorf("error carries the value: %v", err)
			}
		})
	}
}

func TestLoad_baseURLAloneKeepsEnableBankingOff(t *testing.T) {
	t.Parallel()

	m := validEnv()
	m["ENABLEBANKING_BASE_URL"] = "https://sandbox.example.test"

	cfg, err := config.Load(env(m))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.EnableBanking.Enabled {
		t.Error("a base URL alone switched Enable Banking on")
	}
}

func TestEnableBanking_neverPrintsSecrets(t *testing.T) {
	t.Parallel()

	cfg, err := config.Load(env(enableBankingEnv()))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	var logged bytes.Buffer

	slog.New(slog.NewTextHandler(&logged, nil)).Info("config", "enablebanking", cfg.EnableBanking)

	outputs := map[string]string{
		"%v":   fmt.Sprintf("%v", cfg.EnableBanking),
		"%+v":  fmt.Sprintf("%+v", cfg.EnableBanking),
		"%#v":  fmt.Sprintf("%#v", cfg.EnableBanking),
		"%v/c": fmt.Sprintf("%v", cfg),
		"slog": logged.String(),
	}

	for name, out := range outputs {
		if strings.Contains(out, "PRIVATE KEY") || strings.Contains(out, testKey) {
			t.Errorf("%s output carries a secret", name)
		}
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
