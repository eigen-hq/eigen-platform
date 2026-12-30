> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Prüfen, ob die Backups funktionieren

Sieh auf einen Blick, welche Apps ein brauchbares Backup haben, und was bei einer ohne zu tun ist.

Ein Backup, das nie jemand prüft, ist nur eine Hoffnung. Die Seite Backups zeigt das Dringendste zuerst, ein Blick sagt dir also, ob sich jede App wiederherstellen lässt.

## Die Seite lesen

1. Öffne Backups, `https://console.cloud.example.com/backups`. Die Überschrift nennt das Dringendste, etwa eine App ohne Backup, oder sagt, dass alles gesichert ist.
2. Lies darunter, was der Agent vorschlägt. Das steht nur da, wenn er dich braucht: kein Ziel, ein Ziel, das nicht antwortet, oder ein Ort, dem Kopien fehlen. Mit **Fragen** fragst du ihn dazu. Was er selbst kann, tut er ohne zu fragen, etwa ein Backup noch einmal versuchen.
3. Sieh dir das Bild unter **Kopien** an: links deine Apps, rechts jeder Ort mit einer Kopie. Eine rote Markierung an einer App heißt, dass sie kein brauchbares Backup hat. Klicke auf die App, um ihre neueste Kopie und den Grund zu sehen, sie jetzt zu sichern oder wiederherzustellen.
4. Sieh dir die letzten 14 Nächte an, rechts ist heute: Ein Haken ist eine Nacht mit Backup, bei einem Ausrufezeichen fehlt eine App, ein Kreuz ist eine Nacht ohne Backup. Die Nacht, auf die du klickst, liegt im Stapel darüber vorne, mit jeder App in ihrer Kopie. Ein gestrichelter Rahmen ist eine App, die fehlt. Neben dem Datum steht, wann der nächste Versuch kommt. **Aus dieser Nacht wiederherstellen** geht von ihr aus.
5. Klicke auf **Wiederherstellungstest**. Dort steht das Logo jeder App an dem Tag, an dem ihre Kopie ausprobiert wurde: Einmal in der Woche stellt die Plattform das neueste Backup jeder App als verborgene Kopie wieder her und prüft, ob sie startet. Eine, die nicht zurückkam, steht mit dem Grund da. **Kein Wiederherstellungstest** sagt nichts über das Backup: Es war etwa kein Platz für den Versuch.
6. Für jede Liste klicke unter **Kopien** auf **Alle Backups und Einstellungen**: **Ohne brauchbares Backup** (**Keine Kopie**, **Fehlgeschlagen**, **Überfällig**, **Unvollständig**), **Nach App** mit einem Zeichen pro Tag, und **Verlauf**, wo sich ein Tag mit einem Fehler oder einem laufenden Backup von selbst öffnet.

Ergebnis: Du weißt, welche Apps sicher sind, und kennst bei jeder anderen den Grund.

Hinweis: Du musst diese Seite nicht im Blick behalten. Nach einem Fehler folgt der nächste Versuch nach 10 Minuten. Klappt auch der nicht, sieht Ops nach, startet ein neues Backup, sobald die Ursache weg ist, und sagt es dir in seiner Aufgabe. Die Admins bekommen eine Mail. Inzwischen versucht es die Plattform alle 4 Stunden, bis ein Backup klappt.

## Wenn es nicht klappt

- **Fehlgeschlagen**: Lies den Grund unter **Verlauf**. Ein volles Ziel, eine abgelehnte Anmeldung oder zu lange Wartezeit. Ein Ziel, das die Anmeldung ablehnt, braucht dich: Berichtige den Schlüssel beim Ziel, oder leg ein neues fest ([Den Speicherort für Backups festlegen](https://get.eigen-platform.com/docs/de/guide/backups.md)). Unter dem Grund startet **Erneut versuchen** ein neues Backup der App, und **Mit dem Agenten beheben** übergibt es Ops.
- Das Backup wurde nach einer Zeit **abgefangen**: Es hat eine Grenze erreicht und wartet deshalb nicht ewig. Der Grund nennt den Schritt, die Dauer und worauf es gewartet hat: eine Kopie, die 10 Minuten nicht weiterkam (das Ziel oder der Weg dorthin antwortet nicht mehr), ein Job, der nach 15 Minuten nicht gestartet war (kein Server hatte Platz), oder 12 Stunden insgesamt. In der App hat sich nichts geändert, und ein Update oder eine Pause dahinter geht weiter. **Details** zeigt die letzten Zeilen des Jobs. Antwortet das Ziel wieder, klicke auf **Erneut versuchen**.
- **Überfällig**, obwohl das Ziel funktioniert: Die App war nicht gesund, oder eine Änderung lief, und ein Backup wartet auf beides. Sieh zuerst nach der App ([Eine App mit Problemen reparieren](https://get.eigen-platform.com/docs/de/guide/app-problems.md)).
- **Unvollständig**: Die Kopie stammt aus der Zeit, bevor Backups die Schlüssel der App mitnahmen. Das nächste geplante Backup enthält sie, mit **Jetzt sichern** hast du es sofort.
- **Wiederherstellungstest nicht geklappt**: Das Backup ist da, aber die App kam nicht daraus zurück. Lies die Zeile darunter, starte mit **Jetzt sichern** ein neues Backup, und frag die Agenten nach der Ursache. Die Plattform testet das neueste Backup innerhalb eines Tages erneut, und die Warnung endet, sobald ein Test gelingt.
- **Kein Wiederherstellungstest** unter **Wiederherstellungstest**: Mit dem Backup ist alles in Ordnung, der nächste Versuch kommt innerhalb eines Tages. Fehlt jedes Mal Speicherplatz oder Arbeitsspeicher, sind die Server zu voll für eine zweite App neben deinen ([Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md)). Nach vier Wochen ohne Test warnt dich die Plattform: Auf ein Backup, das niemand ausprobiert hat, ist kein Verlass.
- **Kopien der Postfächer sind am Ziel der Backups beschädigt**: Das Ziel hat etwas anderes zurückgegeben, als es bekommen hat. Deine Postfächer sind in Ordnung, aber eine Kopie kommt vielleicht nicht vollständig zurück. Wähle einen anderen Ort für die Backups ([Den Speicherort für Backups festlegen](https://get.eigen-platform.com/docs/de/guide/backups.md)), damit dort eine vollständige neue Kopie entsteht, und lass den Speicher des alten prüfen. Die Plattform liest den beschädigten Teil jede Nacht neu, und die Warnung endet, sobald er wieder ganz ist oder die Kopien an den neuen Ort gehen.
- „Alte Kopien, deren Zeit um ist, ließen sich nicht alle aufräumen“ bei einem Backup, das geklappt hat: Die Kopie ist sicher, nur ältere sind noch da. Das nächste Backup macht damit weiter, zu tun ist nichts.
- Ein Backup bleibt lange bei **Läuft**: Es wartet auf ein anderes Backup, eine Änderung oder eine Wiederherstellung derselben App, die nacheinander laufen. Warte, oder sieh unter Änderungen nach, `https://console.cloud.example.com/changes`. Fiel mitten in einem Backup ein Server oder die Plattform aus, wartet das nächste vielleicht bis zu einer halben Stunde, bis das Ziel wieder Schreiben erlaubt. Zu tun ist nichts. Ein laufendes Backup hält die App nie dauerhaft auf: Es endet nach 10 Minuten ohne Fortschritt und spätestens nach 12 Stunden.
- Die Datenbank sammelt keine Änderungen mehr für das Ziel: Es hat lange nichts angenommen, und die Datenbank hat ihre eigene Arbeit vorgezogen. Bring das Ziel in Ordnung. Innerhalb von etwa 15 Minuten, nachdem es wieder antwortet, macht die Plattform von selbst ein neues Backup der App.
- Das Ziel ist voll: Die Plattform löscht alte Kopien nach der Aufbewahrung, aber ein volles Ziel kann selbst das verhindern. Schaffe dort Platz, oder verkürze die Aufbewahrung unter **Wie lange sie bleiben**.

## Details

- Die Seite jeder App hat einen Abschnitt **Backups** mit ihren neuesten sechs.
- **Verlauf** führt die letzten 60 Backups nach Tagen auf. Ein fehlgeschlagenes zeigt den Grund aus dem Programm, das es erstellt.
- Apps ohne Zeitplan stehen unter **Ohne brauchbares Backup** nur, wenn die erste Kopie fehlt.
- Ein Wiederherstellungstest läuft einmal in der Woche je App, eine nach der anderen. Seine Kopie hat keine Adresse, niemand kann sie öffnen, sie verschickt nichts, und nach dem Test ist sie weg. Platz nimmt sie niemandem: Eine App, die den Arbeitsspeicher braucht, geht vor, und der Test läuft an einem anderen Tag.
- Agenten lesen dieselbe Liste mit `listBackupGaps`.
