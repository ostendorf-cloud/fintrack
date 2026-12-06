# fintrack API

The HTTP contract of the backend. The design lives in `docs/concepts/fintrack.md`.
The decisions behind it are ADR 0001 (providers) and ADR 0002 (tenants).

## Later goals

This contract is the first milestone. The concept doc covers more. These goals have no route yet:

- Passkey login for the iOS app.
- The real versus inflation view of fixed costs.
- Receipts on the tax flag, and document search.
- Foreign currency at the booking day rate. No transaction field holds a rate yet.
- Forecast, net worth, savings goals and budgets beyond a project budget.
- Retirement projection and what-if calculator.
- Contracts with notice periods, alerts, and the yearly review report.
- The AI interface.
- The full export and the backup.

## Rules for every endpoint

- Base path `/api/v1`. JSON in and out, UTF-8, unless an endpoint says otherwise.
- Every endpoint needs a session cookie, except `POST /api/v1/auth/login`.
  Without one it answers `401 unauthenticated`.
- Every unsafe method (`POST`, `PUT`, `PATCH`, `DELETE`) also needs the `X-CSRF-Token` header.
  `GET /api/v1/me` returns the token.
- A refused CSRF check answers `403 permission_denied`.
- Everything is scoped to the caller's tenant. A row of another tenant answers `404`, never `403`.
- Amounts are decimal strings such as `"-12.50"`. The API never sends a float.
- A decimal string has at least two decimals and keeps every further significant decimal.
  `"0.005"` stays `"0.005"`.
- Trailing zeros past the second decimal are dropped, so `"1.500"` becomes `"1.50"`.
  The balance `amount` and `unexplained` are the exception. They keep the decimals as stored.
- Every amount sits next to a `currency` field, an ISO 4217 code.
- Transaction amounts and balances are signed. An expense is negative.
- Sums of costs are positive: `spent`, `fixed_costs`, the category `amount` and the project
  `total_cost`.
- A refund lowers a cost sum. A net negative sum is a net credit.
- A positive transaction is a refund when an earlier or same day negative transaction has the
  same creditor, ignoring case and outer space. Any other positive transaction is income.
  The project `total_cost` is the one exception, see Projects.
- Percentages are decimal strings, `"50.00"` is half.
- Dates are ISO 8601 `YYYY-MM-DD`. Timestamps are RFC 3339 in UTC.
- Ids are UUIDs.
- A JSON body is limited to 1 MiB, an import file to 10 MiB. A larger one answers
  `413 payload_too_large`.
- Unknown JSON fields are refused with `400`.
- Every list answers `{"items": [...]}`.
- Only `GET /api/v1/transactions` pages. It takes `limit` (default 100, 1 to 500) and `cursor`.
  It adds `next_cursor` while another page follows. A missing `next_cursor` ends the list.
  The cursor is opaque. A malformed one answers `400 invalid_argument`.
- Every other list answers all rows in one page. It ignores `limit` and `cursor`.
- No list carries a total count.
- There is no register route. The operator is created by `fintrack operator create`.
- Each section names the issue that implements it.

## Error shape

One shape for every error:

```json
{
  "error": {
    "code": "invalid_argument",
    "message": "the share percent must be between 0 and 100"
  }
}
```

- `code` is a stable snake case string. `message` is for a human.
- `400 invalid_argument`: the body or a parameter is malformed.
- `401 unauthenticated`: no valid session, or a wrong login.
- `403 permission_denied`: the CSRF check failed.
- `404 not_found`: no such row in this tenant.
- `409 conflict`: the change clashes with the current state.
- `413 payload_too_large`: the body or an import file exceeds its limit.
- `429 rate_limited`: a limit is reached. The `Retry-After` header names the seconds to wait.
  A sync call also answers it while the bank's own wait is running, see the sync limit below.

## Session and me

Implemented by #2.

| Method | Path                  | Request                | Response                         |
| ------ | --------------------- | ---------------------- | -------------------------------- |
| POST   | `/api/v1/auth/login`  | `{"email","password"}` | `204`, sets the session cookie   |
| POST   | `/api/v1/auth/logout` | none                   | `204`, clears the session cookie |
| GET    | `/api/v1/me`          | none                   | `{"id","email","csrf_token"}`    |

- Login needs no CSRF token and no session. A wrong login answers `401 unauthenticated`.
- Logout needs the CSRF token.

## Provider connections

Implemented by #4. The two authorisation routes are implemented by #7.
A connection links one provider to the tenant.

| Method | Path                                                      | Request                   | Response                 |
| ------ | --------------------------------------------------------- | ------------------------- | ------------------------ |
| GET    | `/api/v1/provider-connections`                            | none                      | list of connections      |
| POST   | `/api/v1/provider-connections`                            | `{"kind","name"}`         | `201` connection         |
| GET    | `/api/v1/provider-connections/{id}`                       | none                      | connection               |
| DELETE | `/api/v1/provider-connections/{id}`                       | none                      | `204`                    |
| POST   | `/api/v1/provider-connections/{id}/sync`                  | none                      | `202` connection         |
| POST   | `/api/v1/provider-connections/{id}/import`                | multipart `file`          | `{"imported","skipped"}` |
| POST   | `/api/v1/provider-connections/{id}/authorisation`         | `{"bank_name","country"}` | `{"url"}`                |
| POST   | `/api/v1/provider-connections/{id}/authorisation/finish`  | `{"state","code"}`        | connection               |

- `kind` is one of `mock`, `manual`, `balance_only`, `file_import`, `enablebanking`, `paypal`.
- A connection is `{"id","kind","name","status","consent_expires_at","last_synced_at"}`.
- `status` is `pending`, `active`, `expiring`, `expired` or `error`.
- `pending` is a connection of kind `enablebanking` whose consent is not granted yet.
  It has no `consent_expires_at`.
- `expiring` is also computed when a connection is read: the consent ends within 14 days.
  The answer shows `expiring` for a connection that is stored as `active`.
  The same read shows `expired` once the consent end has passed.
- `consent_expires_at` is null for a kind without a consent.
- A sync starts in the background and covers every account of the connection.
- The sync limit is four calls in 24 hours per connection, which is four per account.
  The fifth call answers `429 rate_limited` with `Retry-After`.
- When a bank rate limits a sync run, the connection remembers the wait the bank asked for.
  Until it passes, a sync call answers `429 rate_limited`.
  `Retry-After` is the later of that wait and the 24 hour window wait.
- Import takes `multipart/form-data`. The part `file` holds a CSV or CAMT.053 file.
- The optional part `account_id` holds an account UUID.
  Send it when the file names no account, otherwise the import answers `400 invalid_argument`.
- A row the file changed counts in `imported`. A row that stays unchanged counts in `skipped`.
- Import answers `409 conflict` for a connection that is not of kind `file_import`.

## Enable Banking

Implemented by #7. A bank is linked in three steps: create a connection, authorise it, finish it.

| Method | Path                                     | Request | Response                         |
| ------ | ---------------------------------------- | ------- | -------------------------------- |
| GET    | `/api/v1/enablebanking/banks?country=DE` | none    | `{"items":[{"name","country"}]}` |

- `country` is required. It is two upper case letters, otherwise the call answers
  `400 invalid_argument`.
- A connection of kind `enablebanking` starts as `pending`, see Provider connections.
- `POST .../authorisation` needs a connection of kind `enablebanking` with status `pending` or
  `expired`. Any other connection answers `409 conflict`.
- The API stores a random state with an expiry of 15 minutes and answers the bank `url`.
  The SPA sends the operator to that `url`.
- The callback URL comes from the environment setting `ENABLEBANKING_CALLBACK_URL`.
  It is `https`, or `http` for a loopback host. The default is the SPA root
  `https://finance.ostendorf.cloud/`. The sandbox application uses a different URL.
  The SPA reads `state` and `code` from the query and calls `POST .../authorisation/finish`.
  No endpoint answers the bank redirect.
- `finish` answers `400 invalid_argument` for a state that is unknown, expired or different.
- `finish` also answers `400 invalid_argument` when the bank did not authorise the access.
  The bank returned a session whose status is not authorised.
- `finish` answers `409 conflict` for a connection without a started authorisation.
- All three routes answer `503 unavailable` when Enable Banking is not configured.
  The check runs before any other check, so it wins over `400` and `409`.
- All three routes answer `502 bad_gateway` when a call to the Enable Banking API fails.
  This covers the bank list, the start of the authorisation and the session exchange.
  It also covers an answer without a bank `url` or without a session id.
  Each call has a timeout of 20 seconds, which also answers `502`.
- `POST .../authorisation` answers `400 invalid_argument` for a bank name that is not listed
  for the country. It checks this after the bank list call.
- A `502` carries no cause. The cause reaches the log only.
- On success `finish` answers `200` with the connection. Its status is `active` and
  `consent_expires_at` is set.
- No response carries a session id, the state of a stored authorisation, a token or an IBAN.

## Accounts

Implemented by #4.

| Method | Path                    | Request                             | Response         |
| ------ | ----------------------- | ----------------------------------- | ---------------- |
| GET    | `/api/v1/accounts`      | none                                | list of accounts |
| POST   | `/api/v1/accounts`      | account without `id`                | `201` account    |
| GET    | `/api/v1/accounts/{id}` | none                                | account          |
| PATCH  | `/api/v1/accounts/{id}` | `name`, `share_percent`, `archived` | account          |

- An account is
  `{"id","connection_id","name","currency","kind","share_percent","archived"}`.
- `kind` is one of `checking`, `savings`, `card`, `depot`, `wallet`, `prepaid`, `cash`, `other`.
- `share_percent` is a decimal string from `"0.01"` to `"100"`. The default answers as `"100.00"`.
- Only that share of an account enters the statistics.
- The ledger keeps the full amounts. The share applies when statistics are computed.

## Balances

Implemented by #4.

| Method | Path                             | Request                         | Response         |
| ------ | -------------------------------- | ------------------------------- | ---------------- |
| GET    | `/api/v1/accounts/{id}/balances` | query `from`, `to`              | list of balances |
| POST   | `/api/v1/accounts/{id}/balances` | `{"amount","currency","as_of"}` | `201` balance    |

- A balance is `{"id","account_id","amount","currency","as_of","source"}`.
- `from` and `to` are dates as `YYYY-MM-DD`. Both are optional and inclusive, on `as_of`.
- The list is ordered by `as_of`, oldest first.
- `source` is `provider` or `manual`.
- A balance of a `balance_only` account also carries `unexplained`, a decimal string.
  It is the part of the change since the previous balance that no transaction explains.
- The oldest balance of the account has no previous balance and omits the field.
  Balances of other accounts omit it too.
- `unexplained` reads every balance and transaction of the account, so `from` and `to` do not
  change it.
- A `POST` needs an account whose connection is of kind `manual` or `balance_only`.
- Any other account answers `409 conflict`. Its balances come from the provider.

## Transactions

The read routes and the manual entry routes (`POST`, `DELETE`, patch of a manual transaction's
own fields) are implemented by #4. The patch of category, project, tax flag and tags is
implemented by #5.

| Method | Path                                 | Request                                            | Response             |
| ------ | ------------------------------------ | -------------------------------------------------- | -------------------- |
| GET    | `/api/v1/transactions`               | filter query, see below                            | list of transactions |
| GET    | `/api/v1/transactions/{id}`          | none                                               | transaction          |
| PATCH  | `/api/v1/transactions/{id}`          | `category_id`, `project_id`, `tax_flag`, `tag_ids` | transaction          |
| POST   | `/api/v1/accounts/{id}/transactions` | transaction without `id` and `source`              | `201` transaction    |
| DELETE | `/api/v1/transactions/{id}`          | none                                               | `204`                |

- Filters: `account_id`, `category_id`, `project_id`, `tag_id`, `status`, `from`, `to`,
  `min_amount`, `max_amount`, `tax_flag`, `q` (text search in creditor, debtor and remittance).
- `from` and `to` are dates as `YYYY-MM-DD`, inclusive, on the booking date.
- `min_amount` and `max_amount` are signed decimal strings, inclusive.
- The filter `tax_flag` is `true` or `false`. `true` keeps flagged transactions, `false` the rest.
  A value that Go `strconv.ParseBool` rejects answers `400 invalid_argument`.
  It also accepts `1`, `t`, `TRUE`, `0` and the like.
- The list is ordered by booking date, newest first, then by id descending.
  A transaction without a booking date comes last.
- A transaction is
  `{"id","account_id","status","amount","currency","creditor","debtor","remittance","bank_code",
  "external_id","booking_date","value_date","category_id","project_id","tax_flag",
  "manual_fields","tag_ids","source"}`.
- `source` is `provider` or `manual`. `tag_ids` is a list of tag ids.
- `manual_fields` lists the fields a user set by a patch: `category_id`, `project_id`, `tax_flag`.
- `status` is `booked` or `pending`.
- The raw payload is never part of the response.
- `tax_flag` is null or `{"tax_year": 2026, "note": ""}`.
- A patch sets only the fields it names and adds them to `manual_fields`.
- A patch with `null` clears the field and removes it from `manual_fields`.
- A transaction belongs to zero or one project.
- A `POST` needs an account whose connection is of kind `manual` or `balance_only`.
  Any other account answers `409 conflict`.
- A manual transaction has `source` `manual`. Its patch may also change amount, currency,
  creditor, debtor, remittance, status and the dates.
- `DELETE` removes a manual transaction only. A provider transaction answers `409 conflict`.
- On a `balance_only` account, creating a transaction explains a balance change.
- For a provider transaction the amount, the dates and the parties are read only.
  They come from the provider.

## Categories

Implemented by #5.

| Method | Path                      | Request                | Response           |
| ------ | ------------------------- | ---------------------- | ------------------ |
| GET    | `/api/v1/categories`      | none                   | list of categories |
| POST   | `/api/v1/categories`      | `{"name","parent_id"}` | `201` category     |
| PATCH  | `/api/v1/categories/{id}` | `name`, `parent_id`    | category           |
| DELETE | `/api/v1/categories/{id}` | none                   | `204`              |

- A category is `{"id","name","parent_id"}`.
- A delete of a used category answers `409 conflict`.

## Tags

Implemented by #5. Tags are set on a transaction through its patch with `tag_ids`.

| Method | Path                | Request    | Response     |
| ------ | ------------------- | ---------- | ------------ |
| GET    | `/api/v1/tags`      | none       | list of tags |
| POST   | `/api/v1/tags`      | `{"name"}` | `201` tag    |
| DELETE | `/api/v1/tags/{id}` | none       | `204`        |

- A tag is `{"id","name"}`. A name is unique per tenant. A duplicate answers `409 conflict`.
- Deleting a tag removes it from its transactions.

## Projects

Implemented by #5.

| Method | Path                    | Request                        | Response         |
| ------ | ----------------------- | ------------------------------ | ---------------- |
| GET    | `/api/v1/projects`      | none                           | list of projects |
| POST   | `/api/v1/projects`      | `{"name","budget","currency"}` | `201` project    |
| GET    | `/api/v1/projects/{id}` | none                           | project          |
| PATCH  | `/api/v1/projects/{id}` | `name`, `budget`, `archived`   | project          |
| DELETE | `/api/v1/projects/{id}` | none                           | `204`            |

- A project is `{"id","name","budget","currency","total_cost","archived"}`.
- `total_cost` is the cost of its booked transactions in the project currency, as a decimal string.
  An expense counts positive and a refund lowers it. A net negative value is a net credit.
  Every positive amount of the project counts as a refund, whatever its creditor.
- `budget` is optional and null when unset.
- Deleting a project unassigns its transactions.

## Rules

Implemented by #5. A rule sets category, project and tax flag on matching transactions.

| Method | Path                  | Request                              | Response      |
| ------ | --------------------- | ------------------------------------ | ------------- |
| GET    | `/api/v1/rules`       | none                                 | list of rules |
| POST   | `/api/v1/rules`       | rule without `id`                    | `201` rule    |
| PATCH  | `/api/v1/rules/{id}`  | any rule field                       | rule          |
| DELETE | `/api/v1/rules/{id}`  | none                                 | `204`         |
| POST   | `/api/v1/rules/apply` | `{"rule_id"}` or empty for all rules | `{"updated"}` |

- A rule is `{"id","match","category_id","project_id","tax_flag","priority"}`.
- `match` holds optional `creditor`, `debtor`, `remittance_contains`, `min_amount` and
  `max_amount`. All set fields must match.
- A lower `priority` runs first. A rule never sets a field listed in the
  transaction's `manual_fields`.

## Tax

Implemented by #5.

| Method | Path                        | Request | Response                         |
| ------ | --------------------------- | ------- | -------------------------------- |
| GET    | `/api/v1/tax/{year}`        | none    | list of tax flagged transactions |
| GET    | `/api/v1/tax/{year}/export` | none    | `text/csv`                       |

- The list uses the transaction shape and the list rules above.
- The export is a CSV with a header row and one line per flagged transaction.
- The CSV separates fields with a comma and quotes a field that holds a comma, a quote or a newline.
- Amounts in the CSV use a dot as decimal separator.

## Statistics

Implemented by #5. It covers leftover, trend, spending by category and subscriptions.
Every figure counts only the share percent of each account.

| Method | Path                          | Query                 | Response                   |
| ------ | ----------------------------- | --------------------- | -------------------------- |
| GET    | `/api/v1/stats/leftover`      | `month` (`YYYY-MM`)   | monthly leftover           |
| GET    | `/api/v1/stats/trend`         | `from`, `to` (months) | leftover per month         |
| GET    | `/api/v1/stats/categories`    | `from`, `to`          | spending by category       |
| GET    | `/api/v1/stats/subscriptions` | none                  | detected recurring charges |

- Leftover is `{"month","currency","income","fixed_costs","spent","leftover"}`.
- Leftover is income minus fixed costs minus spent. It is a query, never stored.
- `income` is the sum of the booked positive transactions that are not refunds.
- `fixed_costs` and `spent` are positive amounts. A negative transaction is a fixed cost when it
  belongs to a detected recurring charge, otherwise it counts in `spent`.
- A refund lowers `fixed_costs` when its charge is a recurring charge, otherwise `spent`.
  The sum can turn negative, which is a net credit.
- The running month also counts in `fixed_costs` every detected recurring charge that is due in
  the month and not booked yet. Leftover of the running month subtracts all detected fixed
  costs, booked or still expected.
- `month` and the trend `from` and `to` are required and take `YYYY-MM`.
  A reversed range or one over 60 months answers `400 invalid_argument`.
- The trend answers `{"items": [leftover, ...]}`, one entry per month, oldest first.
- Spending by category answers `{"items": [{"category_id","amount","currency"}]}`,
  largest amount first. `category_id` is null for spending without a category.
- `from` and `to` of `/stats/categories` are required and inclusive. Each takes `YYYY-MM-DD`
  or `YYYY-MM`. A month stands for its first day in `from` and its last day in `to`.
- The category `amount` counts an expense as positive. A refund lowers the amount of its own
  category. Income is left out. A net negative amount is a net credit.
- A subscription is `{"creditor","amount","currency","interval","last_booking_date"}`.
- `interval` is `monthly`, `quarterly` or `yearly`.
