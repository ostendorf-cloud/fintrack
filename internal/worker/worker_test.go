// SPDX-License-Identifier: Elastic-2.0

package worker_test

import (
	"testing"

	"github.com/ostendorf-cloud/cashflut/internal/bank"
	"github.com/ostendorf-cloud/cashflut/internal/worker"
)

func TestSourceKey(t *testing.T) {
	t.Parallel()
	entry := bank.Transaction{
		Reference: "ref", BookingDate: "2026-01-15", Amount: "-12.50", Currency: "EUR", CounterpartyName: "Shop", Purpose: "Card",
	}
	key := func(change func(*bank.Transaction), n int) string {
		x := entry
		change(&x)
		return worker.SourceKey(worker.Tuple(x), n)
	}
	same := func(*bank.Transaction) {}
	first := key(same, 1)

	// With a reference, the texts do not count, and neither does the way the amount is written.
	for name, got := range map[string]string{
		"another purpose": key(func(x *bank.Transaction) { x.Purpose = "other" }, 1),
		"another zero":    key(func(x *bank.Transaction) { x.Amount = "-12.5" }, 1),
	} {
		if got != first {
			t.Errorf("%s changes the key", name)
		}
	}
	for name, got := range map[string]string{
		"a duplicate reference": key(same, 2),
		"another date":          key(func(x *bank.Transaction) { x.BookingDate = "2026-01-16" }, 1),
		"another amount":        key(func(x *bank.Transaction) { x.Amount = "-125" }, 1),
		"another currency":      key(func(x *bank.Transaction) { x.Currency = "CHF" }, 1),
		"no reference":          key(func(x *bank.Transaction) { x.Reference = "" }, 1),
	} {
		if got == first {
			t.Errorf("%s keeps the key", name)
		}
	}
	// Without a reference, counterparty and purpose take its place.
	bare := func(x *bank.Transaction) { x.Reference = "" }
	if key(bare, 1) == key(func(x *bank.Transaction) { x.Reference, x.Purpose = "", "other" }, 1) {
		t.Error("the purpose does not count without a reference")
	}
}
