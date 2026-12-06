# 0002 One tenant per user, isolated by row level security

- Status: accepted
- Decider: the owner, on 2026-12-06.
- Date: 2026-12-06
- Issues: #1

## Context

- The data model is multi tenant from day one. Only one operator uses the app.
- The repository is public. A hosted offer is not planned, so registration stays off.
- The data is personal financial data. A missing filter must not leak a row.
- solobill already isolates tenants with Postgres row level security.
- A Postgres superuser or a `BYPASSRLS` role ignores every policy.

## Decision

- Every user owns one tenant. Every tenant scoped table carries a tenant id.
- Postgres row level security enforces it. A policy compares the tenant id with a session setting.
- The app connects as a restricted role with `NOSUPERUSER NOBYPASSRLS`.
- A separate privileged role applies the migrations only.
- One operator account exists. The API has no register route.
- `fintrack operator create` creates the operator and its tenant.
- A shared account stores a share percent. Only that share enters the statistics.

## Consequences

- A forgotten `WHERE tenant_id` returns no foreign row. The database refuses it.
- Every query runs inside a tenant scope. That costs a transaction and a setting per request.
- A deployment with the wrong role silently loses the guarantee. Chart and compose docs must say so.
- Creating the operator needs shell access to the binary. There is no web path for it.
- Tests that prove isolation need a real Postgres and a restricted role.
- The share percent is one value per account. A per transaction share needs a later change.

## Alternatives

- A schema per tenant. Lost because migrations then run once per tenant.
- A database per tenant. Lost because of operational load for one user.
- Filter by tenant id in application code only. Lost because one missed filter leaks data.
- No tenant model until a second user exists. Lost because the owner wants it from day one.
- Open registration with an approval step. Lost because it adds an attack surface for no user.

## Related

- Concept: [docs/concepts/fintrack.md](../concepts/fintrack.md), goal "multi tenant from day one".
- [ADR 0001](0001-provider-interface.md): the provider interface.
