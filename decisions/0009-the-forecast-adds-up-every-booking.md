---
status: accepted
date: 2026-12-26
---

# The forecast adds up every booking

## Context

The forecast estimates the balance of the liquid accounts from their usual change per month. [Decision 0005](0005-what-counts-in-the-statistics.md) sends every later sum of transactions through the view `counted_transactions`, which leaves out transfers and, for a person, contributions.

## Options

- Sum the view only: its sums miss money moved to a depot or a loan, so the forecast drifts away from the balance.
- Sum every booking of the counted accounts.

## Decision

The usual change and the range come from every booking of the counted accounts, without the payments of contracts, which are projected on their due dates. The view only gives the split into income, spending and saved that is shown. The rest of the change is shown as moved.

## Consequences

- A transfer between two counted accounts cancels out. Money that leaves them lowers the forecast.
- A contract paid by a transfer or a contribution counts twice, because contracts follow neither.
- A change of what `counted_transactions` counts changes the split, not the forecast balance.
