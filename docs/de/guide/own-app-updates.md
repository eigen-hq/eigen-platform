> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Eigene Apps aktualisieren

Eine neue Version einer App aus deinem Team übernehmen, von Hand oder von selbst, oder eine App aus dem Katalog ihrem eigenen Repository folgen lassen.

Eine App, die du aus einem Repository installiert hast, bekommt ihre Updates nicht über den Katalog. Du übernimmst neue Versionen, wann du willst, oder die Plattform folgt dem Repository. Alles andere ist wie bei jeder App: zuerst ein Backup, und die vorige Version kommt zurück, wenn die neue nicht läuft ([Apps aktuell halten](https://get.eigen-platform.com/docs/de/guide/updates.md)).

## Neue Versionen deiner eigenen Apps

Eine App, die du aus einem Repository installiert hast, behält ihre Version, bis du die neue übernimmst:

- **Aus der Quelle aktualisieren** unter **Versionen** auf ihrer Seite liest das Repository neu und bereitet das Update vor.
- **Updates aus dem Repository** folgt ihm: **Jedes neue Release** oder **Jeder neue Commit** statt **Auf dieser Version bleiben**. Oft erscheint ein Release, bevor sein Image gebaut ist. Die Plattform wartet dann bis zu einer Stunde und versucht es einen Tag lang wieder, die App bleibt solange auf ihrer Version.
- **Neue Versionen deiner eigenen Apps** unter Updates, hinter **Ändern** bei **Zeitfenster für Updates**, legt für alle diese Apps fest, ob ein neuer Build wartet: **Von selbst übernehmen** (ab Werk) oder **Auf einen Admin warten**. Was auf der Seite einer App gewählt ist, geht vor.

Eine App, die du in einer Kopie ihres Quellcodes geändert hast, bekommt die neuen Versionen des Projekts mit deinen Änderungen darauf ([Eine App mit eigenen Änderungen betreiben](https://get.eigen-platform.com/docs/de/guide/changed-apps.md)).

## Eine App aus ihrem eigenen Repository

Für ein Programm aus deinem Team oder um Versionen direkt von der Quelle zu bekommen. Das geht für eine App aus dem Katalog, aus einem Image oder aus einem anderen Repository.

1. Klicke auf der Seite der App unter **Version** auf **Versionen** und neben **Stattdessen dem Repository folgen** auf **Wechseln**.
2. Gib den Link des Repositorys ein. Ist es privat, fragt die Seite nach einem Token oder zeigt einen Schlüssel, den du dort hinterlegst.
3. Wähle **Jedes neue Release** oder **Jeder neue Commit**, und ob spätere Versionen **Auf einen Admin warten** oder **Von selbst übernehmen**.
4. Klicke auf **Wechsel vorbereiten**. Die Plattform liest und baut es, noch ändert sich nichts.
5. Lies, was sich ändert, und klicke auf **Wechseln**. Das geht nur als Admin.

Ergebnis: Die App läuft aus ihrem Repository, mit ihren Daten, Einstellungen, ihrer Adresse und denselben Personen wie bisher. Vorher gibt es ein Backup, und startet die neue nicht, geht die App von selbst zurück. Ab dann aktualisiert der Katalog sie nicht mehr, und einen Wechsel zurück gibt es noch nicht. Um den Wechsel selbst zurückzunehmen, klicke auf der Seite der App auf **Auf dieser bleiben** und mach dann das Update rückgängig.

## Wenn es nicht klappt

- Der Wechsel zu einem Repository wird abgelehnt, weil dessen Release älter ist als das, was läuft: Nimm ein neueres oder folge den Commits. Will das Repository eine andere Art Datenbank, können die Daten nicht mitkommen: Frag, wer die App entwickelt.

## Details

- `PUT /v0/apps/{name}/source` stellt eine App auf ein Repository um. Liegt darin ein App-Manifest (`cell.yaml`), kommen neue Einstellungen mit, und was Personen geändert haben, bleibt. Ohne ändert sich nur das Image. Ein Volume oder eine Datenbank wird nie kleiner: Verlangt das Repository weniger, bleibt die größere Größe. Auch der Assistent eines Admins kann um den Wechsel bitten, er wartet auf das Ja.
- Repository: Ein Release ist ein Versions-Tag wie `v1.4.0`, nie eine Vorabversion oder ein älterer. **Jeder neue Commit** braucht eine App, die einem Branch folgt, und übernimmt jeden Commit innerhalb von 5 Minuten. Umstellen können das nur Personen, keine Agenten. Apps aus einem Archiv, einer Compose-Datei oder einem Manifest aktualisierst du mit einer neuen Installation ([Eine eigene App installieren](https://get.eigen-platform.com/docs/de/guide/own-apps.md)).
- **Neue Versionen deiner eigenen Apps** unter **Updates** gilt für jede App der Firma, die Einstellung **Neue Images** einer App geht vor. Ein Build, der von selbst übernommen wird, tut das zu jeder Tageszeit und ändert nur Version, Digest und Tag. Mehr Zugriff, ausgehende Ports, mehr Speicher oder eine neue App der Firma warten auf einen Admin. Persönliche Apps übernehmen neue Builds ohne.
