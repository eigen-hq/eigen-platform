---
title: "Mail vorbereiten"
summary: "Zwei Einstellungen, damit Gmail und Outlook Mails von deinem Server annehmen."
---

Nur für Postfächer wie `anna@example.com` auf dem eigenen Server. Unsicher? Lass eure Mail, wo sie heute ist, und [installiere](install.md). Herüberholen kannst du sie jederzeit.

## 1. Reverse DNS setzen

<!-- picture: reverse-dns -->

Gmail und Outlook lehnen Mails oft ab, wenn der Server nicht den richtigen Namen trägt. Trag ihn dort ein, wo du den **Server** mietest: Öffne dort den Server, dann Netzwerk oder IP-Adressen. Er steht neben der IPv4-Adresse und heißt auch **rDNS** oder **PTR**:

| Adresse | Reverse DNS |
|---|---|
| `203.0.113.10` | `mail.cloud.example.com` |

Dort steht schon etwas wie `static.10.113.0.203.provider.example`. Ersetze es. IPv6 braucht keinen.

<details>
<summary>Warum Mail das braucht</summary>

Jeder kann einen Server mieten und in deinem Namen Mails verschicken. Deshalb schlägt die Gegenseite nach, welcher Name zur Adresse deines Servers gehört. Es ist der Name, den dein Server genannt hat: Die Mail kommt an. Es ist ein anderer: Sie landet im Spam oder wird abgelehnt.

DNS führt vom Namen zur Adresse. Das hier geht andersherum, daher Reverse DNS. Nur Mailserver werden so geprüft, deshalb steht dort der Name von deinem. Die Adresse gehört deinem Serveranbieter. Darum trägst du ihn dort ein und nicht da, wo du die Domain gekauft hast.

</details>

<details>
<summary>Ich finde es nicht</summary>

Dann trägt ihn der Support für dich ein. Bei einem Server im Büro macht das euer Internetanbieter.

```text
Bitte setzen Sie den Reverse DNS von 203.0.113.10 auf mail.cloud.example.com.
```

</details>

<details>
<summary>Es wird abgelehnt</summary>

Meist, weil der Name noch nicht zum Server führt. [Verbinde zuerst die Domain](domain.md) und versuch es dann noch einmal.

</details>

<details>
<summary>Prüfen</summary>

Auf deinem Computer. Bis der neue Name erscheint, kann es etwas dauern:

```bash
nslookup 203.0.113.10
```

Unter Windows sind die ersten zwei Zeilen dein eigener Router. Sieh darunter nach.

</details>

## 2. Port 25 öffnen

Dein Server verschickt Mails über Port 25. Viele Anbieter sperren ihn bei neuen Servern. Prüfe es auf dem Server:

```bash
timeout 5 bash -c '</dev/tcp/gmail-smtp-in.l.google.com/25' 2>/dev/null && echo open || echo closed
```

`open`? Dann bist du fertig.

`closed`? Schreib dem Support deines Serveranbieters:

```text
Bitte öffnen Sie den ausgehenden Port 25 für 203.0.113.10. Dort läuft der Mailserver meiner Firma. Reverse DNS ist gesetzt.
```

Installiere solange. Bis er offen ist, kann Eigen über ein Postfach verschicken, das du schon hast.

<details>
<summary>Er sagt, der Port ist offen</summary>

Entferne in der Firewall deines Servers eine Regel, die ausgehende Mails sperrt.

</details>

<details>
<summary>Er lehnt ab</summary>

Manche öffnen ihn erst nach der ersten bezahlten Rechnung oder wenn das Konto ein paar Wochen alt ist. Frag, was fehlt.

</details>

SPF, DKIM, DMARC und MX kommen nach der Installation. Die Console zeigt jeden Eintrag mit seinem Wert: [Mailversand einrichten](../../guide/de/mail.md).
