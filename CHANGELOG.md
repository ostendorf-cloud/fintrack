# Changelog

## [v0.9.1](https://github.com/ostendorf-cloud/cashflut/compare/v0.9.0...v0.9.1) (2027-01-02)

### Bug Fixes

- repair faults from the second app walkthrough ([#109](https://github.com/ostendorf-cloud/cashflut/pull/109))

## [v0.9.0](https://github.com/ostendorf-cloud/cashflut/compare/v0.8.0...v0.9.0) (2027-01-02)

### Features

- count from salary to salary and include what is still to come ([#106](https://github.com/ostendorf-cloud/cashflut/pull/106))

### Bug Fixes

- **app:** wrap switches and wait for transitions at 200 % text size ([#108](https://github.com/ostendorf-cloud/cashflut/pull/108))
- **deps:** use @ostendorf-cloud/ui 0.21.1 for Cloudflare privacy text ([#107](https://github.com/ostendorf-cloud/cashflut/pull/107))
- **app:** separate settings rows and correct the word for a due date ([#104](https://github.com/ostendorf-cloud/cashflut/pull/104))

## [v0.8.0](https://github.com/ostendorf-cloud/cashflut/compare/v0.7.0...v0.8.0) (2027-01-01)

### Features

- **rules:** restrict a rule to expenses or income ([#100](https://github.com/ostendorf-cloud/cashflut/pull/100))
- **app:** update contracts, household, and settings ([#97](https://github.com/ostendorf-cloud/cashflut/pull/97))
- show combined totals in euros ([#99](https://github.com/ostendorf-cloud/cashflut/pull/99))
- **household:** let members choose how to count household activity ([#95](https://github.com/ostendorf-cloud/cashflut/pull/95))

### Bug Fixes

- **app:** measure the layout of every page and repair the faults ([#103](https://github.com/ostendorf-cloud/cashflut/pull/103))
- **household:** show unambiguous settlement payments ([#102](https://github.com/ostendorf-cloud/cashflut/pull/102))
- **landing:** show the note on consumer dispute resolution ([#101](https://github.com/ostendorf-cloud/cashflut/pull/101))
- **projects:** keep the household selected when returning ([#98](https://github.com/ostendorf-cloud/cashflut/pull/98))
- widen app pages and correct linked accounts and bank payments ([#92](https://github.com/ostendorf-cloud/cashflut/pull/92))

### Performance

- **db:** match recurring transfers once per page ([#94](https://github.com/ostendorf-cloud/cashflut/pull/94))

## [v0.7.0](https://github.com/ostendorf-cloud/cashflut/compare/v0.6.0...v0.7.0) (2026-12-31)

### Breaking Changes

- **connections:** manage separate provider accounts and accesses ([#87](https://github.com/ostendorf-cloud/cashflut/pull/87))
- **transactions:** show booking details and link recurring payments ([#85](https://github.com/ostendorf-cloud/cashflut/pull/85))

### Features

- **reports:** redesign reports and planning pages ([#91](https://github.com/ostendorf-cloud/cashflut/pull/91))
- **app:** redesign overview, transactions, categories and account ([#90](https://github.com/ostendorf-cloud/cashflut/pull/90))
- **contracts:** share recurring rows and details ([#89](https://github.com/ostendorf-cloud/cashflut/pull/89))
- **accounts:** group and arrange accounts ([#88](https://github.com/ostendorf-cloud/cashflut/pull/88))
- **forecast:** schedule confirmed income alongside contracts ([#86](https://github.com/ostendorf-cloud/cashflut/pull/86))
- **app:** adopt inline sign-in and shared page frames ([#84](https://github.com/ostendorf-cloud/cashflut/pull/84))
- **household:** support people without sign-in ([#82](https://github.com/ostendorf-cloud/cashflut/pull/82))

## [v0.6.0](https://github.com/ostendorf-cloud/cashflut/compare/v0.5.0...v0.6.0) (2026-12-29)

### Breaking Changes

- apply confident model categories and add sorting page ([#80](https://github.com/ostendorf-cloud/cashflut/pull/80))
- **repayments:** count repayments against purchases ([#79](https://github.com/ostendorf-cloud/cashflut/pull/79))
- add overview page, recurring income and custom schedules ([#70](https://github.com/ostendorf-cloud/cashflut/pull/70))
- **auth:** move sign-in and account management to accounts-go ([#59](https://github.com/ostendorf-cloud/cashflut/pull/59))
- **ai:** add personal and household model settings ([#49](https://github.com/ostendorf-cloud/cashflut/pull/49))

### Features

- estimate tax on future interest payouts ([#76](https://github.com/ostendorf-cloud/cashflut/pull/76))
- add finer spending categories and booking review ([#67](https://github.com/ostendorf-cloud/cashflut/pull/67))
- share settings, user menu, sign-in buttons and email deletion ([#65](https://github.com/ostendorf-cloud/cashflut/pull/65))
- add interest rates for savings and fixed-term deposits ([#58](https://github.com/ostendorf-cloud/cashflut/pull/58))
- show logos of banks beside accounts ([#56](https://github.com/ostendorf-cloud/cashflut/pull/56))
- read Trade Republic and Scalable Capital depots through Parqet ([#54](https://github.com/ostendorf-cloud/cashflut/pull/54))
- **landing:** localize model provider countries on the privacy page ([#46](https://github.com/ostendorf-cloud/cashflut/pull/46))

### Bug Fixes

- **deps:** update vue-router to v5.7.7 ([#77](https://github.com/ostendorf-cloud/cashflut/pull/77))
- **ci:** track Compose PostgreSQL fixtures and omit sqlc version headers ([#75](https://github.com/ostendorf-cloud/cashflut/pull/75))
- **bank:** retry termination of displaced bank sessions ([#73](https://github.com/ostendorf-cloud/cashflut/pull/73))
- **deps:** update @pinia/colada to v2.0.4 ([#72](https://github.com/ostendorf-cloud/cashflut/pull/72))
- **deps:** update minor and patch updates ([#63](https://github.com/ostendorf-cloud/cashflut/pull/63))
- **docs:** keep the base path once in hreflang links ([#57](https://github.com/ostendorf-cloud/cashflut/pull/57))
- **server:** keep address and key out of file store errors ([#53](https://github.com/ostendorf-cloud/cashflut/pull/53))
- **bank:** handle banks that send sparse account data ([#51](https://github.com/ostendorf-cloud/cashflut/pull/51))
- **docs:** open on the setup guide in the selected language ([#50](https://github.com/ostendorf-cloud/cashflut/pull/50))
- **web:** standardize Cashflut branding and simplify landing trial guidance ([#48](https://github.com/ostendorf-cloud/cashflut/pull/48))

## [v0.5.0](https://github.com/ostendorf-cloud/cashflut/compare/v0.4.0...v0.5.0) (2026-12-28)

### Features

- **web:** show the Cashflut version beside the legal links ([#45](https://github.com/ostendorf-cloud/cashflut/pull/45))

### Bug Fixes

- **accounts:** resolve bank balances by currency ([#44](https://github.com/ostendorf-cloud/cashflut/pull/44))
- **bank:** separate manual reads from unattended limits ([#42](https://github.com/ostendorf-cloud/cashflut/pull/42))

## [v0.4.0](https://github.com/ostendorf-cloud/cashflut/compare/v0.3.0...v0.4.0) (2026-12-28)

### Features

- **theme:** give Cashflut its own green primary ([#41](https://github.com/ostendorf-cloud/cashflut/pull/41))
- **ai:** require result references and support reasoning effort ([#39](https://github.com/ostendorf-cloud/cashflut/pull/39))
- **app:** explain missing accounts and offer manual entry ([#35](https://github.com/ostendorf-cloud/cashflut/pull/35))

### Bug Fixes

- **bank:** sync readable entries and retry unreadable entries ([#38](https://github.com/ostendorf-cloud/cashflut/pull/38))
- **bankstub:** complete the consent of every listed bank ([#37](https://github.com/ostendorf-cloud/cashflut/pull/37))

## [v0.3.0](https://github.com/ostendorf-cloud/cashflut/compare/v0.2.0...v0.3.0) (2026-12-27)

### Features

- **web:** sort and search banks by name or BIC ([#32](https://github.com/ostendorf-cloud/cashflut/pull/32))
- **accounts:** edit names and kinds and recognize savings accounts ([#33](https://github.com/ostendorf-cloud/cashflut/pull/33))

## [v0.2.0](https://github.com/ostendorf-cloud/cashflut/compare/v0.1.0...v0.2.0) (2026-12-27)

### Features

- describe the web app and documentation on the privacy page ([#31](https://github.com/ostendorf-cloud/cashflut/pull/31))
- name the copies at Hetzner on the privacy page ([#29](https://github.com/ostendorf-cloud/cashflut/pull/29))
- **web:** share the ui basics and one color scheme across the sites ([#25](https://github.com/ostendorf-cloud/cashflut/pull/25))

### Bug Fixes

- **web:** keep the settings error page after a language switch ([#28](https://github.com/ostendorf-cloud/cashflut/pull/28))
- **web:** set language and title on the error page ([#27](https://github.com/ostendorf-cloud/cashflut/pull/27))

## v0.1.0 (2026-12-27)

### Breaking Changes

- **chart:** add the documentation site ([#21](https://github.com/ostendorf-cloud/fintrack/pull/21))

### Features

- keep documents at contracts ([#24](https://github.com/ostendorf-cloud/fintrack/pull/24))
- add tax marks with receipts and an export per year ([#22](https://github.com/ostendorf-cloud/fintrack/pull/22))
- announce unusual and double charges, leftover and notice dates ([#20](https://github.com/ostendorf-cloud/fintrack/pull/20))
- add the landing page of Cashflut ([#19](https://github.com/ostendorf-cloud/fintrack/pull/19))
- add projects that group spending, with a budget ([#18](https://github.com/ostendorf-cloud/fintrack/pull/18))
- add savings goals and a 12-month forecast ([#16](https://github.com/ostendorf-cloud/fintrack/pull/16))
- show the net worth per currency, with depots kept by hand ([#15](https://github.com/ostendorf-cloud/fintrack/pull/15))
- answer questions about your own data with a model ([#14](https://github.com/ostendorf-cloud/fintrack/pull/14))
- suggest categories with a model the operator runs ([#13](https://github.com/ostendorf-cloud/fintrack/pull/13))
- add budgets per category for a person and a household ([#12](https://github.com/ostendorf-cloud/fintrack/pull/12))
- find recurring payments and contracts and show fixed costs ([#9](https://github.com/ostendorf-cloud/fintrack/pull/9))
- show statistics per person and per household ([#8](https://github.com/ostendorf-cloud/fintrack/pull/8))
- sort transactions into categories by rules and by hand ([#7](https://github.com/ostendorf-cloud/fintrack/pull/7))
- install the web app and send push notifications ([#6](https://github.com/ostendorf-cloud/fintrack/pull/6))
- import bank files, add manual accounts and export data ([#5](https://github.com/ostendorf-cloud/fintrack/pull/5))
- publish images, the Helm chart and the documentation site ([#4](https://github.com/ostendorf-cloud/fintrack/pull/4))
- sync on a schedule, show pending entries and warn of consent end ([#3](https://github.com/ostendorf-cloud/fintrack/pull/3))
- add the base and first slice of the finance overview ([#1](https://github.com/ostendorf-cloud/fintrack/pull/1))

### Bug Fixes

- **docs:** give each preview image more time in the build ([#23](https://github.com/ostendorf-cloud/fintrack/pull/23))

### Performance

- make statistics faster and limit them per person ([#11](https://github.com/ostendorf-cloud/fintrack/pull/11))
