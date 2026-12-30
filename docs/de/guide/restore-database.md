> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Eine Datenbank auf die Minute genau wiederherstellen

Setz nur die Datenbank einer App auf die Minute vor einem Versehen zurück. Die Dateien bleiben.

Traf ein Versehen die PostgreSQL-Datenbank einer App zu einer bekannten Zeit, etwa um 14:05 gelöschte Bestellungen, stell nur ihre Datenbank auf die Minute davor wieder her. Die Dateien der App bleiben, wie sie sind.

Bevor du anfängst: Du brauchst die Rolle Admin. Es geht nur mit PostgreSQL. MariaDB und MySQL lassen sich nur als ganzes Backup wiederherstellen ([Daten aus einem Backup wiederherstellen](https://get.eigen-platform.com/docs/de/guide/restore.md)).

## Auf die Minute zurück

1. Öffne Datenbanken, `https://console.cloud.example.com/databases`, und wähle unter **Wiederherstellen** die Datenbank der App, oder klicke im Bild darauf.
2. Zieh unter **Zeitpunkt** die Leiste auf die Minute vor dem Versehen, oder klicke auf einen Moment wie **Vor einer Stunde**. **Ein Tag**, **Eine Woche** und **Alles** legen fest, wie weit die Leiste zurückreicht, unter **Genaue Minute** tippst du sie ein. Eine Minute, die die Datenbank nicht erreicht, wird abgelehnt, und die Seite sagt, was sie erreicht.
3. Klicke auf **Wiederherstellen**, lies, was es bedeutet, und klicke noch einmal auf **Wiederherstellen**. Das ist deine Genehmigung, es startet also sofort.
4. Warte. Die Plattform macht ein Backup, hält die App an, baut ihre Datenbank aus dem Basis-Backup neu auf, spielt jede Änderung bis zu dieser Minute ein und startet die App.

Ergebnis: Die Datenbank ist so, wie sie am Anfang dieser Minute war. Was danach hineingeschrieben wurde, ist in der App nicht mehr enthalten. Das Backup von davor hat es, und die Änderung rückgängig zu machen, holt es zurück.

Tipp: Oder bitte Ops im Fragefeld, etwa „Jemand hat um 14:05 die Bestellungen im Shop gelöscht, setz die Datenbank auf 14:04 zurück“. Ops prüft, ob die Datenbank diese Minute erreicht, und stellt sie wieder her, weil du darum gebeten hast. Die Änderung nennt die Minute und das Basis-Backup, von dem sie ausgeht.

## Wie weit es zurückgeht

Eine Datenbank reicht bis zum ältesten Basis-Backup in ihrem Archiv zurück, und das bleibt so lange wie ihre Backups. Jede Wiederherstellung beginnt ein neues Archiv, dessen erstes Basis-Backup mit dem nächsten Backup der App kommt: Bis dahin sind die Minuten nach der Wiederherstellung nicht erreichbar, die davor schon. Dasselbe gilt, wenn das Ziel länger nicht geantwortet hat und die Datenbank keine Änderungen mehr dafür sammelte ([Wie Backups deine Daten schützen](https://get.eigen-platform.com/docs/de/guide/how-backups.md)).

## Wenn es nicht klappt

- Eine Minute wird für eine Datenbank abgelehnt: Sie liegt außerhalb dessen, was sie erreicht, und die Antwort nennt den Bereich. Wähle eine Minute darin, oder stell ein ganzes Backup wieder her. Sichere die App direkt nach einer Wiederherstellung einmal, damit die Minuten ab dann erreichbar sind.
- Auch eine Minute, nach der die Datenbank nichts mehr geschrieben hat, geht: Sie kommt so zurück, wie sie damals war. Scheitert es doch am Schritt mit der Datenbank, gibt die Plattform nach 3 Versuchen auf, innerhalb von Minuten, und spielt wie immer das Backup von davor ein: Wähle eine frühere Minute oder ein ganzes Backup.

## Details

- Auf die Minute genau laufen dieselben Schritte, nur mit der Datenbank: Die Plattform beginnt mit dem neuesten Basis-Backup vor dieser Minute und spielt das Archiv bis dahin ein. Agenten und Skripte nutzen `restoreDatabase` mit der Minute, `listDatabases` nennt je Datenbank, was sie erreicht.
