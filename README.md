# fintrack

Personal finance tracker for the web, with a native iOS app planned.

## What it does

- Collects accounts, cards, depots and manual accounts in one ledger.
- Shows the monthly leftover, projects, tax relevant spending and forecasts.
- The design lives in `docs/concepts/fintrack.md`. No application code exists yet.

## Install

- Install the pinned tools with `mise install`.
- No service is runnable yet.

## Development

- `task setup` trusts `mise.toml` and installs the pinned tools.
- `task check` runs every check a pull request runs.
- Single checks: `task lint:markdown`, `task lint:yaml`, `task lint:actions`, `task lint:secrets`.

## License

[Elastic License 2.0](LICENSE).
