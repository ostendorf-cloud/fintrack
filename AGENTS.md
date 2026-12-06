# fintrack

Personal finance tracker on govue. The design lives in `docs/concepts/fintrack.md`.

The global baseline already applies here and is not repeated below.

## Layout

- `docs/concepts/fintrack.md` is the agreed design. Code follows it.
- No application code exists yet.

## Verify

- `task check` runs markdown, YAML, workflow and secret lint.

## Constraints

- The repository is public. Never commit an account number, a token, a key or a real bank payload.
- Registration stays disabled. The app runs for one operator, see the concept doc.
- Bank sources sit behind one provider interface. No provider specific type leaks into the ledger.

## Deviations

- `LICENSE` is Elastic License 2.0 instead of Apache-2.0, like solobill and eventory. The owner decided.
