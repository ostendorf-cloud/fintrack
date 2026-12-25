---
status: accepted
date: 2026-12-25
---

# What counts in the statistics

## Context

The statistics add up transactions per person, with their share of each household account, and per household. A figure opens the list of its transactions, and both have to agree. Budgets and projects add up the same transactions later. A share of an amount seldom has two decimals.

## Options

For the rounding:

- Round each sum once: a sum and the parts in its list differ by cents.
- Give the rest of the rounding to one member: the amount of one row then depends on the other members and their shares.
- Round the share of each transaction before it is added.

For the place of the rule: the same conditions in every query, or one view in the database.

## Decision

The share of each transaction is rounded to two decimals, halves away from zero, and then added. The view `counted_transactions` is the one place that says which transaction counts, with which amount and on which side, per person and per view. It has `security_invoker`, so row-level security binds it.

## Consequences

- Every sum equals the list behind it.
- The parts of all members can differ from the household total by cents.
- A later sum of transactions reads the view. A change of what counts changes all of them.
- Every view needs `security_invoker`. A test fails for one without.
