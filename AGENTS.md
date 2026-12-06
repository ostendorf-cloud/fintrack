# fintrack

Personal finance tracker on govue. The design lives in `docs/concepts/fintrack.md`.

The global baseline already applies here and is not repeated below.

## Layout

- `docs/concepts/fintrack.md` is the agreed design. Code follows it.
- `docs/adr/0001-provider-interface.md` fixes the provider interface and its neutral types.
- `docs/adr/0002-tenant-model.md` fixes the tenant model and row level security.
- `docs/api.md` is the JSON contract under `/api/v1`. Each endpoint names its issue.
- The service skeleton exists. Packages not yet present below are the planned layout.
- `cmd/fintrack` wires the service. Subcommands include `fintrack operator create`.
- `internal/config` loads and validates the environment once at startup.
- `internal/httpapi` holds the server and one `routes_<resource>.go` per resource.
- `internal/storage` defines domain types and repository interfaces. It imports no driver.
- `internal/storage/postgres` is the only implementation, on sqlc. Migrations live in
  `db/migrations`, applied by dbmate.
- `internal/provider` defines the provider interface. Each provider is one subpackage.
- `internal/sync` runs provider syncs and writes the ledger.
- `internal/stats` computes leftover, trend, category spending and subscriptions.
- `internal/money` is exact decimal arithmetic. Money is never a float.
- `web/` is the Vue SPA on govue. `web/src/router/routes/` and `web/src/i18n/locales/{de,en}/`
  hold one file per feature.
- The app is built and tested against the mock provider. Enable Banking comes last.

## Verify

- `task check` runs markdown, YAML, workflow and secret lint.

## Conflict zones

- A feature adds its routes in `internal/httpapi/routes_<resource>.go`. It does not edit the
  index file.
- A feature adds its Vue routes in `web/src/router/routes/<feature>.ts`.
- A feature adds its strings in `web/src/i18n/locales/{de,en}/<feature>.json`.
- A provider lives in its own subpackage of `internal/provider`. It does not edit another one.
- A migration uses a version inside its issue's reserved range, see the table below.
- A branch that changes generated sqlc code rebases onto `main` and regenerates it. It never hand
  merges generated code.
- A second branch that changes `go.mod` rebases and runs `go mod tidy`. It never hand merges
  `go.sum`.
- Only the contract issue edits `docs/api.md` and the two ADRs during the first milestone.

Migration timestamp reservation:

| Area                  | From             | To               |
| --------------------- | ---------------- | ---------------- |
| Backend foundation    | `20261207000000` | `20261207999999` |
| Providers and sync    | `20261208000000` | `20261208999999` |
| Statistics            | `20261209000000` | `20261209999999` |

## Constraints

- The repository is public. Never commit an account number, a token, a key or a real bank payload.
- Registration stays disabled. The app runs for one operator, see the concept doc.
- Known limit: sessions live in memory, so a restart logs the operator out. The database does not
  enforce a single operator, only the missing register route and `operator create` do.
- Bank sources sit behind one provider interface. No provider specific type leaks into the ledger.

## Deviations

- `LICENSE` is Elastic License 2.0 instead of Apache-2.0, like solobill and eventory. The owner decided.
