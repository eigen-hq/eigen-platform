> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Einrichten

Dein Konto, deine Apps, Backups und Mail. Danach läuft es von selbst.

## Dein Konto

1. Öffne den Link aus der Installation.
2. Gib deinen Namen ein und eine Mailadresse, die heute schon funktioniert, etwa die bei deinem bisherigen Anbieter. Dorthin gehen Warnungen.
3. Verbinde eine Authenticator-App auf deinem Handy und wähle ein Passwort.

## Deine Apps

Sag in einem Satz, was deine Firma macht. Du bekommst eine Liste passender Apps. Lass weg, was du nicht willst, und sag Ja.

Danach geht es um drei Zugänge, die nur du hast. Jeder kann warten.

| | |
|---|---|
| KI-Modell | Damit die Agenten Probleme untersuchen und dir antworten. [Auswählen](https://get.eigen-platform.com/docs/de/guide/models.md) |
| Backups | Ein Speicherort außerhalb des Servers. [Was geht](https://get.eigen-platform.com/docs/de/guide/backups.md) |
| Mail | Ein Postfach, das Einladungen und Warnungen verschickt. [Einzelheiten](https://get.eigen-platform.com/docs/de/guide/mail.md) |

**Du kommst von einem anderen Server mit Eigen**

Du hast den Code der alten eingegeben? Melde dich an wie bisher, alles kommt von selbst. Mit einem Export klickst du auf **Erst mal umsehen** und [holst alles herein](https://get.eigen-platform.com/docs/de/guide/move-or-leave.md).

**Mein Postfach lehnt das Passwort ab**

Meldest du dich dort mit zweitem Faktor an, lege in den Einstellungen deines Postfachs ein App-Passwort an und nimm das. Lieber ein eigener Mailserver? Überspring das hier.

## Bevor echte Daten hineinkommen

1. **Leg den Speicherort für Backups fest.** Ohne ihn wird nichts gesichert, und Apps mit Daten bekommen keine Updates.
2. **Lade das Notfallblatt herunter**: Backups, **Etwas wiederherstellen**, **Alles**, **Herunterladen**. Es holt alles zurück, wenn der Server verloren ist. Bewahre es also woanders auf, etwa ausgedruckt im Safe.
3. **Probier es einmal aus.** Installiere eine kleine App, [sichere sie](https://get.eigen-platform.com/docs/de/guide/backup-now.md), [stell sie wieder her](https://get.eigen-platform.com/docs/de/guide/restore.md), entferne sie.

**Wo das Blatt liegen soll, und wann du ein neues brauchst**

Zum Beispiel auf Papier und auf einem USB-Stick. Nicht nur in einer Passwort-App auf diesem Server: Die wäre dann auch weg. Du hast den Speicherort gewechselt? Lade ein neues Blatt herunter.

## Eigener Mailserver

Nur, wenn du [Mail vorbereitet](https://get.eigen-platform.com/docs/de/setup/mail.md) hast:

1. Öffne in der Console Mail, dann **Adresse und Versand**. Trage SPF, DKIM und DMARC aus **Einträge deiner Domain** beim Domain-Anbieter ein: Sie beweisen, dass deine Mails wirklich von dir sind. **Zeig mir, wie ich sie eintrage** nennt jeden Wert zum Kopieren. Gibt es schon einen SPF-Eintrag? Ergänze ihn, erstelle nie einen zweiten. Sobald ein Eintrag wirkt, steht dort **Eingetragen**.
2. Klicke auf **Eigenen Server nehmen**.
3. [Gib allen ein Postfach](https://get.eigen-platform.com/docs/de/guide/mailboxes.md).
4. **Ersetze** den MX-Eintrag deiner Domain durch den aus der Console. Schreib dir den alten vorher auf.

> [!WARNING]
> Ab dem neuen MX-Eintrag kommt alle Mail hier an. Was beim bisherigen Anbieter liegt, bleibt dort. Hol es herüber, bevor du kündigst.

**Unsere Adressen enden auf eine andere Domain als die Installation**

Etwa auf `@example.com`, während Eigen unter `cloud.example.com` läuft: [Wechsle zu dieser Domain](https://get.eigen-platform.com/docs/de/guide/mail-domain.md), bevor du MX änderst. Sie hat eigene Einträge für SPF, DKIM und DMARC.

**Was bei MX einzutragen ist**

MX sagt, wohin Mail an deine Domain geht. Der Name ist `@` oder leer, für die Domain selbst. Deine Domain hat schon einen: Ersetze ihn. Steht ein zweiter daneben, verteilt sich eure Mail auf beide.

**So kommen alte Mails mit**

- Von Microsoft 365 und Google Workspace [holt Eigen sie herüber](https://get.eigen-platform.com/docs/de/guide/move-your-company.md).
- Bei jedem anderen Anbieter richten alle beide Postfächer in einem Mailprogramm wie Outlook oder Thunderbird ein und ziehen die alten Ordner hinüber.

## Dein Team

[Füge alle auf einmal hinzu](https://get.eigen-platform.com/docs/de/guide/people.md): Namen und Adressen aus einer Mail oder Liste einfügen. Mach noch jemanden zum Admin: Verlierst du dein Handy, lässt dich ohne den Server nur ein anderer Admin wieder hinein.

## Ab jetzt

Alles läuft von selbst. Braucht etwas dich, bekommst du eine Mail. Alles andere fragst du in der Console, oder du [verbindest deinen eigenen Assistenten](https://get.eigen-platform.com/docs/de/guide/assistant.md).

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
