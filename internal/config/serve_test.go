// SPDX-License-Identifier: Elastic-2.0

package config_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/cashflut/internal/config"
)

func environment(change map[string]string) config.Getenv {
	values := map[string]string{
		"CASHFLUT_DATABASE_URL": "postgres://app@db/cashflut", "CASHFLUT_PUBLIC_URL": "https://api.example.com",
		"CASHFLUT_APP_URL": "https://app.example.com", "CASHFLUT_OIDC_ISSUER": "https://id.example.com",
		"CASHFLUT_OIDC_CLIENT_ID": "c", "CASHFLUT_OIDC_CLIENT_SECRET": "s", "CASHFLUT_ALLOWED_EMAILS": "a@example.com",
		"CASHFLUT_SECRETS_ENCRYPTION_KEY": "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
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
		"ENABLEBANKING_URL": {"CASHFLUT_ENABLEBANKING_URL": "http://bank.example.com"},
		"PUBLIC_URL":        {"CASHFLUT_PUBLIC_URL": "http://api.example.com"},
		"ALLOWED_EMAILS":    {"CASHFLUT_ALLOWED_EMAILS": ""},
		"DATABASE_URL":      {"CASHFLUT_DATABASE_URL": ""},
	} {
		if _, err := config.LoadService(environment(change)); err == nil || !strings.Contains(err.Error(), "CASHFLUT_"+name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	local := map[string]string{
		"CASHFLUT_PUBLIC_URL": "http://localhost:8080", "CASHFLUT_APP_URL": "http://localhost:3000",
		"CASHFLUT_ENABLEBANKING_URL": "http://bank-stub:8091",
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

func keys(t *testing.T) (public, private string) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(key.Bytes())
}

func TestWebPushSettings(t *testing.T) {
	t.Parallel()
	public, private := keys(t)
	otherPublic, _ := keys(t)
	set := func(public, private, subject string) map[string]string {
		return map[string]string{"CASHFLUT_VAPID_PUBLIC_KEY": public, "CASHFLUT_VAPID_PRIVATE_KEY": private, "CASHFLUT_VAPID_SUBJECT": subject}
	}
	for name, change := range map[string]map[string]string{"nothing": nil, "a subject alone": set("", "", "mailto:a@example.com")} {
		if s, err := config.LoadService(environment(change)); err != nil || s.VAPID.Enabled() {
			t.Errorf("%s: push is on, %v", name, err)
		}
	}
	for _, subject := range []string{"mailto:a@example.com", "https://example.com"} {
		s, err := config.LoadService(environment(set(public, private, subject)))
		if err != nil || !s.VAPID.Enabled() || s.VAPID.PublicKey != public || s.VAPID.PrivateKey.Reveal() != private {
			t.Errorf("%s: %v", subject, err)
		}
	}
	file := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(file, []byte(private+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fromFile := set(public, "", "mailto:a@example.com")
	fromFile["CASHFLUT_VAPID_PRIVATE_KEY_FILE"] = file
	if s, err := config.LoadService(environment(fromFile)); err != nil || !s.VAPID.Enabled() {
		t.Errorf("a key in a file: %v", err)
	}
	for name, tc := range map[string]struct {
		change map[string]string
		names  string
	}{
		"only the public key":  {set(public, "", "mailto:a@example.com"), "VAPID_PRIVATE_KEY"},
		"only the private key": {set("", private, "mailto:a@example.com"), "VAPID_PRIVATE_KEY"},
		"no pair":              {set(otherPublic, private, "mailto:a@example.com"), "VAPID_PRIVATE_KEY"},
		"no key":               {set(public, "not-a-key", "mailto:a@example.com"), "VAPID_PRIVATE_KEY"},
		"no subject":           {set(public, private, ""), "VAPID_SUBJECT"},
		"a bare address":       {set(public, private, "a@example.com"), "VAPID_SUBJECT"},
	} {
		_, err := config.LoadService(environment(tc.change))
		if err == nil || !strings.Contains(err.Error(), "CASHFLUT_"+tc.names) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, key := range []string{public, private, otherPublic, "not-a-key"} {
			if strings.Contains(err.Error(), key) {
				t.Errorf("%s: the error shows a key: %v", name, err)
			}
		}
	}
}
