> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Dateien oder Datenbank einer App direkt reparieren

Startet eine App nicht oder sind ihre Daten kaputt, lass Ops ihre Dateien und ihre Datenbank direkt lesen und reparieren, Schritt für Schritt und jeden mit deiner Genehmigung.

Normalerweise arbeitet Ops in einer App über die App selbst: ihre eigenen Tools, ihre Kommandozeile und ihre Einstellungen. So tut sie bei einer Änderung, was sie immer tut: Sie prüft sie, sagt den Betroffenen Bescheid und achtet auf ihre eigenen Rechte. Manchmal ist dieser Weg zu. Die App startet nach einem Update nicht, weil eine Konfigurationsdatei kaputt ist, oder ein Update brach mittendrin ab, und einer Tabelle fehlt eine Spalte. Dann darf Ops als letztes Mittel direkt an die Dateien und die Datenbank.

Dieser Zugriff umgeht die Anmeldung und die Rechte der App. Deshalb wartet jeder Schritt auf dich, auch einer, der nur liest, und der Änderungsverlauf hält ihn als direkten Zugriff fest.

## Ops eine App reparieren lassen, die nicht startet

1. Bitte Ops im Fragefeld auf der Seite der App, etwa: „Nextcloud startet seit dem Update nicht. Finde heraus, warum, und reparier es.“
2. Ops sieht sich zuerst an, was die App zeigt: Zustand, Log, Ereignisse und Änderungen. Helfen ihre eigenen Wege nicht, bittet es darum, das Nötige zu lesen, etwa die Konfigurationsdatei, die das Log nennt.
3. Genehmige das Lesen unter Änderungen, `https://console.cloud.example.com/changes`. Dort stehen die Datei oder die Abfrage und warum es über die App nicht geht. Lesen ändert nichts und läuft sofort.
4. Ops antwortet mit der Ursache und der kaputten Zeile und schlägt die Reparatur vor: bei einer Datei den alten und den neuen Text, bei der Datenbank das SQL.
5. Genehmige die Reparatur. Die Plattform sichert die App zuerst, macht die Änderung, startet einen abgestürzten Container neu und prüft, ob die App gesund ist.

Ergebnis: Die App läuft wieder, und Ops sagt, was es geändert hat. Ist sie danach immer noch nicht gesund, spielt die Plattform das Backup von davor ein, und Ops sagt dir, was es gesehen hat.

## Herausfinden, warum eine App keine Daten zeigt

Frag Ops, etwa „Warum ist das Wiki leer?“. Können die Tools der App es nicht sagen, bittet Ops darum, die Datenbank mit einer Abfrage zu lesen, etwa wie viele Seiten das Wiki enthält. Genehmige es, dann antwortet Ops mit dem Ergebnis.

## Gut zu wissen

- Nur ein Admin genehmigt direkten Zugriff: Er erreicht alle Daten der App, egal wem sie gehören. Manager und die Person, der eine persönliche App gehört, können ihn nicht genehmigen.
- Lesen liest nur: Die Plattform bindet das Volume der App nur lesbar ein oder lässt die Datenbank die eine Anweisung nur lesend ausführen, egal was darin steht. Bei MariaDB und MySQL ist Lesen eine Abfrage, die mit SELECT, SHOW, DESCRIBE, EXPLAIN oder WITH beginnt.
- Was Ops liest, geht wie alles, was es liest, an den Anbieter des Modells. Passwörter und Schlüssel darin werden zurückgehalten (`<withheld>`), und eine Änderung schreibt diesen Platzhalter nie zurück: Ops ersetzt nur die Zeilen um ein Geheimnis herum.
- Es geht auch, wenn die App nicht läuft: Die Plattform liest und schreibt aus einem eigenen Pod neben der App und erreicht eine MariaDB- oder MySQL-Datenbank selbst.
- Für normale Arbeit ist das nicht gedacht. Um ein Ticket zu löschen oder eine Person hinzuzufügen, nutzt Ops die App selbst.

## Wenn es nicht klappt

- Der Pfad „liegt auf keinem Volume der App“: Er gehört zum Image der App, nicht zu ihren Daten. Ein Neustart stellt das Image wieder her.
- Ein Text „steht 2-mal in der Datei statt genau einmal“: Die Datei hat sich geändert, seit Ops sie gelesen hat, oder der Text ist nicht eindeutig. Bitte Ops, sie noch einmal zu lesen.
- Der Pod zum Lesen startete nicht: Das Volume der App hängt an einem Server, der ausgefallen ist. Siehe [Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md).
- Das Backup vor einer Reparatur hat nicht geklappt: Es hat sich nichts geändert. Lies auf der Seite der App unter Backups, warum.
- „das würde die Datenbank ändern, und ein lesender Zugriff darf nur lesen“: Ops hat eine Änderung als Lesen geschickt. Es hat sich nichts geändert. Ops schickt sie noch einmal als Reparatur, die du genehmigst.
- Eine App, die ihre Datenbank mit anderen teilt, ist hier nicht mit SQL erreichbar: Eine Reparatur würde alle Apps darauf zurücksetzen. Bitte Ops, sie an der App der Datenbank selbst auszuführen.

## Details

- Agenten und Skripte nutzen `listAppFiles`, `readAppFile`, `editAppFile` und `runAppSql`. Jede zeichnet eine Änderung mit der Aktion `direct` auf, die auf einen Admin wartet. `getChange` enthält in `output`, was gelesen wurde, höchstens 32 KiB.
- Ein Pfad gilt so, wie ihn die Container der App sehen, auf einem ihrer Volumes. Eine Änderung ersetzt Texte, die genau einmal vorkommen, in einer Datei bis 100 KiB.
- SQL läuft mit dem Zugang der App selbst, nie als Superuser der Datenbank, in deren eigenem Dialekt: PostgreSQL, MariaDB oder MySQL.
- Bei PostgreSQL läuft eine Reparatur in einer Transaktion: Scheitert sie, sind alle Anweisungen zurückgenommen. MariaDB und MySQL nehmen geänderte Zeilen zurück, übernehmen aber Änderungen am Aufbau einer Tabelle sofort. Ops schickt deshalb jede davon als eigene Reparatur. Den Rest enthält das Backup von davor.
