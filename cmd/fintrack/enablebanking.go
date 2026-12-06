// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package main

import (
	"errors"
	"fmt"

	ebgo "github.com/ostendorf-cloud/enablebanking-go"

	"github.com/ostendorf-cloud/fintrack/internal/config"
)

// newEnableBankingClient builds the API client from the validated settings.
// The errors carry no key material.
func newEnableBankingClient(cfg config.EnableBanking) (*ebgo.Client, error) {
	if !cfg.Enabled {
		return nil, errors.New("enable banking is not configured")
	}

	signer, err := ebgo.NewSigner(cfg.AppID, cfg.PrivateKeyPEM)
	if err != nil {
		return nil, errors.New("build signer from the application key (the key is not shown)")
	}

	var opts []ebgo.Option
	if cfg.BaseURL != "" {
		opts = append(opts, ebgo.WithBaseURL(cfg.BaseURL))
	}

	client, err := ebgo.New(signer, opts...)
	if err != nil {
		return nil, fmt.Errorf("build client: %w", err)
	}

	return client, nil
}
