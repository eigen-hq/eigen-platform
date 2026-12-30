> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Mail vorbereiten

Reverse DNS und Port 25: was das ist, ob du es brauchst und wie du es bei jedem Anbieter einstellst.

## Brauchst du das?

| Was du willst | |
|---|---|
| Postfächer wie `anna@example.com` auf dem eigenen Server | Ja, mach beide Schritte |
| Mail bleibt bei Microsoft, Google oder einem anderen Anbieter | Nein. [Weiter mit der Installation](https://get.eigen-platform.com/docs/de/setup/install.md) |
| Noch unklar | Überspring es. Du kannst es jederzeit nachholen |

Alles andere geht auch ohne: Apps, Anmeldung, Zertifikate. Einladungen und Warnungen kann Eigen über ein Postfach verschicken, das du schon hast.

## Warum Mail mehr braucht als eine Website

Jeder kann einen Server mieten und in deinem Namen Mails verschicken. Deshalb prüfen Gmail und Outlook, wer da sendet, bevor sie eine Mail annehmen:

1. Dein Server verbindet sich und sagt: „Ich bin `mail.cloud.example.com`.“
2. Die Gegenseite schlägt seine Adresse nach. Welcher Name gehört zu `203.0.113.10`?
3. Passt der Name, kommt die Mail an. Passt er nicht, landet sie im Spam oder wird abgelehnt.

Normales DNS führt vom Namen zur Adresse. Diese Abfrage geht andersherum, von der Adresse zum Namen. Daher heißt sie **Reverse DNS** (auch rDNS oder PTR-Eintrag). Dort steht der Name des Mailservers, weil nur Mailserver so geprüft werden. Browser fragen das nie ab.

Die Adresse gehört deinem Serveranbieter. Deshalb trägst du das dort ein, **nicht da, wo du die Domain gekauft hast**.

## 1. Reverse DNS setzen

Setze beim Serveranbieter den Reverse DNS der **IPv4-Adresse** auf:

```text
mail.cloud.example.com
```

Das ist `mail.` und die Domain, unter der du Eigen installierst. IPv6 braucht keinen.

**Wo du es findest.** Öffne beim Anbieter die Seite deines Servers und dort die Netzwerkeinstellungen, bei der IPv4-Adresse. Es heißt **Reverse DNS**, **rDNS**, **PTR** oder **Reverse Lookup**. Oft öffnet es ein Stift oder ein Menü neben der Adresse. Dort steht schon etwas wie `static.10.113.0.203.provider.example`: Ersetze es.

- Nicht zu finden? Der Support trägt es ein: „Bitte setzen Sie den Reverse DNS von 203.0.113.10 auf mail.cloud.example.com.“
- Abgelehnt, weil der Name nicht zum Server führt? [Verbinde zuerst die Domain](https://get.eigen-platform.com/docs/de/setup/domain.md) und versuch es dann noch einmal.

Prüfe es auf deinem Computer. Bis der neue Name erscheint, kann es etwas dauern:

```bash
nslookup 203.0.113.10
```

Die Antwort nennt `mail.cloud.example.com`. Unter Windows sind die ersten zwei Zeilen dein eigener Router, sieh darunter nach.

## 2. Port 25 öffnen

Mailserver sprechen über Port 25 miteinander. Viele Anbieter sperren ihn für ausgehende Mail, bis du fragst. So halten sie Spammer fern.

Prüfe es auf dem Server:

```bash
timeout 5 bash -c '</dev/tcp/gmail-smtp-in.l.google.com/25' 2>/dev/null && echo open || echo closed
```

Steht dort `open`, bist du fertig. Steht dort `closed`:

1. Sieh beim Anbieter in die Firewall deines Servers. Vielleicht sperrt dort eine Regel ausgehende Mail oder Port 25. Lösche sie.
2. Keine solche Regel? Schreib dem Support: „Bitte öffnen Sie den ausgehenden Port 25 für 203.0.113.10. Dort läuft der Mailserver meiner Firma. Reverse DNS ist gesetzt.“ Manche Anbieter öffnen ihn erst, wenn das Konto ein paar Wochen alt oder die erste Rechnung bezahlt ist.

Installiere solange trotzdem. Bis er offen ist, kann Eigen über ein Postfach verschicken, das du schon hast.

## Später in der Console

SPF, DKIM, DMARC und MX kommen nach der Installation. Die Console zeigt jeden Eintrag mit seinem genauen Wert: [Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md).

## Weiter

[Installieren](https://get.eigen-platform.com/docs/de/setup/install.md).
