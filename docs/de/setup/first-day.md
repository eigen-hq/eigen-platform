> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Einrichten

Dein Konto, deine Apps, Backups und Mail. Danach läuft es von selbst.

## Dein Konto

1. Öffne den Link aus der Installation.
2. Gib deinen Namen ein und eine Mailadresse, die heute schon funktioniert und nicht auf dieser Installation liegt, etwa die bei deinem bisherigen Anbieter. Dorthin gehen Warnungen.
3. Verbinde eine Authenticator-App auf deinem Handy, etwa Google Authenticator oder 2FAS, und wähle ein Passwort.

## Deine Apps

Du kommst von einem anderen Server mit Eigen? Klicke auf **Erst mal umsehen** und [hol alles herein](https://get.eigen-platform.com/docs/de/guide/move-or-leave.md).

Sag in einem Satz, was deine Firma macht, zum Beispiel: „Wir sind eine Tischlerei mit 12 Leuten, schreiben Angebote und brauchen einen Ort für Dateien.“ Du bekommst eine Liste passender Apps. Lass weg, was du nicht willst, und sag Ja. Sie werden installiert, während du weitermachst.

Danach geht es um drei Zugänge, die nur du hast. Jeden kannst du überspringen und später nachholen.

| | |
|---|---|
| KI-Modell | Damit die Agenten Probleme untersuchen und dir antworten ([auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)) |
| Backups | Ein Speicherort außerhalb des Servers ([was geht](https://get.eigen-platform.com/docs/de/guide/backups.md)) |
| Mail | Für Einladungen und Warnungen. Deine Mailadresse und ihr Passwort reichen. Gmail und manche andere wollen ein App-Passwort, das du in den Einstellungen deines Postfachs erstellst ([Mail](https://get.eigen-platform.com/docs/de/guide/mail.md)). Lieber der eigene Mailserver? Überspring das |

## Bevor echte Daten hineinkommen

1. **Leg den Speicherort für Backups fest.** Ohne ihn wird nichts gesichert.
2. **Lade das Notfallblatt herunter**: Backups, **Etwas wiederherstellen**, **Alles**, **Herunterladen**. Mit dieser einen Seite holst du alles zurück, wenn der Server verloren ist. Bewahre sie außerhalb des Servers auf, etwa ausgedruckt im Safe und auf einem USB-Stick. Nicht nur in einer Passwort-App auf diesem Server: Die wäre dann auch weg. Du hast den Speicherort gewechselt? Lade ein neues herunter.
3. **Probier es einmal aus.** Installiere eine kleine App, [sichere sie](https://get.eigen-platform.com/docs/de/guide/backup-now.md), [stell sie wieder her](https://get.eigen-platform.com/docs/de/guide/restore.md), entferne sie.

## Eigenen Mailserver einschalten

Nur, wenn du [Mail vorbereitet](https://get.eigen-platform.com/docs/de/setup/mail.md) hast:

1. Öffne in der Console Mail, dann **Adresse und Versand**. Trage SPF, DKIM und DMARC aus **Einträge deiner Domain** bei deinem Domain-Anbieter ein. Sobald ein Eintrag wirkt, steht dort **Eingetragen**.
2. Klicke auf **Eigenen Server nehmen**.
3. [Gib allen ein Postfach](https://get.eigen-platform.com/docs/de/guide/mailboxes.md).
4. Sollen die Adressen auf eine andere Domain enden als die Installation, etwa `@example.com`? [Wechsle zu dieser Domain](https://get.eigen-platform.com/docs/de/guide/mail-domain.md). Sie hat eigene Einträge für SPF, DKIM und DMARC.
5. Ändere danach MX, den Eintrag, der sagt, wohin Mail an deine Domain geht. Deine Domain hat schon einen, den deines bisherigen Anbieters: Schreib ihn auf und **ersetze** ihn. Steht ein zweiter daneben, verteilt sich eure Mail auf beide. Für die Domain selbst ist der Name `@` oder leer.

> [!WARNING]
> Ab dem MX-Eintrag kommt alle Mail an deine Domain hier an und nicht mehr beim bisherigen Anbieter. Was dort schon liegt, kommt nicht von selbst mit. Von Microsoft 365 und Google Workspace [holt Eigen es herüber](https://get.eigen-platform.com/docs/de/guide/move-your-company.md). Bei jedem anderen Anbieter richten alle beide Postfächer in einem Mailprogramm wie Outlook oder Thunderbird ein und ziehen die alten Ordner hinüber. Kündige die alten Postfächer erst danach.

## Dein Team

[Füge alle auf einmal hinzu](https://get.eigen-platform.com/docs/de/guide/people.md): Namen und Adressen aus einer Mail oder Liste einfügen. Mach noch jemanden zum Admin, damit nicht alles an dir hängt.

Mails und Dateien liegen bei Microsoft 365 oder Google Workspace? [Mit der Firma umziehen](https://get.eigen-platform.com/docs/de/guide/move-your-company.md).

## Ab jetzt

Updates, Backups und Reparaturen laufen von selbst. Braucht etwas dich, bekommst du eine Mail. Alles andere fragst du in der Console, oder du [verbindest deinen eigenen Assistenten](https://get.eigen-platform.com/docs/de/guide/assistant.md).

| Wenn | |
|---|---|
| Jemand anfängt | [Person hinzufügen](https://get.eigen-platform.com/docs/de/guide/people.md) |
| Jemand geht | [Person entfernen](https://get.eigen-platform.com/docs/de/guide/remove-person.md) |
| Jemand sich nicht anmelden kann oder das Handy weg ist | [So hilfst du](https://get.eigen-platform.com/docs/de/guide/account-help.md) |
| Eine App nicht funktioniert | [Reparieren](https://get.eigen-platform.com/docs/de/guide/app-problems.md) |
| Etwas gelöscht wurde | [Wiederherstellen](https://get.eigen-platform.com/docs/de/guide/restore.md) |
| Eine App sich gerade nicht ändern darf | [Auf ihrer Version halten](https://get.eigen-platform.com/docs/de/guide/updates.md) |
| Die Console nicht aufgeht | [Was du zuerst tust](https://get.eigen-platform.com/docs/de/guide/app-problems.md) |
| Der Server weg ist | [Alles wiederherstellen](https://get.eigen-platform.com/docs/de/guide/lost-cell.md), mit dem Notfallblatt |
