> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Bekannte Sicherheitslücken in deinen Apps schließen

Sieh, welche Apps bekannte Sicherheitslücken haben, wie ernst sie sind, und installiere das Update, das sie schließt.

Jede App nutzt Software, die andere geschrieben haben, und jede Woche findet jemand irgendwo eine Schwachstelle. Jede Nacht vergleicht die Plattform, was jede App mitbringt, mit einer öffentlichen Liste bekannter Lücken (CVEs) und sagt dir, wenn etwas zu tun ist. Bei den meisten musst du nichts tun: Sie schließen sich mit dem nächsten Update der App.

## Sehen, wie es steht

Öffne Sicherheit unter `https://console.cloud.example.com/security` und klicke auf **Bekannte Lücken**. Jede App hat eine Zeile: ein Licht für jede ernste Lücke (kritisch oder hoch), ein großes für eine kritische, hell, wo ein neueres Paket sie schon behebt. Neben den Lichtern steht, wie sie verschwinden:

- Es wartet auf deine Genehmigung: Im Katalog gibt es eine neuere Version, die sie wahrscheinlich schließt, und diese App aktualisiert sich nur mit deinem Ja. Nur das färbt die Schicht orange.
- Es kommt im Zeitfenster für Updates von selbst: Die App aktualisiert sich selbst. Zu tun ist nichts.
- „Lösung noch nicht in der App“: Das Paket ist repariert, aber noch keine Version der App enthält es.
- „Noch ohne Lösung“: Niemand hat bisher eine veröffentlicht.

Klicke auf eine App: Sie zeigt die Version, die die ernsten Lücken schließt, und **Jetzt aktualisieren** nimmt sie sofort. Unter **Details** steht die Liste: jede Lücke mit dem Paket, der Version, die läuft, und der, die sie schließt. Klicke auf den Namen einer Lücke, um mehr zu lesen. Ein Link unter der Liste zeigt auch die mittleren und niedrigen. Auf der Seite der App öffnet **Sicherheitslücken** unter **Schutz** dieselbe Liste.

## Das Update installieren

1. Wartet ein Update, hat der Agent es sich schon angesehen: Auf der Seite Start steht es mit Version und Grund. Stimme dort zu, oder klicke bei den Lücken auf **Jetzt aktualisieren**.
2. Die Plattform sichert die App zuerst, aktualisiert sie und geht von selbst zurück, wenn es nicht klappt ([Apps aktuell halten](https://get.eigen-platform.com/docs/de/guide/updates.md)).

Ergebnis: Die Prüfung in der nächsten Nacht zeigt, welche Lücken weg sind. Eine, die bleibt, steckt noch in der neuen Version. Dann steht dort „Lösung noch nicht in der App“.

## Gut zu wissen

- Eine Lücke ist eine Schwachstelle, die jemand ausnutzen könnte, kein Beweis, dass es jemand getan hat. Ernst heißt kritisch oder hoch, so wie die Liste sie einstuft. Mittlere und niedrige werden gezählt, färben aber nie etwas orange.
- Lücken im Kern des Servers (dem Kernel) fehlen: Das Image einer App enthält solche Dateien, nutzt sie aber nie.
- Die Liste liegt als Kopie auf deiner Plattform, jede Nacht um 3 Uhr in deren Zeitzone erneuert, solange du eine App betreibst. Kein Name deiner Software geht hinaus.
- Pakete, die zum Stehlen gemacht sind, prüft etwas anderes, und das hält die App an ([Was bei einem schädlichen Paket zu tun ist](https://get.eigen-platform.com/docs/de/guide/malware.md)).

## Wenn es nicht klappt

- „Noch nicht geprüft“: Die Plattform liest eine App innerhalb von Minuten nach dem Start und vergleicht sie in der nächsten Runde, ein paar Minuten später. Bei deiner ersten App holt sie zuerst die Liste, das dauert ein paar Minuten länger.
- „Ließ sich nicht prüfen“: Der Scanner konnte die Software nicht lesen. Der Grund steht daneben, und wie es weitergeht. Eine Prüfung fordert den nötigen Arbeitsspeicher an und läuft nur, wo so viel frei ist. Wartet eine 15 Minuten auf einen Server mit Platz, folgt der nächste Versuch einen Tag später, früher, wenn ein Server mehr Arbeitsspeicher bekommt. Reicht er einer Prüfung nicht, startet sie sofort mit dem Doppelten neu, bis 2 GiB. Software, die mehr braucht, wird erst mit einer neuen Version der App wieder gelesen. Nichts anderes auf dem Server ist davon betroffen. Andere Fehler werden einen Tag später erneut versucht.
- Die Plattform warnt, dass ihre Liste bekannter Lücken veraltet ist: Sie konnte drei Tage lang keine neue holen. Prüfe, ob sie das Internet erreicht. Sie versucht es jede Stunde erneut.

## Details

- Der Scanner ist Trivy. Liest die Plattform das Image einer App für die Prüfung auf Schadsoftware, schreibt sie auch jedes Paket darin auf (eine Stückliste, SBOM). Ein Job vergleicht diese Listen nach jeder neuen Kopie mit der Datenbank von Trivy, eine App nach der anderen und mit niedriger Priorität.
- Apps, die du selbst gebaut hast, bekommen die Zahlen, aber keine Empfehlung. Installiere sie neu, um neuere Pakete zu übernehmen.
- Skripte und Assistenten nutzen `getVulnerabilities`: die Apps und was bei jeder zu tun ist, oder mit `app` die Lücken einer App ab der Stufe `min` (ab Werk `high`). `getApp` enthält die Zahlen.
