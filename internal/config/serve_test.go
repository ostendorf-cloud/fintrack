// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/fintrack/internal/config"
)

func environment(change map[string]string) config.Getenv {
	values := map[string]string{
		"FINTRACK_DATABASE_URL": "postgres://app@db/fintrack", "FINTRACK_PUBLIC_URL": "https://api.example.com",
		"FINTRACK_APP_URL": "https://app.example.com", "FINTRACK_OIDC_ISSUER": "https://id.example.com",
		"FINTRACK_OIDC_CLIENT_ID": "c", "FINTRACK_OIDC_CLIENT_SECRET": "s", "FINTRACK_ALLOWED_EMAILS": "a@example.com",
		"FINTRACK_SECRETS_ENCRYPTION_KEY": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
	}
	maps.Copy(values, change)
	return func(key string) (string, bool) { v, ok := values[key]; return v, ok }
}

func TestLoadService(t *testing.T) {
	t.Parallel()
	s, err := config.LoadService(environment(nil))
	if err != nil {
		t.Fatal(err)
	}
	if s.EnableBankingURL != config.DefaultEnableBankingURL || s.InsecureCookies {
		t.Errorf("%+v", s)
	}
	for name, change := range map[string]map[string]string{
		"ENABLEBANKING_URL": {"FINTRACK_ENABLEBANKING_URL": "http://bank.example.com"},
		"PUBLIC_URL":        {"FINTRACK_PUBLIC_URL": "http://api.example.com"},
		"ALLOWED_EMAILS":    {"FINTRACK_ALLOWED_EMAILS": ""},
		"DATABASE_URL":      {"FINTRACK_DATABASE_URL": ""},
	} {
		if _, err := config.LoadService(environment(change)); err == nil || !strings.Contains(err.Error(), "FINTRACK_"+name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	local := map[string]string{
		"FINTRACK_PUBLIC_URL": "http://localhost:8080", "FINTRACK_APP_URL": "http://localhost:3000",
		"FINTRACK_ENABLEBANKING_URL": "http://bank-stub:8091",
	}
	if _, err := config.LoadService(environment(local)); err != nil {
		t.Errorf("a local setup: %v", err)
	}
}

func TestMigrationNeedsItsOwnURL(t *testing.T) {
	t.Parallel()
	if _, err := config.LoadDatabase(environment(nil)); err == nil {
		t.Error("migrate takes the URL of the server")
	}
}
