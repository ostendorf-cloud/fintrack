---
status: accepted
date: 2026-12-25
---

# Contracts are followed on each read

## Context

A contract needs its current amount, its next due date and the payments that belong to it. Syncs add payments, imports can be undone, categories change and accounts move between spaces.

## Options

- Follow the payments on each read and store nothing derived.
- A stored link from a transaction to its contract: cheap to read, but every sync, import, undo and move has to update it.
- A stored detection run after each sync: a job more to run, and stale after a change by hand.

## Decision

The database holds contracts as a person entered them and rejected suggestions. Suggestions, the current amount, the next due date and the sums are computed from the transactions on each read.

## Consequences

- No write path of the transactions knows about contracts.
- Each read loads at least three years of outgoing payments of a person.
- A transaction has no contract id. Notifications, forecasts and documents of a contract compute what they need through `internal/contract`.
- A change of the detection or following rules changes what people see at once.
