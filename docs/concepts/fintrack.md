# Fintrack

## Problem

- Money sits in many places: Sparkasse, ING, DKB, N26, Trade Republic, Scalable Capital, PayPal,
  prepaid cards, cash.
- No single view shows what is left of the month after fixed costs.
- Finanzguru covers the basics but cannot group spending into projects such as a holiday.
- Tax relevant spending is found by hand in January.
- Finanzguru analyses are shallow and cannot be extended.
- Accounts without an API (givve, MC-Host24, cash) stay outside every tool.

## Goals

- All listed accounts show balance and transactions in one web app, at least by manual entry or
  import.
- The monthly leftover (income minus fixed costs minus spending so far) is visible per month and
  as a trend.
- A transaction belongs to zero or one project and a project reports its total cost.
- A transaction carries a tax flag with a tax year and an optional receipt, and a yearly export
  lists them.
- Every bank source is one provider module behind one interface, so a provider is replaceable.
- A balance only source asks which transaction explains each balance change.
- Subscriptions, budgets, savings goals, forecast and net worth are derived from the same ledger.
- A retirement projection compares expected pension income with inflation adjusted spending.
- A provider neutral AI interface answers analysis questions over the user's own data.
- The data model is multi tenant from day one. Registration stays disabled, one operator account
  exists.
- A native iOS app uses the same API as the web app.
- A shared account is tracked with an own share in percent and only that share enters statistics.
- Contracts carry notice periods, reminders and uploaded documents.
- Receipts and documents are searchable by text, with optional AI extraction.
- Alerts fire on unusual or duplicate charges and on low leftover.
- A what-if calculator shows the effect of saving more or cancelling a subscription on leftover
  and pension.
- A yearly review report and a real versus inflation view of fixed costs exist.
- A project can carry a budget and foreign currencies at the booking day rate.
- A full export in an open format and an automatic backup exist.

## Non goals

- No public signup, no billing and no BaFin registration in the first phase.
- No payment initiation.
- No Android app in the first phase.
- No tax filing. The app exports the data, ELSTER stays manual.
- No scraping of bank or broker logins without an official or documented route.

## Approach

- Go backend and Vue frontend on govue. Missing govue features become govue issues.
- Elastic License 2.0 like solobill and eventory. Repo layout follows `repo-conventions`.
- Provider interface: list accounts, fetch balances, fetch transactions since a cursor, report
  consent expiry.
- Provider modules: Enable Banking, PayPal REST, file import (CSV, CAMT.053), manual account,
  balance only account.
- Enable Banking runs in restricted production with linked accounts. The redirect URL points to
  the backend.
- Sync runs at most four times a day per account. A consent warning appears before the 90 or 180
  day expiry.
- The ledger stores transactions once, keyed by provider and external id, with raw payload kept.
- Categories, projects, tags and rules are separate tables. A rule sets category, project and tax
  flag.
- The monthly leftover is a query over the ledger plus detected fixed costs, not stored.
- Receipts are files in object storage, referenced from the transaction.
- AI access goes through one interface with provider choice per tenant. Only the user's own data
  is sent, off by default.
- The iOS app is native Swift. It talks to the same JSON API with passkey login.
- Runs in the existing Kubernetes setup with the shared chart, metrics on the admin port.

## Alternatives

- FinTS direct: rejected because no mature Go library handles decoupled TAN.
- finAPI or Tink as main provider: rejected for the first phase because of contract, KYB and
  price.
- Own AISP registration: rejected because of BaFin effort and liability insurance.
- Unofficial APIs such as pytr: rejected because of unknown terms and breakage risk.
- Cross platform mobile framework: rejected because the owner chose native Swift.

## Open questions

- Which of Trade Republic, Scalable and N26 does Enable Banking cover? Next step: owner checks
  the linkable bank list.
- Do credit cards reach the app through Sparkasse? Next step: test after linking.
- What does PayPal need beyond a Business account for the Transaction Search API? Next step: read
  the live app setup.
- Which prepaid products exist besides givve? Owner names them.
- Where do Scalable and Trade Republic data come from if Enable Banking lacks them? Next step:
  decide between CSV import and the Scalable CLI.
- Which AI providers are connectable first? Next step: owner decision.
- Which pension model applies (statutory, private, depot withdrawal)? Next step: owner decision.
- Is the share of a shared account fixed or per transaction? Next step: owner decision.
- Product name and public domain are deferred. The repo is fintrack and the app runs at
  finance.ostendorf.cloud.
- Which govue features are missing? Next step: list gaps after the data model is drafted.
- Does the tax year flag need categories per ELSTER form? Next step: check last year's
  declaration.

## Related

- ADR for the provider interface and the tenant model, to write with the first implementation
  issue.
- Research notes with sources are kept outside the repository for now.
