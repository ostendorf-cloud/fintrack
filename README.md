<div align="center">

<h1>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/wordmark-dark.svg">
    <img src=".github/assets/wordmark.svg" alt="Cashflut" height="48">
  </picture>
</h1>

**Self-hosted finance overview for your bank accounts and your household**

[![License](https://img.shields.io/badge/license-Elastic--2.0-00656e?style=flat-square&labelColor=24292f)](LICENSE)
[![CI](https://img.shields.io/github/actions/workflow/status/ostendorf-cloud/cashflut/check.yaml?label=CI&style=flat-square&labelColor=24292f)](https://github.com/ostendorf-cloud/cashflut/actions/workflows/check.yaml)
[![Scorecard](https://img.shields.io/ossf-scorecard/github.com/ostendorf-cloud/cashflut?label=scorecard&style=flat-square&labelColor=24292f&color=00656e)](https://scorecard.dev/viewer/?uri=github.com/ostendorf-cloud/cashflut)

**[🤝 Contributing](CONTRIBUTING.md)** · **[🔒 Security](SECURITY.md)**

</div>

---

## ✨ What it is

Cashflut is a self-hosted, source available finance overview for people you admit by email address. Each person connects their banks with an own [Enable Banking](https://enablebanking.com/) application and sees accounts, balances and transactions. A household shows the accounts its members assign to it, with a share per member.

## 🚀 Run it locally

```sh
task up
```

It starts PostgreSQL, the API, the web app and stubs for sign-in and bank. Open <http://localhost:3000>. [Getting started](docs/01.getting-started/1.run-cashflut.md) has the steps.

## ☸️ Install with Helm

A release has signed images for amd64 and arm64 and a Helm chart as OCI. The guide [Install with Helm](docs/01.getting-started/2.install-with-helm.md) has the steps.

## 📚 Documentation

The documentation is in [docs/](docs/index.md) and in German in [docs/de/](docs/de/index.md).

## 🛠️ Development

Run `task setup` once, then `task check` before every push. [CONTRIBUTING.md](CONTRIBUTING.md) has the rest.
