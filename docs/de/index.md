---
title: Cashflut
description: Eine selbst betriebene Finanzübersicht für dich und deinen Haushalt, gespeist aus deiner eigenen Anwendung bei Enable Banking.
icon: lucide:house
---


Cashflut zeigt Bankkonten, Kontostände, gebuchte und vorgemerkte Umsätze der Menschen, die du hineinlässt. Jede Person verbindet ihre Banken über eine eigene Anwendung bei Enable Banking. In einem Haushalt teilen die Mitglieder ausgewählte Konten und teilen den Kontostand in Prozent auf. Der Quelltext ist unter der Elastic License 2.0 verfügbar (source available).

- [Cashflut starten](/getting-started/run-cashflut), mit Compose auf deinem Rechner.
- [Mit Helm installieren](/getting-started/install-with-helm), auf einem Kubernetes-Cluster.
- [Eine Bank verbinden](/guides/connect-a-bank) und [ein Konto teilen](/guides/share-an-account).
- Lies über [Haushalt und Anteile](/concepts/households-and-shares) und über die [gespeicherten Daten](/concepts/data-at-rest).
- Schlage [Einstellungen](/reference/settings), [Befehle](/reference/commands) und die [API](/api) nach.

## Grenzen

- Cashflut liest nur und führt keine Zahlungen aus.
- Niemand kann sich selbst registrieren. Der Betreiber trägt die E-Mail-Adressen ein, die sich anmelden können.
- Cashflut verschickt keine E-Mail, eine Einladung siehst du nach der Anmeldung.
- Die Felder, die Cashflut von einer Bank liest, sind noch nie gegen die echte API von Enable Banking gelaufen. Die Tests nutzen eine Attrappe.
- Es ist nicht bestätigt, dass Enable Banking eine Weiterleitungsadresse auf `localhost` oder ohne HTTPS annimmt.
