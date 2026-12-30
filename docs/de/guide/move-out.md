> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Alles mitnehmen oder zu einer anderen Plattform umziehen

Exportiere alle Daten der Firma in offenen Formaten, bewahre eine Kopie auf, oder bring alles auf eine andere Plattform.

Alles, was die Firma auf ihrer Plattform hat, kann sie auch verlassen: jede App mit Dateien, Datenbank und gespeicherten Objekten, jedes Postfach, Personen und Gruppen, das Wissen und die Einstellungen. Es kommt in einen Ordner in deinem Backup-Ziel, in Formaten, die jeder Computer ohne unsere Software öffnet. Nutze es, wenn ihr geht, wenn die Plattform auf eigene Server oder zu einem anderen Hoster umzieht, oder als vollständige Kopie zum Aufbewahren oder für eine Prüfung.

Bevor du anfängst: Du brauchst die Rolle Admin und ein Backup-Ziel (siehe [Den Speicherort für Backups festlegen](https://get.eigen-platform.com/docs/de/guide/backups.md)). Der Export kommt dorthin, neben die Backups, auf der Plattform bleibt davon nichts.

## Alles exportieren

1. Öffne Backups, `https://console.cloud.example.com/backups`, und klicke auf **Alles exportieren**.
2. Klicke auf **Jetzt exportieren**. Die Apps laufen weiter, jede pausiert nur so lange wie bei ihrem Backup. Eine App, die du pausiert hast, bleibt es: Nur ihre Datenbank wacht auf, bis ihre Kopie fertig ist.
3. Der Abschnitt zählt die fertigen Apps. Unter **Details** (damit öffnet sich **Alles mitnehmen**) füllen sich die Teile: jede App, dann Mail, Personen, Gruppen, Wissen und Einstellungen, jeder mit seiner Größe und einem Haken, sobald die Plattform ihn aus dem Ziel zurückgelesen hat.

Ergebnis: Der Ordner `exports/<your domain>-<date>` im Backup-Ziel enthält alles, mit einer `README.md`, die sagt, was wo liegt. **Herunterladen** gibt dir denselben Ordner als ein Zip, sofort bei den Downloads deines Browsers. Herunterladen kann ihn nur ein angemeldeter Admin, eine kopierte Adresse öffnet sich für niemanden. Bei vielen Gigabyte ist es schneller, ihn direkt aus dem Ziel zu kopieren.

Der Export ist **unverschlüsselt**: Wer dein Backup-Ziel oder das Zip lesen kann, liest auch ihn, mitsamt den Schlüsseln der Apps. Halte beide unter Verschluss. Nur die persönlichen Assistenten sind darin verschlüsselt, bis hin zu den Namen ihrer Dateien: Auf einer neuen Plattform öffnet sie der Backup-Schlüssel dieser Plattform, der auf ihrem Notfallblatt steht.

## Was in dem Ordner ist

- `apps/<app>/`: die App, wie eine Plattform sie installiert (`app.yaml`), wie sie in reinem Kubernetes lief (`kubernetes.yaml`: ihre Programme in ihren genauen Versionen, Einstellungen, Ports und wo ihre Dateien lagen, anwendbar auf jedem Kubernetes und mit `podman kube play` auf einem einzelnen Computer), ihre Dateien Ordner für Ordner mit ihren Besitzern, ihre Datenbank als reines SQL, ihre gespeicherten Objekte und ihre Schlüssel: die Passwörter und Schlüssel, die die Plattform für sie erstellt hat, und was jemand für sie eingegeben hat. Eine neue Plattform setzt die Schlüssel wieder ein, eine App öffnet dort also auch, was sie mit einem verschlüsselt hat.
- `people/people.csv` und `people/groups.csv`: alle mit Adresse, Gruppen und Rolle. Jede Tabellenkalkulation öffnet sie.
- `mail/<person>/<folder>.mbox`: die Mails jeder Person, eine Datei je Ordner. Apple Mail und Thunderbird importieren sie.
- `knowledge/`: was Personen und Agenten geteilt haben, je eine Markdown-Datei.
- `settings/settings.json`: Backups, Zeitfenster für Updates, Regeln für die Anmeldung, Mail-Domain.

**Was nicht mitkommt** führt auf, was zurückbleibt, jeweils mit dem nächsten Schritt: Passwörter und zweite Faktoren (alle legen neue fest), die Schlüssel deiner Modellanbieter, DNS-Einträge, auf der Plattform gebaute Programme, persönliche Apps und die Anmeldungen der Assistenten.

## Von selbst exportieren

Wähle unter **Alles exportieren** neben **Jetzt exportieren** **Monatlich** oder **Quartalsweise**. Die neuesten 4 vollständigen Exporte davon bleiben, ältere werden gelöscht. Ein unvollständiger wird an den nächsten zwei Tagen noch einmal versucht. Klappt es auch dann nicht, sagt dir die Plattform, was fehlt, und versucht es im nächsten Monat oder Quartal wieder. **Von Hand** beendet das.

## Zu einer anderen Plattform umziehen

1. Installiere die neue Plattform mit dem öffentlichen Installer und gib ihr dasselbe Backup-Ziel wie der alten, darin aber einen eigenen **Ordner**: Der alte ist mit dem Backup-Schlüssel der alten Plattform verschlossen.
2. Öffne dort Backups, klicke auf **Etwas wiederherstellen**, wähle **Alles**, klicke bei **Umziehen oder hierher holen** auf **Öffnen** und geh zu **Plattform hierher holen**. Der Export der alten erscheint mit seiner Größe.
3. Klicke auf **Hineinsehen**. Du siehst, welche Apps mit ihren Daten kommen, welche bleiben, wie sie sind, weil hier schon eine App mit dem Namen läuft, und welche nicht kommen können und warum. Sind Assistenten gesperrt, gib den **Backup-Schlüssel** vom Notfallblatt der alten Plattform ein und klicke auf **Entsperren**. Ohne ihn bleiben sie zurück, und du kannst den Umzug später mit ihm noch einmal starten. Noch ändert sich nichts.
4. Klicke auf **Alles hierher holen**. Gruppen, Personen, Einstellungen, Wissen, Mail und dann jede App kommen herein. Jede App zeigt ihre Schritte in einer Zeile: Installieren, Schlüssel, Dateien, Datenbank, Start, Bereit. Läuft sie, sagt ihre Zeile, wie viele Daten kamen, und **Öffnen** öffnet sie. Du kannst die Seite schließen: Es geht weiter, auch nach einem Neustart der Plattform.
5. Klicke auf **Einladungen senden**. Passwörter verlassen eine Plattform nie, deshalb legen alle ein neues fest, und einen zweiten Faktor, wo ihr einen verlangt. Die Apps kennen alle wie bisher. Verschickt die Plattform keine Mails, oder liegt eine Adresse auf ihrer eigenen Mail-Domain (das Postfach öffnet sich erst nach der ersten Anmeldung), zeigt die Liste ein Einmalpasswort zum Weitergeben.

Ein Hoster, oder wer die neue Plattform mit einer Einstellungsdatei installiert, kann die Schritte 2 bis 5 ihr selbst überlassen (`CELL_MOVE_IN`, und `CELL_MOVE_IN_KEY` mit dem alten Backup-Schlüssel für die Assistenten, siehe die Installationsanleitung).

Richte danach deine DNS-Einträge auf die neue Plattform, wie es **Was nicht mitkommt** sagt. Auf einen neuen Server mit derselben Adresse ziehst du ohne Export um: Dann kommen auch Passwörter, Handys und selbst gebaute Apps mit ([Den Server wechseln oder ganz aufhören](https://get.eigen-platform.com/docs/de/guide/move-or-leave.md)).

Tipp: Du kannst auch im Fragefeld fragen, etwa „Ist unser letzter Export vollständig?“ Die Agenten lesen die Exporte und sagen dir, was darin ist.

Wenn etwas scheitert: Der Teil oder die App sagt in der eigenen Zeile, warum, und der Rest geht weiter. Ein Teil, der hängt, hört von selbst auf, wenn seine Kopie ins Backup-Ziel 10 Minuten lang nicht vorankam oder nach 12 Stunden, und sagt es. **Technische Details** zeigt die letzten Zeilen des Protokolls, **Erneut versuchen** startet einen neuen Export, und mit **Mit dem Agenten beheben** sieht Ops nach. Klicke noch einmal auf **Jetzt exportieren**, sobald die Ursache behoben ist.

Exporte, die nichts hereinholen kann: Unter den Exporten führt die Seite auch die auf, die keine Plattform nutzen kann, jeweils mit dem Grund. Ein unfertiger wurde auf halbem Weg abgebrochen oder gelöscht: Klicke auf **Löschen**, außer eine andere Plattform schreibt gerade einen in dieses Ziel, was genauso aussieht, bis er fertig ist. Einem aus den ersten Wochen der Plattform fehlen die Schlüssel der Apps: **Herunterladen** gibt dir trotzdem jede Datei darin, und **Jetzt exportieren** erstellt einen, den eine neue Plattform hereinholen kann.

Scheitert bei einem Umzug eine App, ist der Schritt markiert, an dem sie stehen blieb, mit Grund und Lösung und ihrer Änderung unter **Details**. Entferne die App auf ihrer Seite und hol den Export noch einmal herein, dann kommt nur, was fehlt. Eine Einstellung im Export, die die Einstellungsseite ablehnen würde, etwa eine unmögliche Aufbewahrung, bleibt, wie sie auf der neuen Plattform ist. Der Schritt „Einstellungen der Plattform“ sagt, welche.

Ist die alte Plattform verloren und hat keinen Export gemacht, kommen ihre Apps aus ihren Backups zurück ([Eine verlorene Plattform wiederherstellen](https://get.eigen-platform.com/docs/de/guide/lost-cell.md)).
