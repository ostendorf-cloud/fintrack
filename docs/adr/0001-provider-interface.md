# 0001 Every bank source sits behind one provider interface

- Status: accepted
- Decider: the owner, on 2026-12-06.
- Date: 2026-12-06
- Issues: #1

## Context

- Money sits at many banks, brokers and wallets. Some have no API at all.
- The concept doc requires a replaceable provider and no provider type in the ledger.
- The owner builds the whole shell first. Enable Banking connects last.
- A provider payload can carry fields the ledger does not model yet.
- Money must stay exact. A float loses cents.

## Decision

- `internal/provider` defines one interface with four methods, and each provider is a subpackage.
- The methods are list accounts, fetch balances, fetch transactions since a cursor, and report
  consent expiry.
- The neutral types are `Account`, `Balance` and `Transaction`. No provider type leaves a package.
- A `Transaction` has a status (booked or pending), an exact decimal string amount and a currency.
- It also has creditor, debtor, remittance text, bank code, external id, booking and value date.
- It carries the raw payload bytes. The ledger stores them next to the row.
- Kinds: mock, manual, balance-only, file import (CSV, CAMT.053), enablebanking, paypal.
- Everything is built against the mock first. Enable Banking comes last, through
  `github.com/ostendorf-cloud/enablebanking-go`.

## Consequences

- A new provider needs no ledger change. It maps its payload into the neutral types.
- The raw payload makes a later remapping possible without a new bank call. It costs storage.
- The neutral types are the lowest common denominator. A field only one bank has stays in the payload.
- Manual and balance-only sources implement the interface with empty or partial answers.
- The interface may need a change when the first real provider shows a gap. That change gets a new ADR.
- Money is a decimal string end to end. `internal/money` does the arithmetic, never a float.

## Alternatives

- Use the Enable Banking types in the ledger. Lost because it ties the ledger to one vendor.
- One interface per provider kind. Lost because sync and statistics would branch per kind.
- Amounts as integer cents. Lost because currencies differ in minor units and a bank may send more digits.
- Store only mapped fields. Lost because a mapping bug would then lose data for good.

## Related

- Concept: [docs/concepts/fintrack.md](../concepts/fintrack.md), section "Approach".
- [ADR 0002](0002-tenant-model.md): every account and transaction belongs to a tenant.
