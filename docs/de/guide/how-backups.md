> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Wie Backups deine Daten schützen

Was die Plattform kopiert, wie oft, wohin die Kopien gehen, wie lange sie bleiben und welcher Schlüssel sie schützt.

Ein Backup ist eine Kopie der Daten einer App von einem bestimmten Zeitpunkt, außerhalb der Plattform aufbewahrt. Geht eine App kaputt, löscht jemand aus Versehen Daten oder fällt ein Server aus, stellst du die Daten aus einer Kopie wieder her ([Daten aus einem Backup wiederherstellen](https://get.eigen-platform.com/docs/de/guide/restore.md)).

## Was die Plattform kopiert

- Jede App der Firma, die Daten speichert: ihre Dateien, ihre Datenbank und die Dateien in ihrem eigenen Bucket, zusammen in einem Backup.
- Die Assistenten der Personen, jede Nacht: Gespräche, Gedächtnis, was sie gelernt haben und ihre Einstellungen ([Deinen Assistenten auf der Plattform einschalten](https://get.eigen-platform.com/docs/de/guide/own-assistant.md)). Keine Seite zeigt, was darin steht.
- Die Schlüssel der App, im selben Backup: Passwörter und Geheimnisse, die die Plattform für sie erstellt hat, und was Personen für sie eingetragen haben. Eine App kann ihre Daten mit so einem Schlüssel verschlüsseln. Ohne ihn wäre eine Kopie auf einer neuen Plattform wertlos.
- Die Postfächer des eigenen Mailservers bekommen jede Nacht eine eigene Kopie, zu sehen auf derselben Seite.
- Die Konten: alle, die sich anmelden, mit Passwort, Zwei-Faktor-Anmeldung, Gruppen und Rolle. Sie werden laufend kopiert, jede Änderung innerhalb von Minuten, dazu einmal am Tag vollständig.
- Die eigenen Aufzeichnungen der Plattform: die Gespräche mit den Agenten, deren Notizen, das Aktivitätsprotokoll, das Wissen, das alle teilen, und was die Modelle kosten. Sie werden genauso kopiert.
- Was du einstellst: KI-Anbieter und Mailserver mit ihren Zugangsdaten, die Kanäle für Warnungen, was jeder Agent darf, verbundene Tools und Agenten, eigene Schlüssel für Apps, Budgets, Orte, das Zeitfenster für Updates und die Regeln der Plattform. Eine neue Kopie entsteht innerhalb von Minuten nach einer Änderung.

## Was nicht im Backup ist

- Persönliche Apps und ihre Daten ([Eine App nur für dich nutzen](https://get.eigen-platform.com/docs/de/guide/personal-apps.md)). Von den Assistenten der Personen: Anmeldungen im Browser, verbundene Tools und installierte Programme.
- Kopien von Apps zum Hineinsehen in ein Backup, Apps ohne Daten und Apps, die gerade entfernt werden.
- Was nur auf den Computern und Handys im Team liegt.
- Was die Plattform bei einer Neuinstallation neu erstellt: Server, Adressen, Zertifikate. Auch der eigene Mailserver wird neu eingerichtet, übernimmt aber seine Mail-Domain, seinen Schlüssel zum Signieren und die Mails.
- Was nach dem letzten Backup dazukam.

Die Seite Backups nennt nichts davon als fehlend.

## Wann

- Das erste Backup läuft direkt nach der Installation einer App.
- Danach gilt der Zeitplan der App: bei den meisten täglich, sonst stündlich, wöchentlich oder nur von Hand, so wie der Hersteller es festgelegt hat.
- Auch bevor die Plattform eine App mit Daten ändert, etwa bei einem Update oder einer Wiederherstellung, macht sie ein Backup. So lässt sich eine Änderung immer rückgängig machen.
- Nach einem gescheiterten Backup kommt 10 Minuten später der nächste Versuch. Scheitert auch der, geht Ops der Sache nach, die Admins bekommen eine Mail, und die Plattform versucht es alle 4 Stunden, bis es klappt.
- Wird ein Backup unterbrochen, etwa weil ein Server neu startet, bleiben die früheren Kopien unversehrt, und das nächste läuft ohne Zutun weiter.

## Wohin die Kopien gehen

An einen Speicherort, den du außerhalb der Plattform wählst: einen Cloud-Speicher, einen Server oder eine Freigabe ([Den Speicherort für Backups festlegen](https://get.eigen-platform.com/docs/de/guide/backups.md)). Die Plattform prüft jede Stunde, ob sie dort noch schreiben kann.

Bei manchen Anbietern löscht ein Bucket Dateien nach einer eigenen Regel, eine bestimmte Zahl von Tagen nach dem Schreiben. Backups bauen aufeinander auf, so eine Regel macht also auch das neueste unbrauchbar. Einen Bucket mit so einer Regel nimmt die Plattform nicht an, und sie warnt, wenn er später eine bekommt. Schalte die Regel beim Anbieter aus. Was abgelaufen ist, löscht die Plattform selbst.

Antwortet der Speicherort nicht mehr, etwa wegen einer offenen Rechnung, laufen die Apps weiter, und in ihnen geht nichts verloren. Neue Kopien entstehen erst, wenn er wieder da ist, und die Admins bekommen eine Mail. Bis dahin hebt jede Datenbank ihre Änderungen für ihn auf. Wird dafür der Platz knapp, hört sie nach einer Stunde damit auf, damit die App nie deswegen stillsteht. Bis der Speicherort zurück ist, kannst du diese Datenbank dann auf ihre neueste Kopie zurücksetzen, aber nicht auf eine Minute danach. Sobald er antwortet, macht die Plattform eine neue Kopie und arbeitet von selbst weiter.

## Wie lange sie bleiben

Jede Kopie bleibt 30 Tage, und die neuesten 3 jeder App bleiben, egal wie alt sie sind. So hat auch eine App, deren Backups dauernd scheitern, noch etwas zum Wiederherstellen. Beides änderst du unter Backups mit **Ändern**. Eine Kopie, die du bewusst behältst, bleibt, bis du sie freigibst ([Jetzt sichern oder ein Backup behalten](https://get.eigen-platform.com/docs/de/guide/backup-now.md)). Was jemand in einer App gelöscht hat, verschwindet mit der letzten Kopie von davor auch aus den Backups.

## Das Notfallblatt

Ist die ganze Plattform einmal weg, stellt diese eine Seite sie wieder her. Sie sagt in einfachen Schritten, was zu tun ist, und enthält den Code, der deine Backups öffnet.

1. Öffne Backups, `https://console.cloud.example.com/backups`, klicke auf **Etwas wiederherstellen** und wähle **Alles**.
2. Klicke unter **Dein Notfallblatt** auf **Herunterladen**.
3. Speichere die Datei an zwei Orten, die ohne die Plattform funktionieren, etwa in deinem Passwortmanager und auf einem USB-Stick im Safe.

Ergebnis: Die Seite sagt, wer das Blatt wann heruntergeladen hat. Es ist in der Sprache deiner Firma geschrieben. Ändert sich der Speicherort deiner Backups oder dessen Zugang, gilt das alte Blatt nicht mehr, und die Plattform bittet dich, ein neues herunterzuladen.

Achtung: Wer das Blatt hat, kann alle deine Backups lesen. Bewahre es auf wie den Schlüssel zu deinem Büro und füge den Code in keinen Chat ein, auch nicht bei einer KI.

Hinweis: Bewahrt dein Hosting die Backups auf, gibt es kein Blatt. Dann stellt das Hosting die Plattform wieder her.

## Der Backup-Schlüssel

Die Plattform verschlüsselt jede Kopie mit einem Schlüssel, den sie bei der Installation erstellt hat. Am Speicherort liegt er nie, und ohne ihn kann niemand eine Kopie lesen, auch du nicht.

Er steht auf dem Notfallblatt, zusammen mit dem Zugang zum Speicherort. Willst du ihn stattdessen selbst aufheben, dann außerhalb der Plattform, neben diesem Zugang. Ohne beides kommt auf einer neuen Plattform nichts zurück ([Eine verlorene Plattform wiederherstellen](https://get.eigen-platform.com/docs/de/guide/lost-cell.md)).

Um den Schlüssel anzuzeigen, führe das auf dem ersten Server aus: `sudo k3s kubectl -n cell-system get secret backup-target -o jsonpath='{.data.password}' | base64 -d`

## Details

- Der Zeitplan einer App steht als `backup.schedule` in ihrem Manifest: `daily` (Standard), `hourly`, `weekly` oder `none`. Ihn zu ändern ist eine Änderung der App.
- Eine App, deren Daten in einer Kopie bei laufendem Betrieb zerreißen könnten, kann Hooks angeben: Befehle, die die Plattform vor der Kopie ausführt (einen Export) und danach. Scheitert ein Hook, stoppt das Backup, damit nie eine halbe Kopie entsteht. Der Verlauf zeigt es.
- Aufbewahrung: 7 bis 365 Tage und die neuesten 1 bis 100 Kopien, für die ganze Plattform (`getBackupSettings`, `setBackupSettings`). Ältere werden endgültig gelöscht: die Dateien einer App mit ihren nächsten Backups, höchstens 23 auf einmal, ihre Datenbank innerhalb von 30 Minuten. Backups der Datenbank von vor einer Wiederherstellung bleiben.
- Einmal pro Woche stellt die Plattform das neueste Backup jeder App als vorübergehende Kopie wieder her, prüft, ob sie gesund startet, und entfernt sie wieder. Die Kopie startet wie die App auf einer neuen Plattform, nur mit dem, was im Backup steckt, samt Schlüsseln. Scheitert ein Test, gibt es eine Warnung, ebenso, wenn eine App vier Wochen lang nicht getestet werden konnte.
- Stellt ein Test fest, dass am Speicherort Dateien eines Backups verloren oder verändert sind, repariert die Plattform es von selbst: Sie macht sofort ein neues Backup, schreibt neu, was beschädigt ist und die App noch hat, und testet es einen Tag später. Dateien, die nur ältere Kopien enthielten, bleiben verloren. Im Verlauf steht beim Backup, was repariert wurde.
- Die Kopien der Postfächer werden nach und nach zurückgelesen: einmal pro Woche ein Zwanzigstel dessen, was am Speicherort liegt, verglichen mit dem, was die Plattform geschrieben hat. Bei einem Schaden gibt es eine Warnung, und die Kopie der nächsten Nacht repariert ihn.
- Niemand sieht die Schlüssel in einem Backup. Keine Seite, kein Log und kein Agent zeigt sie, nur welche Teile ein Backup hat (`holds` in `listBackups`: `files`, `database`, `bucket`, `keys`). Schlüssel der Plattform selbst, etwa ihre Zertifikate und der Backup-Schlüssel, stehen nicht im Backup einer App.
- Die Konten und die Aufzeichnungen sind zwei Datenbanken der Plattform. Ihre Änderungen erreichen den Speicherort innerhalb von 5 Minuten. Eine vollständige Kopie entsteht, sobald er festgelegt ist, und dann täglich um 03:20 und 03:00 Uhr UTC. Sie bleiben so lange wie die Backups der Apps. Auf der Seite Backups stehen sie nicht. Scheitert eine Kopie, sagt es der Zustand der Plattform ([Den Zustand der Plattform verstehen](https://get.eigen-platform.com/docs/de/guide/health.md)). Eine neue Plattform, die mit demselben Speicherort und Backup-Schlüssel installiert wird, startet mit ihnen ([Eine verlorene Plattform wiederherstellen](https://get.eigen-platform.com/docs/de/guide/lost-cell.md)).
- `createEmergencySheet` erstellt das Blatt, nur für einen Admin. Ein Agent liest es nie, sondern sagt, wo du klicken kannst. `getBackupTarget` sagt unter `sheet`, wann eins heruntergeladen wurde und ob es noch passt. Jeder Download steht im Aktivitätsprotokoll.
- Was der Speicherort von den Konten und Einstellungen bekommt, ist mit dem Backup-Schlüssel verschlüsselt, bevor es die Plattform verlässt, auch die Namen. Nur die Plattform liest es, keine App, kein Agent und keine Seite.
- In der Kopie der Einstellungen fehlt, was zu einer einzelnen Installation gehört: ihre Server, ihre Adressen, die Passwörter von Programmen außerhalb, die die Datenbank einer App lesen, und vom eigenen Mailserver alles außer der Mail-Domain und dem Schlüssel zum Signieren (DKIM).
