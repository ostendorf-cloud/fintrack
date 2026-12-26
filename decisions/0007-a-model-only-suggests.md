---
status: accepted
date: 2026-12-26
---

# A model only suggests

## Context

A model that the operator runs can sort what no rule and no transfer sorted. Its answer can be wrong, and a purpose is text from a stranger that can try to steer it.

## Options

- The answer applies at once with its own source, or it waits for a person.
- The suggestion sits in its own table, or in columns of the transaction beside the category.
- A request holds many transactions, or one.

## Decision

The answer waits for a person. It sits in two columns of the transaction, apart from `category_id`. A request holds one transaction.

## Consequences

- A suggestion counts in no statistic and no budget until a person accepts it, and then the value is set by hand.
- Sorting never reads or writes a suggestion. A rule, a transfer or a value set by hand hides it.
- A text hidden in a purpose can influence only the suggestion of its own transaction.
- A dismissed transaction is not asked about again.
- A later AI feature uses the same filter for names and numbers and the same daily budget.
