> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Den Server wechseln oder ganz aufhören

Zuerst der Plan, dann jeder Schritt vom letzten Export bis zum Nachweis, dass auf den alten Servern nichts von der Plattform übrig ist.

Nutze das, wenn die Firma mit ihrer Plattform auf einen neuen Server zieht (auf einen eigenen, zu einem Hoster oder von dort auf einen eigenen) oder die Plattform endgültig verlässt. Die Plattform erstellt den Plan aus dem, was sie enthält, bevor sich etwas ändert: was mitkommt, wie lange alle ungefähr warten, was sie merken, was gefährdet ist und was nicht mitkommt. Dann führt sie dich durch die Schritte.

Bevor du anfängst: Du brauchst die Rolle Admin und ein Backup-Ziel (siehe [Den Speicherort für Backups festlegen](https://get.eigen-platform.com/docs/de/guide/backups.md)). Der Umzug läuft über einen Export in diesem Ziel.

## Den Plan ansehen

1. Öffne Backups, `https://console.cloud.example.com/backups`, und klicke auf **Server wechseln**, oder auf **Gehen, anhalten oder löschen** und dort auf **Endgültig gehen**.
2. Oben kannst du zwischen Umziehen und Gehen wechseln.
3. Lies den Plan: was mitkommt, unter **Das merken alle**, was auffällt, wie lange es dauert, **Was verloren gehen kann** und **Was nicht mitkommt**. Noch hat sich nichts geändert. Mit wenig Daten dauerte es in unserem Test 37 Minuten, vom Export bis zur laufenden neuen Plattform. Plane einen Abend oder ein Wochenende ein.

Du kannst auch im Fragefeld fragen, etwa „Wir wollen auf einen neuen Server, was heißt das für uns?“ Die Agenten lesen denselben Plan (`moveOutPlan`).

## Was zurückbleibt

**Was nicht mitkommt** im Plan zeigt es für deine Plattform. Sieh dir zwei Dinge an, bevor du anfängst:

- Die persönlichen Assistenten im Team: Gespräche und Gedächtnis bleiben vorerst auf der alten Plattform.
- Apps, die auf der Plattform gebaut wurden, etwa ein eigenes Werkzeug: Weder das Programm noch seine Daten kommen von selbst mit. Die Daten liegen im Export, aber noch spielt sie kein Knopf wieder ein. Behalte mit so einer App die alte Plattform, bis ihre Daten dort sind, wo du sie brauchst.

## Vor dem Tag des Umzugs

Die ersten beiden Punkte können Tage dauern, fang also früh an. Die laufende Plattform berührt davon nichts.

- Besorg den neuen Server: Ubuntu 24.04 oder 26.04, mindestens so viel Arbeitsspeicher und Festplatte wie jetzt, und die Ports offen. Jeder Schritt steht in der Installationsanleitung: `https://get.eigen-platform.com/docs/de/setup/server/`.
- Mit eigenem Mailserver: Setze beim Anbieter des neuen Servers den Reverse DNS der neuen Adresse auf `mail.cloud.example.com` und lass ausgehende Mail auf Port 25 freigeben. Beides zieht nicht mit um, weil es zur Adresse gehört. So geht es: `https://get.eigen-platform.com/docs/de/setup/mail/`.
- Halte den Zugang zum Backup-Ziel bereit. Die neue Plattform muss den Ordner lesen, in den die alte schreibt, gib ihr also denselben Zugang. Ein neuer Sub-Account, der nur seinen eigenen Ordner sieht, findet den Export nicht.
- Mit eigenem Mailserver: Schreib dir die Einträge SPF und DKIM deiner Domain auf, wie sie jetzt sind. Du brauchst sie, falls du zurückgehst.
- Willst du vorher sehen, ob alles ankommt? Probe es unter einer Testadresse, während die alte Plattform weiterläuft: `https://get.eigen-platform.com/docs/de/setup/try-first/`.
- Stell am Tag davor die TTL der Einträge deiner Domain auf 300 Sekunden oder „5 Minuten“. Dann finden alle den neuen Server innerhalb von Minuten.
- Halte das Notfallblatt bereit ([Eine verlorene Plattform wiederherstellen](https://get.eigen-platform.com/docs/de/guide/lost-cell.md)), und sag dem Team, wann es losgeht.

## Schritt 1: Den letzten Export machen

1. Sag dem Team, dass es aufhören soll zu arbeiten. Was ab jetzt geändert wird, bleibt zurück.
2. Klicke im ersten Schritt des Plans auf **Jetzt exportieren**.
3. Warte, bis der Schritt fertig ist. Mails von außen warten solange beim Absender und kommen später auf der neuen Plattform an.

## Schritt 2: Notieren, was du drüben brauchst

Nach Schritt 3 ist die alte Console weg.

1. Kopiere den Befehl aus dem Schritt „Die Plattform auf dem neuen Server installieren“.
2. Öffne Backups und klicke im Bild auf das Backup-Ziel. Notiere seine Adresse, den Bucket (nur bei Cloud-Speicher) und den **Ordner**, oder fotografiere den Bildschirm.
3. Halte den Zugang zu diesem Speicher bereit. Die Schlüssel sind weg? Erstelle beim Anbieter des Speichers neue, die denselben Bucket öffnen.

## Schritt 3: Die Adresse auf den neuen Server richten

Deine Plattform hat einen Namen vom Namensdienst statt einer eigenen Domain? Dann gilt „Mit einem Namen vom Namensdienst“ weiter unten.

1. Setze beim DNS-Anbieter den Eintrag `*.cloud.example.com` auf die Adresse des neuen Servers.
2. Such nach Einträgen einzelner Namen, die zum alten Server führen, etwa `mail` oder `console`, und ändere sie auch. Sie gehen dem Stern vor.
3. Gibt es auch einen AAAA-Eintrag? Setze ihn auf die IPv6-Adresse des neuen Servers oder lösche ihn. Ein alter verhindert die Zertifikate.

## Schritt 4: Die neue Plattform installieren

1. Führe auf dem neuen Server den Befehl aus Schritt 2 aus. Mit eigener Domain ist es der übliche: `curl -fsSL https://get.eigen-platform.com | bash`.
2. Öffne den Link, der am Ende steht, und leg ein Konto für den Umzug an. Nimm dafür eine andere Mailadresse als bisher, auch mit einem anderen Teil vor dem @, etwa deine private. Mit derselben gilt dein altes Konto als schon vorhanden und bleibt zurück, und deine Apps erkennen dich nicht wieder.
3. Fragt sie, was deine Firma macht, klicke auf **Erst mal umsehen**.

## Schritt 5: Den Backup-Speicher verbinden

Der Ordner ist der Platz im Speicher, an den eine Plattform ihre Backups legt. Der alte ist mit dem Schlüssel der alten Plattform verschlossen, deshalb braucht die neue einen anderen. Den Export findet sie trotzdem, denn er liegt neben den Ordnern.

1. Öffne Backups und klicke auf **Speicherort wählen**, dann auf **Ziel wählen**.
2. Klicke auf **Ich habe schon woanders Platz** und trag denselben Speicher und denselben Zugang ein wie auf der alten Plattform.
3. Trag bei **Ordner** einen neuen Namen ein, etwa `cloud.example.com-2`. Nimm nicht den der alten Plattform.
4. Nur bei Cloud-Speicher: Klicke auf **Ändern** und trag auch den Bucket der alten Plattform ein. Sonst erstellt die neue einen eigenen und findet den Export nicht.
5. Klicke auf **Prüfen und verwenden**.

## Schritt 6: Alles hereinholen

1. Klicke unter Backups auf **Etwas wiederherstellen**, dann auf **Alles**, dann auf **Umziehen oder hierher holen**, und geh zu **Plattform hierher holen**.
2. Klicke bei deinem Export auf **Hineinsehen**. Du siehst, was mitkommt.
3. Klicke auf **Alles hierher holen** und warte, bis jede App da ist. Die Seite kannst du schließen.
4. Klicke auf **Einladungen senden**. Alle wählen ein neues Passwort und verbinden ihr Handy neu. Für alle, die nur ein Postfach auf dieser Plattform haben, zeigt die Liste ein Einmalpasswort: Gib es selbst weiter.
5. Melde dich mit deinem alten Konto an und entferne das für den Umzug.
6. Rolle die Apps, die auf der alten Plattform gebaut wurden, neu aus ([Eine eigene App installieren](https://get.eigen-platform.com/docs/de/guide/own-apps.md)). Liegt ihr Quelltext in einem Forgejo auf der Plattform, ist es jetzt da. Ein privates Repository fragt noch einmal nach dem Lesezugriff.

Mehr zu diesem Schritt: [Alles mitnehmen oder zu einer anderen Plattform umziehen](https://get.eigen-platform.com/docs/de/guide/move-out.md).

## Schritt 7: Nach der Mail sehen

Nur mit eigenem Mailserver.

1. Öffne in der neuen Console Mail und sieh dir die Einträge deiner Domain an.
2. Ändere beim DNS-Anbieter jeden, der nicht **Eingetragen** ist. DKIM ist immer neu, weil der Schlüssel eine Plattform nie verlässt. SPF braucht die Adresse des neuen Servers. Verschickt der alte noch Mail, etwa für deine Website, nenne beide.
3. Erstelle neue Mail-Passwörter für die Mailprogramme im Team ([Postfächer einrichten](https://get.eigen-platform.com/docs/de/guide/mailboxes.md)).

Die wartenden Mails kommen von selbst, meist innerhalb von Stunden.

## Schritt 8: Beende die Plattform hier

Warte, bis drüben alles läuft und die Daten deiner eigenen Apps sicher sind. Bis dahin kannst du zurück: siehe „Doch bleiben“.

Prüfe auf der neuen:

- Du und eine zweite Person könnt euch anmelden.
- Jede App öffnet sich und zeigt, woran ihr zuletzt gearbeitet habt.
- Mit eigenem Mailserver: Eine Mail an dich kommt an, und eine von dir erreicht eine Adresse außerhalb.
- Auf der Seite Backups ist alles gesichert, und du hast das neue Notfallblatt heruntergeladen.

Schalte den alten Server dann aus und lass ihn eine Woche stehen. Fehlt etwas? Schalte ihn wieder ein, es ist alles noch da. Lösche erst danach:

1. Schalte den alten Server ein und melde dich auf ihm an. Tippe `hostname -I`. Steht dort die Adresse des neuen Servers, hör auf: Du bist auf dem falschen.
2. Führe `sudo cell-remove --purge` aus. Am Ende steht der Nachweis, dass dort nichts von der Plattform übrig ist.
3. Bewahre das alte Notfallblatt auf, solange du etwas von früher brauchen könntest. Nur damit lassen sich die alten Backups öffnen.
4. Klicke auf der neuen Plattform dort, wo du den Export hereingeholt hast, neben ihm auf **Löschen**. Er ist nicht verschlüsselt.
5. Kündige den alten Server bei seinem Anbieter. Bis dahin bezahlst du ihn weiter.

Achtung: Wähle nie, auch die Backups zu löschen. Die neue Plattform hat ihre im selben Speicher.

Ergebnis: Die Plattform läuft auf dem neuen Server unter derselben Adresse, mit den Apps und ihren Daten, allen Konten und Gruppen, den Postfächern, dem Wissen und den Einstellungen.

## Mit einem Namen vom Namensdienst

Klicke in Schritt 3 auf **names.env herunterladen** und leg die Datei auf dem neuen Server als `/etc/cell/names.env` ab, bevor du dort installierst. Den Befehl zeigt der Plan. Die Installation übernimmt den Namen, und die alte Plattform lässt ihn ab dann in Ruhe.

Wer diese Datei hat, bestimmt, wohin deine Adresse führt. Gib sie nur dem Hoster, der die Plattform für dich installiert.

## Wenn jemand die Plattform für dich hostet

Der Plan ist derselbe, mit diesen Unterschieden:

- Liegen deine Backups im Speicher des Hosters, beginnt der Plan mit einem eigenen Backup-Ziel: Jener Speicher endet mit deinem Vertrag, und der letzte Export darin auch. Klicke auf **Eigenen Speicherort wählen**. Der Schritt verschwindet, sobald die Backups dorthin gehen.
- Zugriff auf den Server brauchst du nicht. Den Namen der Plattform, falls er vom Namensdienst stammt, lädst du im Plan als Datei herunter.
- Der Hoster kann die neue Plattform schon bei der Installation alles hereinholen lassen (`CELL_MOVE_IN`). Dann geschehen die Schritte 5 und 6 von selbst, alle bekommen ihre Einladung per Mail, und die Admins eine Mail, was kam und was fehlt.
- Statt die Plattform selbst zu entfernen, kündigst du im letzten Schritt beim Hoster. Er löscht sie dann mitsamt den Servern. Hast du einen eigenen Server hinzugefügt, führe dort vorher `sudo cell-remove` aus.

Übernimmst du den Server mitsamt der Plattform, und nur der Hoster geht, führt er die Installation noch einmal mit `CELL_HOSTING=none` aus. Sein Vertrag und sein Support-Konto sind dann von der Plattform verschwunden, und am Ende steht, was vielleicht noch ihm gehört: SSH-Schlüssel auf dem Server, das Backup-Ziel und der Zugang zum Mailserver. Ersetze, was nicht dir gehört.

## Doch bleiben

Bis du die alte Plattform beendest, kannst du bleiben.

1. Richte die Adresse zurück, falls du sie schon umgestellt hast. Dann geht die alte Console wieder auf. Bei einer eigenen Domain setzt du den Eintrag wieder auf den alten Server. Hat der neue Server einen Namen vom Namensdienst schon übernommen, führe auf dem ersten Server der alten Plattform `sudo k3s kubectl -n cell-system delete configmap cell-names-address` aus: Sie holt sich den Namen innerhalb von zehn Minuten zurück, und der neue Server lässt ihn in Ruhe.
2. Mit eigenem Mailserver: Setz SPF und DKIM auf die Einträge zurück, die du dir aufgeschrieben hast. Mails, die inzwischen auf dem neuen Server angekommen sind, bleiben dort. Exportiere sie dort, bevor du ihn leerst.
3. Klicke auf der Seite Mail, in deinem Eingang oder im ersten Schritt des Plans auf **Mails wieder annehmen**. Die wartenden Mails kommen dann hierher.

## Endgültig gehen

1. Mach den letzten Export, wie oben.
2. Bewahre den Export auf, wo du willst. Er bleibt in deinem Backup-Ziel unter `exports/`, **Herunterladen** gibt ihn dir als ein Zip. Die `README.md` darin sagt, was wo liegt, in Formaten, die jeder Computer öffnet, und die `kubernetes.yaml` jeder App, wie sie lief: Jedes Kubernetes, oder Podman auf einem einzelnen Computer, betreibt sie ohne die Plattform.
3. Leite deine Mails um (nur mit eigenem Mailserver): Setze den MX-Eintrag deiner Mail-Domain innerhalb von ein bis zwei Tagen auf deinen neuen Mailanbieter, weil Absender es nur ein paar Tage lang versuchen. Die wartenden Mails kommen von selbst dorthin. Die Postfächer bringst du aus dem Ordner `mail/` des Exports dorthin (Apple Mail und Thunderbird importieren mbox-Dateien).
4. Entferne die Plattform von deinen Servern: Führe auf dem Server `sudo cell-remove --purge` aus, oder klicke auf **Oder von hier aus** ([Die Plattform anhalten oder löschen](https://get.eigen-platform.com/docs/de/guide/end-the-cell.md)). Auch von den hinzugefügten Servern verschwindet sie damit.

Ergebnis: Auf deinen Servern ist nichts von der Plattform übrig. Der Export in deinem Backup-Ziel enthält alles, was die Firma dort hatte.

## Was cell-remove tut

`sudo cell-remove` fragt zuerst, was weg soll: nur die Plattform, auch die Daten auf den Servern oder auch die Backups ([Die Plattform anhalten oder löschen](https://get.eigen-platform.com/docs/de/guide/end-the-cell.md)). `--purge` steht für das Zweite. Dann sagt es, was es entfernt, und du tippst zur Bestätigung ein Wort. Es dauert ein paar Minuten: Kubernetes und jeder Container, die Daten der Apps auf diesem Server, die Dienste der Plattform, Firewall-Regeln, Einstellungen des Kernels, die Pakete der Installation und jede Datei der Plattform, das Programm selbst zuletzt. Danach prüft es den Server für sich (Dateien, Dienste, Firewall, Netzwerkverbindungen, Mounts, Prozesse, Speichersitzungen, Pakete) und endet mit:

```
  ✓ Nothing of the cell is left on this machine
```

`sudo cell-remove --check` sagt nur, was von der Plattform noch auf einem Server ist, jederzeit.

Ein hinzugefügter Server, der nicht antwortet, etwa weil er aus ist, steht am Ende da: Führe dort `sudo cell-remove` aus, sobald er wieder läuft.

Achtung: Mit `--purge` endet die ganze Plattform endgültig, und die Daten auf ihren Servern gehen mit. Bewahre vorher einen vollständigen Export auf. Um einen Server herauszunehmen, während die Plattform weiterläuft, nimm die Seite Server, die zuerst seine Apps verschiebt ([Einen Server herausnehmen](https://get.eigen-platform.com/docs/de/guide/remove-machine.md)).

## Wenn es nicht klappt

- Der letzte Export ist gescheitert oder enthält eine App nicht vollständig: Der Plan nennt sie unter **Was verloren gehen kann**. Repariere die App und exportiere noch einmal.
- Die neue Plattform sagt „Aktualisiere zuerst diese Plattform und hol den Export dann hierher“: Die alte läuft mit einer neueren Version. Aktualisiere die neue und sieh dann noch einmal hinein. Umgekehrt ist nichts zu tun: Ein Export aus einer älteren Version kommt herein, wie er ist. Zu alt sind nur Exporte aus den ersten Wochen der Plattform, weil ihnen die Schlüssel der Apps fehlen: Mach auf der alten einen neuen.
- Die neue Plattform bekommt ihre Zertifikate nicht: Der Eintrag deiner Domain zeigt noch nicht auf den neuen Server. Prüfe ihn und starte die Installation noch einmal.
- Der Mailserver lässt neue Mails nicht warten, deshalb begann der Export nicht: Mails kommen an wie bisher. Sieh auf der Seite Mail nach, `https://console.cloud.example.com/mail`, und klicke dann noch einmal auf **Jetzt exportieren**.
- Der neue Server startete neu, während alles hereinkam: Es geht innerhalb von zwei Minuten von selbst weiter, und nichts kommt doppelt. Nach drei Neustarts hört es auf und sagt es: Klicke auf **Neu starten**, dann holt es nur, was noch fehlt.
- Die Admins bekommen eine Mail „Ein anderer Server belegt den Namen der Plattform“: Der neue Server hat den Namen wie geplant übernommen. Beende die alte Plattform mit `sudo cell-remove`, oder siehe „Doch bleiben“.
- cell-remove sagt, dass noch etwas da ist: Es nennt jedes davon. Führe noch einmal `sudo cell-remove --purge --yes` aus. Bleibt es, starte den Server neu und führe `sudo cell-remove --check` aus.

## Details

- Für einen Assistenten: Die Schritte 4 und 8 laufen über SSH, die anderen in der Console oder über die MCP-Werkzeuge der Plattform (`moveOutPlan`), für die er sich auf der neuen Plattform neu anmelden muss. Über SSH ohne Terminal heißt der letzte Schritt `cell-remove --purge --yes`. Der Auftrag, umzuziehen und den alten Server abzuschalten, ist noch nicht das Ja zum Löschen: Sag, was endgültig weg ist, warte die Woche ab und frag noch einmal.
- Passwörter und zweite Faktoren verlassen eine Plattform nie: Auf der neuen legen alle über eine Einladung neue fest, und die Apps kennen sie wie bisher.
- Mails von außen warten ab dem letzten Export beim Mailserver des Absenders. Er versucht es ein paar Tage lang, mancher nur einen, und sie kommen an, sobald die Adresse zur neuen Plattform führt. Die Mailprogramme im Team senden und lesen weiter auf der alten. Was sie nach dem Export senden, geht hinaus, aber die Kopie davon bleibt dort. Nach einem Tag Warten erinnert eine Mail die Admins, damit es niemand vergisst.
- In der ersten Woche antwortet auch eine neue Plattform bei unbekannten Adressen „später noch einmal versuchen“, statt die Mail zurückzuschicken: Vielleicht sind die Personen noch unterwegs. Danach geht Mail an eine unbekannte Adresse wie üblich an den Absender zurück.
- Das Support-Konto des Hosters zieht nie mit um.
- Die Grenzen des Kernels, die die Plattform erhöht hat (Netzwerkpuffer, überwachte Dateien), sind nach dem nächsten Neustart des Servers wieder die des Systems.
