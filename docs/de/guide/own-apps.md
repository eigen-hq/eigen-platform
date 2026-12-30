> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Eine eigene App installieren

Betreibe eine App, die nicht im Katalog steht, aus einem Repository, einem Image, einem Archiv, einer Compose-Datei oder einem Manifest.

Auch eine App, die nicht im Katalog steht, kann hier laufen, etwa ein selbst entwickeltes Tool oder eine Open-Source-App: Die Plattform liest sie, bereitet sie vor, zeigt dir, was sie bekommt, und installiert sie, wenn du zustimmst.

Bevor du anfängst: Du brauchst die Rolle Admin und eines davon: den Namen der App, einen Link zu ihrem Git-Repository, ein Container-Image wie `ghcr.io/team/wiki:2.1`, ein Archiv ihrer Dateien (`.zip`, `.tar.gz` oder `.tgz`, bis 100 MB) oder eine Compose-Datei oder ein App-Manifest.

## Die Installation starten

1. Öffne Apps, `https://console.cloud.example.com/apps`, oder den Katalog und klicke auf **Eigene App**.
2. Gib ein, was du hast, und klicke auf **Lesen** (bei einem App-Namen auf **Suchen**). Bei einem Repository füge den Link der Seite ein, die du gerade siehst, etwa eines Branches, eines Ordners oder eines Releases. Bei einem privaten fragt die Plattform gleich dort nach Lesezugriff: ein Token oder ein Schlüssel, den sie erstellt. Sie liest es und zeigt als Bild, was sie gefunden hat: wer die App öffnet, ihre Adresse und was sie mitbringt. Installiert wird noch nichts.
3. Gib der App einen Namen, der auch ihre Adresse ist, und wähle, für wen sie ist: für alle, für einige Gruppen oder **Nur ich** ([Eine App nur für dich nutzen](https://get.eigen-platform.com/docs/de/guide/personal-apps.md)). Schalte darunter ein, was sie von der Plattform braucht, etwa eine Datenbank. Unter **Details** stehen Anmeldung, Ports, Ordner, Einstellungen und Schlüssel.
4. Klicke auf **Vorbereiten**. Hat die App kein Image, baut die Plattform es. Lässt sich nicht mit Regeln klären, wie die App läuft, findet es ein Agent heraus. Du siehst ihm auf der Seite der Installation zu und beantwortest dort seine Fragen.

## Prüfen und installieren

1. Fragt die Seite nach Werten, die nur du kennst, etwa einem API-Schlüssel oder Mail-Passwort, gib sie ein und klicke auf **Speichern** (auch bei mehreren ist es **Speichern**). Sie gehen direkt auf die Plattform, und niemand liest sie zurück.
2. Sieh dir an, was zur App gehört: wer sie öffnen darf, Datenbank, Dateien und Schlüssel. Was ihr mehr Reichweite gibt, steht in Worten unter dem Bild. **Alles, was sie bekommt** öffnet die ganze Liste, dieselbe wie bei einer Genehmigung. Klicke auf **Anpassen**, um sie mit Schaltern zu ändern. YAML schreibt niemand.
3. Klicke auf **Installieren** (oder auf **Aktualisieren** bei einer neuen Version einer App, die schon läuft). Bei einer App für die Firma ist das die Genehmigung.

Ergebnis: Die Plattform installiert die App und prüft, ob sie unter ihrer Adresse antwortet.

## Gut zu wissen

- **Technische Details** unten auf der Seite einer Installation öffnet **Was drinsteckt**: was die App mitbringt, jeden Teil einen Klick tiefer. Bei einer Compose-App steht dort, welche Dienste **In der App** laufen, welche **Von der Plattform** kommen und welche **Weggelassen** sind, mit dem, worauf man dann verzichtet. **Hinzufügen** bereitet die App mit diesem Dienst neu vor.
- Hat die Firma schon eine App für dieselbe Aufgabe, steht das bei der Frage, ob sie installiert werden soll. Das ist nur ein Hinweis: Mach weiter, wenn du beide willst ([Sehen, was deine Apps tun](https://get.eigen-platform.com/docs/de/guide/app-map.md)).
- Bringt die Compose-Datei einer App ClamAV mit, nutzt sie stattdessen den Malware-Scanner der Plattform ([Schadsoftware aus Dateien und Mails fernhalten](https://get.eigen-platform.com/docs/de/guide/quarantine.md)).
- Vor jedem Bau und jeder Installation gleicht die Plattform die Pakete der App mit ihrer Liste schädlicher ab. Ein Fund hält die Installation an, und der Agent kann das Paket ersetzen ([Was bei einem schädlichen Paket zu tun ist](https://get.eigen-platform.com/docs/de/guide/malware.md)).
- Die Seite der Installation zeigt sie als Reise, mit der App an dem Schritt, bei dem sie gerade ist. Klicke auf einen Schritt, um zu sehen, was hineinging und was herauskam. Abbrechen kannst du, bis sie fertig ist. Alle Installationen stehen unter `https://console.cloud.example.com/deploys`: Jede App unterwegs ist ein Kasten, der sich füllt, je weiter sie ist, und daneben steht, was auf dich wartet.
- Eine Kopie einer Open-Source-App mit eigenen Änderungen behält sie auch bei neuen Versionen des Projekts ([Eine App mit eigenen Änderungen betreiben](https://get.eigen-platform.com/docs/de/guide/changed-apps.md)).
- Zum Aktualisieren starte die Installation noch einmal oder klicke auf der Seite der App auf **Aus der Quelle aktualisieren** ([Apps aktuell halten](https://get.eigen-platform.com/docs/de/guide/updates.md)).

## Wenn es nicht klappt

- Der Name ist vergeben: Die Seite sagt, woran, und bietet einen freien an, den du mit einem Tippen übernimmst. Verstößt ein Name gegen die Regeln, steht der Grund dabei.
- Kein Port gefunden: Gib an, auf welchem Port die App lauscht. Er steht in ihrer Dokumentation, oft 80, 3000 oder 8080.
- Die Installation schlägt fehl: Ihre Seite sagt, welcher Schritt es war, warum, und was du tun kannst: einen der vorgeschlagenen Wege noch einmal versuchen, dem Agenten sagen, was er ändern soll, oder Ops fragen.
- Die Installation ist gestoppt: Sie bringt ein als schädlich bekanntes Paket mit. Siehe [Was bei einem schädlichen Paket zu tun ist](https://get.eigen-platform.com/docs/de/guide/malware.md).
- Die Installation wartet: Es fehlt noch ein Geheimnis. Gib es ein.
- Auf ihrer Seite steht, **wartet auf freien Arbeitsspeicher**: Eine App vorzubereiten braucht auf dem ersten Server ein paar Minuten lang Arbeitsspeicher, und dort ist gerade keiner frei. Es geht von selbst weiter, sobald welcher da ist, und nichts Fertiges geht verloren. Damit es schneller geht, pausiere die App, die die Seite nennt, ihre Daten bleiben. Ein weiterer Server hilft hier nicht, weil diese Arbeit auf dem ersten läuft. Reicht der Platz nur für einen Build, beginnt der nächste danach, und ein Build und ein Backup warten aufeinander.
- Die Installation wartet beim Prüfen, weil die Adresse noch kein Zertifikat hat: Die App läuft, aber Let's Encrypt hat das Zertifikat noch nicht ausgestellt, oft weil das Wochenlimit der Domain aufgebraucht ist. An der App liegt es nicht. Ist das Zertifikat da, wird die Installation von selbst fertig, zur genannten Zeit. Der Agent wird nicht gefragt, weil kein Manifest das behebt. Verschwindet die App in der Zwischenzeit, schlägt die Installation mit derselben Ursache fehl.
- Die Quelle ist zu groß: Teile die App auf oder lass weg, was sie nicht braucht.
- Im Log der App steht eine Verbindung mit Zeitüberschreitung: Sie braucht einen weiteren Port ins Internet ([Einer App Zugriff auf ein Gerät im Büro geben](https://get.eigen-platform.com/docs/de/guide/office-devices.md)).

## Details

- Ein Link kann einen Branch, einen Tag, einen Commit und einen Ordner nennen. Seitenlinks von GitHub, GitLab, Forgejo und Gitea funktionieren. Eine Compose-Datei oder ein Manifest fügst du ein oder wählst es als Datei, bis 65.536 Zeichen.
- Ein eigener Job holt das Repository: Git über https oder über ssh auf Port 22, ohne Submodule, mit Grenzen für Größe, Zahl der Dateien und Zeit, nur von öffentlichen Adressen. Beim Lesen wird eine Quelle nie ausgeführt.
- Die Plattform sortiert die Variablen, die sie findet: was nur du eingibst, was sie erzeugt und was sie selbst bereitstellt (Datenbank, Cache, Bucket, Mail, Anmeldung). Postgres oder Redis aus einer Compose-Datei werden zu denen der Plattform.
- Der Agent versucht ein Manifest bei einer persönlichen App bis zu 5 Mal. Images werden auf der Plattform gebaut, in derselben Sandbox, in der persönliche Apps laufen, und über ihren Digest festgehalten. Es läuft also genau das, was du genehmigt hast.
- Antwortet eine App 3 Minuten lang nicht auf ihrer Prüfadresse, schlägt die Installation fehl. Die App bleibt installiert, damit ein Agent den Grund findet. Der Verlauf bleibt gespeichert, ein Neustart der Plattform oder ein geschlossener Browser kostet also nichts.
- Ein Name besteht aus Kleinbuchstaben, Ziffern und Bindestrichen, beginnt mit einem Buchstaben, hat höchstens 40 Zeichen und fängt nicht mit `cell-` an. Ein Update darf höchstens 1 MiB groß sein, so wie der Cluster es speichert.
- Eine App für die Firma ist ein neues Image und gilt als hohes Risiko: Ein Admin genehmigt sie, und keine Einstellung schaltet das aus. Manager können weder eine Installation noch deren Updates genehmigen. Eine App nur für dich installiert sich sofort. Agenten schlagen eine Installation nur vor. Genehmigst du sie in der Aufgabe, ist es deine. Geheime Werte sehen sie nie.
- Geheimnisse stehen nicht in Backups. Eine von Grund auf wiederhergestellte Plattform fragt also neu danach. Jeder Wert kann ein Geheimnis sein, egal wie er heißt: Füge ihn unter **Details** bei den Geheimnissen hinzu oder klicke auf das Schloss neben einer Einstellung. Klingt der Name nach einem Geheimnis, wird er als einfache Einstellung abgelehnt. Auch eine laufende App nimmt neue an ([Eine App installieren](https://get.eigen-platform.com/docs/de/guide/apps.md)).
- Eine eigene App der Firma kann das, was darin geschrieben wird, ins Wissen bringen, für alle, die es in der App lesen dürfen: Ihr Manifest sagt `needs.context: true`, und die App oder ein kleiner Connector daneben schickt die Texte. Die Beschreibung des Manifests zeigt es am Beispiel BookStack.
- Die Plattform behält Image und Quelle der letzten 5 Builds einer App, die liefen, dessen, was läuft, und dessen, was die letzten Änderungen ersetzt haben. Ältere werden von selbst gelöscht, frühestens einen Tag nach dem Ende ihrer Installation. Die einer entfernten App 30 Tage nach dem Entfernen, sobald weder Backup noch Daten von ihr übrig sind. Auf der Seite so einer alten Version steht dann, dass ihre Dateien nicht mehr da sind. Dein Repository oder deine Dateien sind das Original, die Plattform ist kein Archiv dafür.
- Startest du eine Installation noch einmal, wird die Quelle neu gelesen, auf Wunsch von einem anderen Branch, Tag oder Commit, und inzwischen geänderte Einstellungen bleiben. Gibt es die App nicht mehr, wird sie neu installiert.
- Ein Manifest, das gegen die Regeln der Plattform verstößt, wird abgelehnt, bevor jemand es genehmigt. Ein Agent oder Assistent kann ein Manifest auch ohne diesen Ablauf installieren (`installApp`): Die Plattform liest seine Images zuerst an ihrer Registry und lehnt eines ab, das sie nicht lesen kann oder das auf keinem ihrer Server läuft. Läuft es nur auf amd64-Servern, steht das bei der Genehmigung.
