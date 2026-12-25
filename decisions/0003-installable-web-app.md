---
status: accepted
date: 2026-12-25
---

# Installable web app

## Context

People want fintrack on a phone like an app, with a message when a bank consent ends or a sync keeps failing. Every operator runs an installation at an address of their own.

## Options

- A native app: a second codebase. Push on an iPhone needs an Apple membership, and one sender would serve every installation.
- A Tauri shell around the web app: push still needs the Apple membership, and the shell needs the address of each installation.
- An installable web app with web push.

## Decision

The web app is installable and sends web push with a VAPID pair of each installation. Its service worker shows notifications and nothing else: no `fetch` handler and no cache, so no bank data stays on the device.

## Consequences

- One codebase serves the browser, the phone and the computer, at the address of every operator.
- No Apple membership and no store is needed.
- An iPhone gets push only after the person added the app to the Home Screen.
- The app does not work without a connection.
