> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Die Postfächer wiederherstellen

Setz alle Postfächer auf eine frühere Nacht zurück, und was dabei verloren geht.

Nur auf einer Plattform mit eigenem Mailserver. Alle Postfächer gehen zusammen auf eine nächtliche Kopie zurück, nie eines allein.

Bevor du anfängst: Du brauchst die Rolle Admin. Fehlt nur eine einzelne Mail? Sieh zuerst im Papierkorb des Mailprogramms nach.

## Alle auf eine Nacht zurücksetzen

1. Öffne Backups, `https://console.cloud.example.com/backups`, klicke unter **Kopien** auf **Alle Backups und Einstellungen** und unter **Postfächer** auf **Kopie wiederherstellen**.
2. Wähle eine Kopie nach ihrem Datum, lies den Hinweis und klicke auf **Diese Kopie wiederherstellen**. Damit ist es sofort genehmigt.

Ergebnis: Der Mailserver steht ein paar Minuten und läuft dann mit den Mails von jener Nacht.

Achtung: Mails, die nach der Kopie ankamen, sind verloren, und danach erstellte Passwörter für Mailprogramme gelten nicht mehr. Mach es zu einer ruhigen Zeit.

## Details

- Während die Postfächer wiederhergestellt werden, steht der Mailserver ein paar Minuten. Andere Mailserver behalten die Mails und stellen sie danach zu. Seither gesperrte Passwörter und die von gesperrten oder entfernten Personen werden wieder gesperrt. Startet der Server mit der Kopie nicht innerhalb von 15 Minuten, kehrt die Plattform zu den Postfächern von davor zurück. Mit `restoreMail` kann ein Agent es vorschlagen, genehmigen kann es nur ein Admin.
