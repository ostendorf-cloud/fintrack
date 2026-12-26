# Cashflut

The skills apply and are not repeated here.

Ask the user by the skill `ask-user`: through the question tool, not as text at the end of a message. A run without a person returns the question and does not guess.

Cashflut is a self-hosted, source available finance overview for admitted people. `CONCEPT.md` says what it does and what it leaves out.

## Commands

- `task setup`: install the pinned tools and switch on the git hooks.
- `task check`: every check, in parallel. `task --list` names them.
- `task generate`: write the server code, the queries and the TypeScript client. Never edit a generated file.
- `task fmt` formats Python, `task fmt:go` Go, `task fmt:web` the web workspace.
- `task dev` runs the app with reload, `task up` from the built images.

## Components

A feature changes every component it touches.

- Contract and generated code: `api/openapi.yaml` comes first. `internal/api/gen` and `packages/api-client` come from it.
- Server: `cmd/` only wires, the code is in `internal/`.
- Migrations and queries: `internal/db/migrations/`, `internal/db/queries/`.
- Web app: `apps/app`, texts in both `i18n/locales` files.
- Chart: `charts/cashflut`. A new setting also goes into the chart.
- Docs: `docs/` in English and `docs/de/` in German, the site that shows them in `apps/docs`.
- Compose: `compose.yaml`, images in `build/`.
- Tests: Go tests beside the code, web tests in `apps/app/tests` and `apps/app/e2e`, script tests in `tests/`.

## Rules

- Every table with data of a person has row-level security. `internal/db/rls_test.go` fails for one without. Read `decisions/0001-spaces-and-row-level-security.md` before you change who sees what.
- No log line, metric or error text holds an IBAN, a name, a purpose, an amount, a code, a session id or a key.
- Amounts are decimals in SQL, Go and TypeScript, never floats.
- A type of `enablebanking-go` stays inside `internal/bank/enablebanking`.
- Go tests start a private PostgreSQL from the `PATH` and need no container. Use a short `TMPDIR`: the socket path has a length limit. `go test -race` needs `gcc`.
- `image-build`, `image-run` and `chart-install` need a container engine.
- Every script is Python, standard library only, with a test in `tests/`.
- A new check is a task, a CI job and an entry in `.github/affected-checks.json`.
- The repository was made from the template `scaffold`. No `CHANGELOG.md`: release-me writes it.
