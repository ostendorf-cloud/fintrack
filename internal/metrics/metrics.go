// SPDX-License-Identifier: Elastic-2.0

// Package metrics counts what happens to bank syncs. No label holds data of a person.
package metrics

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// Metrics are the counters of the service.
type Metrics struct {
	runs, inserted metric.Int64Counter
}

// New registers the counters.
func New(provider metric.MeterProvider) (*Metrics, error) {
	meter := provider.Meter("github.com/ostendorf-cloud/fintrack")
	runs, err := meter.Int64Counter("fintrack.sync.runs", metric.WithDescription("Finished bank syncs by result."))
	if err != nil {
		return nil, fmt.Errorf("register a counter: %w", err)
	}
	inserted, err := meter.Int64Counter("fintrack.transactions.inserted", metric.WithDescription("New transactions from banks."))
	if err != nil {
		return nil, fmt.Errorf("register a counter: %w", err)
	}
	return &Metrics{runs: runs, inserted: inserted}, nil
}

// Run counts a finished sync. result is succeeded or an error code.
func (m *Metrics) Run(ctx context.Context, result string) {
	if m != nil {
		m.runs.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
	}
}

// Inserted counts new transactions.
func (m *Metrics) Inserted(ctx context.Context, n int) {
	if m != nil {
		m.inserted.Add(ctx, int64(n))
	}
}
