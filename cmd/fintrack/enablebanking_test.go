// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"testing"

	"github.com/ostendorf-cloud/fintrack/internal/config"
)

func testKeyPEM(t *testing.T) []byte {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
}

func TestNewEnableBankingClient(t *testing.T) {
	t.Parallel()

	good := testKeyPEM(t)

	tests := []struct {
		name    string
		cfg     config.EnableBanking
		wantErr bool
	}{
		{"valid settings", config.EnableBanking{Enabled: true, AppID: "app", PrivateKeyPEM: good}, false},
		{"loopback base url", config.EnableBanking{Enabled: true, AppID: "app", PrivateKeyPEM: good, BaseURL: "http://127.0.0.1:9"}, false},
		{"not enabled", config.EnableBanking{AppID: "app", PrivateKeyPEM: good}, true},
		{"plain http base url", config.EnableBanking{Enabled: true, AppID: "app", PrivateKeyPEM: good, BaseURL: "http://bank.example"}, true},
		{"unreadable key", config.EnableBanking{Enabled: true, AppID: "app", PrivateKeyPEM: []byte("key-material-marker")}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			client, err := newEnableBankingClient(tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, want error %v", err, tt.wantErr)
			}

			if (client == nil) != tt.wantErr {
				t.Errorf("client nil = %v, want %v", client == nil, tt.wantErr)
			}

			if err != nil && strings.Contains(err.Error(), "key-material-marker") {
				t.Error("the error text holds the key")
			}
		})
	}
}
