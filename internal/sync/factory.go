// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package sync

import (
	"fmt"
	"time"

	"github.com/ostendorf-cloud/fintrack/internal/provider"
	"github.com/ostendorf-cloud/fintrack/internal/provider/enablebanking"
	"github.com/ostendorf-cloud/fintrack/internal/sealedsession"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

// EnableBankingFactory serves the mock provider for connections of kind mock
// and the Enable Banking provider for connections of kind enablebanking. Every
// other kind answers ErrNotSyncable.
//
// A connection without a granted consent answers ErrNotSyncable too: its
// status is pending or it holds no sealed session. The stored session is
// opened with key and bound to the connection id. The session id is a
// credential, so no error text of this factory carries it.
func EnableBankingFactory(client enablebanking.Client, key []byte, now func() time.Time) Factory {
	mocks := MockFactory(now)

	return func(c storage.Connection) (provider.Provider, error) {
		if c.Kind != storage.KindEnableBanking {
			return mocks(c)
		}

		if c.Status == storage.StatusPending || len(c.ProviderSession) == 0 {
			return nil, ErrNotSyncable
		}

		id, err := sealedsession.Open(key, sealedsession.ConnectionAAD(c.ID), c.ProviderSession)
		if err != nil {
			// The errors of sealedsession carry neither the key nor the value.
			return nil, fmt.Errorf("open stored session of connection %s: %w", c.ID, err)
		}

		return enablebanking.New(client, string(id)), nil
	}
}
