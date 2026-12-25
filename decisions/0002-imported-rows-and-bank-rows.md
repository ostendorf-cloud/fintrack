---
status: accepted
date: 2026-12-25
---

# Imported rows and bank rows

## Context

A person can import a file into an account and connect a bank to the same account later. The file and the bank then name the same bookings, with other texts and no common id. A wrong import has to be undone without losing a booking: a later sync reads only the last 7 days again.

## Options

- The sync adds its entry and the person removes the double: bank rows cannot be deleted.
- A connection never attaches to an account with imported rows: the history of one account is split.
- The sync replaces the imported row with a new bank row: the row loses its id and what refers to it.
- The entry attaches to the imported row.

## Decision

The entry attaches. A bank entry with the booking date, amount and currency of an imported row is not added. The oldest such row without an entry takes it, keeps its id and stores the key of the entry in `matched_key`, so no later sync adds it. The bank wins over the file: the row takes the value date, counterparty, IBAN, purpose, codes and sealed payload of the bank. An undo of the import turns a matched row into a bank row and deletes the others.

Rows entered by hand are not matched.

## Consequences

- One booking is one row, and a second sync adds nothing.
- An undo leaves a correct bank row for every booking the bank has confirmed.
- A double remains when the date in the file differs from the one of the bank.
- A booking that the file does not hold, but that has the day and amount of an imported one, is taken for it and not added.
- A matched row has the source `import` and does not count beside the balance of the bank.
