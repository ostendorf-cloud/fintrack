---
title: Cashflut
description: A self-hosted finance overview for you and your household, fed by your own Enable Banking application.
icon: lucide:house
---


Cashflut shows bank accounts, balances, booked and pending transactions of the people you admit. Each person connects their banks with an own application at Enable Banking. In a household, members share chosen accounts and divide the balance in percent. Cashflut is source available under the Elastic License 2.0.

- [Run Cashflut](/getting-started/run-cashflut) on your machine with Compose.
- [Install with Helm](/getting-started/install-with-helm) on a Kubernetes cluster.
- [Connect a bank](/guides/connect-a-bank) and [share an account](/guides/share-an-account).
- Read about [households and shares](/concepts/households-and-shares) and about [stored data](/concepts/data-at-rest).
- Look up the [settings](/reference/settings), [commands](/reference/commands) and the [API](/api).

## Limits

- Cashflut only reads. It makes no payments.
- There is no open registration. The operator lists the email addresses that can sign in.
- Cashflut sends no email. An invitation shows up after sign-in.
- The fields that Cashflut reads from a bank have not run against the live API of Enable Banking yet. The tests use a stub.
- It is not confirmed that Enable Banking accepts a redirect address on `localhost` or without HTTPS.
