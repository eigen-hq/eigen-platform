---
title: "Einrichten"
summary: "Dein Konto, deine Apps, Backups und Mail. Danach läuft es von selbst."
---

## Dein Konto

1. Öffne den Link aus der Installation.
2. Gib deinen Namen ein und eine Mailadresse, die heute schon funktioniert, etwa die bei deinem bisherigen Anbieter. Dorthin gehen Warnungen.
3. Verbinde eine Authenticator-App auf deinem Handy und wähle ein Passwort.

## Deine Apps

Sag in einem Satz, was deine Firma macht. Du bekommst eine Liste passender Apps. Lass weg, was du nicht willst, und sag Ja.

<!-- shot: setup -->

Danach geht es um drei Zugänge, die nur du hast. Jeder kann warten.

| | |
|---|---|
| KI-Modell | Damit die Agenten Probleme untersuchen und dir antworten. [Auswählen](../../guide/de/models.md) |
| Backups | Ein Speicherort außerhalb des Servers. [Was geht](../../guide/de/backups.md) |
| Mail | Ein Postfach, das Einladungen und Warnungen verschickt. [Einzelheiten](../../guide/de/mail.md) |

<details>
<summary>Du kommst von einem anderen Server mit Eigen</summary>

Du hast den Code der alten eingegeben? Melde dich an wie bisher, alles kommt von selbst. Mit einem Export klickst du auf **Erst mal umsehen** und [holst alles herein](../../guide/de/move-or-leave.md).

</details>

<details>
<summary>Mein Postfach lehnt das Passwort ab</summary>

Meldest du dich dort mit zweitem Faktor an, lege in den Einstellungen deines Postfachs ein App-Passwort an und nimm das. Lieber ein eigener Mailserver? Überspring das hier.

</details>

## Bevor echte Daten hineinkommen

1. **Leg den Speicherort für Backups fest.** Ohne ihn wird nichts gesichert, und Apps mit Daten bekommen keine Updates.
2. **Lade das Notfallblatt herunter**: Backups, **Etwas wiederherstellen**, **Alles**, **Herunterladen**. Es holt alles zurück, wenn der Server verloren ist. Bewahre es also woanders auf, etwa ausgedruckt im Safe.
3. **Probier es einmal aus.** Installiere eine kleine App, [sichere sie](../../guide/de/backup-now.md), [stell sie wieder her](../../guide/de/restore.md), entferne sie.

<details>
<summary>Wo das Blatt liegen soll, und wann du ein neues brauchst</summary>

Zum Beispiel auf Papier und auf einem USB-Stick. Nicht nur in einer Passwort-App auf diesem Server: Die wäre dann auch weg. Du hast den Speicherort gewechselt? Lade ein neues Blatt herunter.

</details>

## Eigener Mailserver

Nur, wenn du [Mail vorbereitet](mail.md) hast:

1. Öffne in der Console Mail, dann **Adresse und Versand**. Trage SPF, DKIM und DMARC aus **Einträge deiner Domain** beim Domain-Anbieter ein: Sie beweisen, dass deine Mails wirklich von dir sind. **Zeig mir, wie ich sie eintrage** nennt jeden Wert zum Kopieren. Gibt es schon einen SPF-Eintrag? Ergänze ihn, erstelle nie einen zweiten. Sobald ein Eintrag wirkt, steht dort **Eingetragen**.
2. Klicke auf **Eigenen Server nehmen**.
3. [Gib allen ein Postfach](../../guide/de/mailboxes.md).
4. **Ersetze** den MX-Eintrag deiner Domain durch den aus der Console. Schreib dir den alten vorher auf.

> [!WARNING]
> Ab dem neuen MX-Eintrag kommt alle Mail hier an. Was beim bisherigen Anbieter liegt, bleibt dort. Hol es herüber, bevor du kündigst.

<details>
<summary>Unsere Adressen enden auf eine andere Domain als die Installation</summary>

Etwa auf `@example.com`, während Eigen unter `cloud.example.com` läuft: [Wechsle zu dieser Domain](../../guide/de/mail-domain.md), bevor du MX änderst. Sie hat eigene Einträge für SPF, DKIM und DMARC.

</details>

<details>
<summary>Was bei MX einzutragen ist</summary>

MX sagt, wohin Mail an deine Domain geht. Der Name ist `@` oder leer, für die Domain selbst. Deine Domain hat schon einen: Ersetze ihn. Steht ein zweiter daneben, verteilt sich eure Mail auf beide.

</details>

<details>
<summary>So kommen alte Mails mit</summary>

- Von Microsoft 365 und Google Workspace [holt Eigen sie herüber](../../guide/de/move-your-company.md).
- Bei jedem anderen Anbieter richten alle beide Postfächer in einem Mailprogramm wie Outlook oder Thunderbird ein und ziehen die alten Ordner hinüber.

</details>

## Dein Team

[Füge alle auf einmal hinzu](../../guide/de/people.md): Namen und Adressen aus einer Mail oder Liste einfügen. Mach noch jemanden zum Admin: Verlierst du dein Handy, lässt dich ohne den Server nur ein anderer Admin wieder hinein.

## Ab jetzt

Alles läuft von selbst. Braucht etwas dich, bekommst du eine Mail. Alles andere fragst du in der Console, oder du [verbindest deinen eigenen Assistenten](../../guide/de/assistant.md).

| Wenn | |
|---|---|
| Jemand anfängt | [Person hinzufügen](../../guide/de/people.md) |
| Jemand geht | [Person entfernen](../../guide/de/remove-person.md) |
| Jemand sich nicht anmelden kann oder das Handy weg ist | [So hilfst du](../../guide/de/account-help.md) |
| Eine App nicht funktioniert | [Reparieren](../../guide/de/app-problems.md) |
| Etwas gelöscht wurde | [Wiederherstellen](../../guide/de/restore.md) |
| Eine App sich gerade nicht ändern darf | [Auf ihrer Version halten](../../guide/de/updates.md) |
| Die Console nicht aufgeht | [Was du zuerst tust](../../guide/de/app-problems.md) |
| Der Server weg ist | [Alles wiederherstellen](../../guide/de/lost-cell.md), mit dem Notfallblatt |
