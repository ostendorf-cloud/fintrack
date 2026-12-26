# Concept of Cashflut

## Purpose

Cashflut shows the money of a person and of their household in one place: bank accounts, balances and transactions, on a server the person or someone they trust runs.

The name plays with the ebb and flow of money on an account and with cash flow.

## Users

The people the operator admits by email address: the operator, their partner, a few others. Each has an own sign-in at an OpenID Connect provider.

## What it does

- A person signs in and gets a personal space.
- People form a household. A member invites another by address. A person is in at most one household.
- Each person registers an own application at Enable Banking and connects their banks with it.
- Cashflut reads accounts, balances, and booked and pending transactions.
- Cashflut reads the banks on a schedule and when a person asks.
- The manager of an account imports its CAMT.053 and CSV files and can take a whole import back.
- A person keeps an account by hand, for example cash, and enters its transactions and balance.
- A person keeps a depot by hand and enters its total value.
- Cashflut suggests subscriptions and contracts from recurring outgoing payments, and a person confirms, rejects or adds them.
- Cashflut shows the payments expected until the end of the month and the fixed costs per month and year, for a person and for the household.
- A person downloads their accounts and transactions as CSV and their data as JSON.
- The web app installs on a phone or computer.
- A person switches push on per device. A message goes out when a consent ends within 14 days, or when the last 3 syncs of a connection failed and none succeeded for 24 hours.
- Every booked transaction has one category or is unsorted. Rules and the detection of transfers set it, and a value a person sets is never overwritten.
- An account belongs to a person or to the household. A household account has a share in percent per member.
- Members see the accounts of the household with all transactions, and never the private accounts of each other.
- When the operator sets a model and a person switches it on for an area, the model suggests categories for unsorted transactions, and a person confirms them.
- With the same switch, a person asks about their data in their own words. The server runs the queries, and the answer links to the transactions behind it.
- Statistics show a person, with their share of the household accounts, and the household: income, spending, categories, balances and counterparties per month.
- A person and a household set monthly or yearly limits per spending category and see what is spent, what is left, what the period is expected to end at and which limit gets tight.
- A person and a household see their net worth per currency over 13 months.
- A person and a household save toward goals, from the balance of an account or an amount entered by hand, and see what each needs per month and whether what is usually left is enough.
- A person and a household group spending into projects with an optional period and budget, and see what each costs in total and per category.
- A person and a household see a forecast of their liquid money per currency over 12 months, with a range that says how uncertain it is.

## What it does not do

- No shared bank application of the operator: the free access of Enable Banking covers only accounts of the person who registered the application.
- No open registration: the operator decides who gets in, and Cashflut is not a public service.
- No payments: Cashflut only reads.
- No prices of securities: the person enters the value of a depot.
- No currency conversion: it needs historical exchange rates.
- No model other than the one the operator sets: transactions are private.
- A model never writes a figure or changes data.
- No visitor statistics: nobody needs them for a private tool.
- No email: an invitation shows up after sign-in.

## Basics

- A space holds accounts. Every person has one personal space. A household is a space with several members. Every account is in exactly one space.
- Every space has its own categories and rules.
- PostgreSQL row-level security enforces who sees which row, behind the filters of the queries.
- A bank is reached through a provider interface. Enable Banking is the first provider.
- Amounts are exact decimals.
- A bank entry stands for an imported row with the same day, amount and currency, so the booking is stored once. A row of a file that only resembles a stored one is imported when the person selects it.
- An imported file is read and not kept.
- A push names no amount, bank or counterparty, and the app keeps no bank data on the device.
- Bank keys, session ids and raw bank answers are sealed with the key of the installation.
