---
status: accepted
date: 2026-12-25
---

# Spaces and one policy over several spaces

## Context

A person sees their own accounts and the accounts of their household, and never the private accounts of another member. Statistics and budgets later add both up for one person.

## Options

- One tenant per transaction, as in `cve-notifier`: the policy compares one id. A view of one person needs the personal and the household rows, so it takes two transactions and a merge in the program, and paging over both is not exact.
- Policies per account and member: exact, but each table needs a join in its policy and each share changes who sees what.
- Spaces: every account is in exactly one space, personal or household. The policy compares the space of a row with the spaces of the person.

## Decision

Spaces. `db.InUserTx` sets `app.user_id` for one transaction. Tables with data of a space have the policy `space_id IN (SELECT fintrack_current_spaces())`, tables of a person compare `user_id`. Both check reads and writes. The server connects as `fintrack_app`, which owns nothing and cannot bypass the policies. Joining and leaving a space goes through `SECURITY DEFINER` functions.

## Consequences

- One query returns everything a person sees.
- Moving an account to another space moves its balances, shares and transactions through `ON UPDATE CASCADE`.
- The database role that runs the migration needs `BYPASSRLS` or `SUPERUSER`, because the functions run with its rights.
- A member of a household can change rows of the household in the database. Which member may do what inside a household is the job of the program.
