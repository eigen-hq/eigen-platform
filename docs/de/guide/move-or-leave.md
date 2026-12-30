> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Den Server wechseln oder ganz aufhören

Zuerst der Plan, dann jeder Schritt vom letzten Export bis zum Nachweis, dass auf den alten Servern nichts von der Plattform übrig ist.

Nutze das, wenn die Firma mit ihrer Plattform auf einen neuen Server zieht (auf einen eigenen, zu einem Hoster oder von dort auf einen eigenen) oder die Plattform endgültig verlässt. Die Plattform erstellt den Plan aus dem, was sie enthält, bevor sich etwas ändert: was mitkommt, wie lange alle ungefähr warten, was sie merken, was gefährdet ist und was nicht mitkommt. Dann führt sie dich durch die Schritte.

Bevor du anfängst: Du brauchst die Rolle Admin und ein Backup-Ziel (siehe [Den Speicherort für Backups festlegen](https://get.eigen-platform.com/docs/de/guide/backups.md)). Der Umzug läuft über einen Export in diesem Ziel.

## Den Plan ansehen

1. Öffne Backups, `https://console.cloud.example.com/backups`, und klicke auf **Server wechseln**, oder auf **Gehen, anhalten oder löschen** und dort auf **Endgültig gehen**.
2. Oben kannst du zwischen Umziehen und Gehen wechseln.
3. Lies den Plan: was mitkommt, unter **Das merken alle**, was auffällt, wie lange es dauert, **Was verloren gehen kann** und **Was nicht mitkommt**. Noch hat sich nichts geändert.

Du kannst auch im Fragefeld fragen, etwa „Wir wollen auf einen neuen Server, was heißt das für uns?“ Die Agenten lesen denselben Plan (`moveOutPlan`).

## Vor dem Tag des Umzugs

Die ersten beiden Punkte können Tage dauern, fang also früh an. Die laufende Plattform berührt davon nichts.

- Besorg den neuen Server: Ubuntu 24.04 oder 26.04, mindestens so viel Arbeitsspeicher und Festplatte wie jetzt, und die Ports offen. Jeder Schritt steht in der Installationsanleitung: `https://get.eigen-platform.com/docs/de/setup/server/`.
- Mit eigenem Mailserver: Setze beim Anbieter des neuen Servers den Reverse DNS der neuen Adresse auf `mail.cloud.example.com` und lass ausgehende Mail auf Port 25 freigeben. Beides zieht nicht mit um, weil es zur Adresse gehört. So geht es: `https://get.eigen-platform.com/docs/de/setup/mail/`.
- Halte den Zugang zum Backup-Ziel bereit. Die neue Plattform muss den Ordner lesen, in den die alte schreibt, gib ihr also denselben Zugang. Ein neuer Sub-Account, der nur seinen eigenen Ordner sieht, findet den Export nicht.
- Halte das Notfallblatt bereit ([Eine verlorene Plattform wiederherstellen](https://get.eigen-platform.com/docs/de/guide/lost-cell.md)), und sag dem Team, wann es losgeht.

## Auf einen neuen Server umziehen

1. Mach den letzten Export. Klicke im ersten Schritt auf **Jetzt exportieren**. Sag dem Team, dass es aufhören soll zu arbeiten: Was danach geändert wird, bleibt zurück. Ab jetzt warten Mails von außen beim Absender: Der eigene Mailserver antwortet „später noch einmal versuchen“, damit keine Mail hier zurückbleibt. Der Schritt ist fertig, sobald ein höchstens einen Tag alter Export vollständig ist.
2. Kopiere den Befehl aus dem Schritt „Die Plattform auf dem neuen Server installieren“ an einen Ort außerhalb der Plattform, und dazu, wohin die Backups gehen, wie es unter Backups steht: Mit dem nächsten Schritt ist diese Console weg.
3. Richte die Adresse auf den neuen Server. Bei einer eigenen Domain setzt du beim DNS-Anbieter den Eintrag `*.cloud.example.com` auf dessen Adresse. Einträge einzelner Namen, etwa `mail` oder `console`, gehen dem Stern vor: Ändere auch die, die zum alten Server führen. Bei einem Namen vom Namensdienst klickst du in diesem Schritt stattdessen auf **names.env herunterladen** und legst die Datei auf dem neuen Server als `/etc/cell/names.env` ab (der Schritt zeigt den Befehl), oder gibst ihre Zeilen dem Hoster, der die Plattform für dich installiert: Die Installation übernimmt den Namen, und die alte Plattform lässt ihn ab dann in Ruhe. Wer diese Datei hat, bestimmt, wohin deine Adresse führt, gib sie also niemandem sonst. Sobald die Adresse zum neuen Server führt, ist die alte Console weg.
4. Installiere die Plattform auf dem neuen Server mit dem Befehl aus dem Schritt, oder lass deinen Hoster eine mit deiner Adresse installieren. Öffne den Link, der am Ende steht, und leg dein Konto an. Nimm dafür eine andere Mailadresse als bisher, auch mit einem anderen Teil vor dem @: Sonst gilt dein altes Konto als schon vorhanden, bleibt zurück, und deine Apps erkennen dich nicht wieder. Nach dem Umzug meldest du dich mit dem alten an und entfernst dieses. Fragt sie, was deine Firma macht, klicke auf **Erst mal umsehen**. Leg dann unter Backups das Backup-Ziel fest: derselbe Speicherort und Zugang wie bisher, aber bei **Ordner** ein neuer Name, etwa `cloud.example.com-2`. Bei Cloud-Speicher trägst du unter **Ändern** auch den Bucket der alten Plattform ein, sonst erstellt die neue einen eigenen. Der alte Ordner ist mit dem Backup-Schlüssel der alten Plattform verschlossen, die neue kann dort also nicht weiter sichern. Den Export findet sie trotzdem. Ein Hoster kann die neue Plattform auch schon bei der Installation alles hereinholen lassen (`CELL_MOVE_IN`, siehe die Installationsanleitung): Dann geschieht der nächste Schritt von selbst, alle bekommen ihre Einladung per Mail, und die Admins eine Mail, was kam und was fehlt.
5. Hol alles herein: Backups, **Etwas wiederherstellen**, **Alles**, **Plattform hierher holen**. Klicke bei deinem Export auf **Hineinsehen**, **Alles hierher holen**, dann **Einladungen senden** ([Alles mitnehmen oder zu einer anderen Plattform umziehen](https://get.eigen-platform.com/docs/de/guide/move-out.md)). Alle wählen ein neues Passwort und verbinden ihr Handy neu. Wer nur ein Postfach auf dieser Plattform hat, bekommt keine Mail: Für diese Personen zeigt die Liste ein Einmalpasswort zum Weitergeben. Mailprogramme brauchen ein neues Mail-Passwort. Bei jeder App steht am Ende, was kam. Die wartenden Mails kommen von selbst, meist innerhalb von Stunden.
6. Sieh nach deiner Mail, nur mit eigenem Mailserver. Öffne in der neuen Console Mail: Dort wird jeder Eintrag deiner Domain geprüft. Der für DKIM ist neu, weil dieser Schlüssel eine Plattform nie verlässt, und der für SPF nennt die neue Adresse, falls deiner Adressen aufzählt. Ändere, was nicht **Eingetragen** ist ([Den Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md)).
7. Beende die Plattform hier, sobald drüben alles läuft. Führe auf dem alten Server `sudo cell-remove --purge` aus. Das entfernt sie zuerst von den hinzugefügten Servern, dann vom ersten, und endet mit dem Nachweis, dass dort nichts von ihr übrig ist. Die Backups bleiben in ihrem alten Ordner, und nur das alte Notfallblatt öffnet sie: Bewahre es auf, solange du etwas von früher brauchen könntest. Lösche danach den Export aus dem Backup-Ziel: Er ist nicht verschlüsselt.

Ergebnis: Die Plattform läuft auf dem neuen Server unter derselben Adresse, mit jeder App und ihren Daten, allen Konten und Gruppen, den Postfächern, dem Wissen und den Einstellungen. Warten müssen alle etwa so lange, wie der Plan sagt, vom letzten Export, bis die neue Plattform läuft.

## Wenn jemand die Plattform für dich hostet

Der Plan ist derselbe, mit drei Unterschieden:

- Liegen deine Backups im Speicher des Hosters, beginnt der Plan mit einem eigenen Backup-Ziel: Jener Speicher endet mit deinem Vertrag, und der letzte Export darin auch. Klicke auf **Eigenen Speicherort wählen**. Der Schritt verschwindet, sobald die Backups dorthin gehen.
- Zugriff auf den Server brauchst du nicht. Den Namen der Plattform, falls er vom Namensdienst stammt, lädst du im Plan als Datei herunter.
- Statt die Plattform selbst zu entfernen, kündigst du im letzten Schritt beim Hoster. Er löscht sie dann mitsamt den Servern. Hast du einen eigenen Server hinzugefügt, führe dort vorher `sudo cell-remove` aus.

Übernimmst du den Server mitsamt der Plattform, und nur der Hoster geht, führt er die Installation noch einmal mit `CELL_HOSTING=none` aus. Sein Vertrag und sein Support-Konto sind dann von der Plattform verschwunden, und am Ende steht, was vielleicht noch ihm gehört: SSH-Schlüssel auf dem Server, das Backup-Ziel und der Zugang zum Mailserver. Ersetze, was nicht dir gehört.

## Doch bleiben

Bis du die alte Plattform beendest, kannst du bleiben.

1. Richte die Adresse zurück, falls du sie schon umgestellt hast. Dann geht die alte Console wieder auf. Bei einer eigenen Domain setzt du den Eintrag wieder auf den alten Server. Hat der neue Server einen Namen vom Namensdienst schon übernommen, führe auf dem ersten Server der alten Plattform `sudo k3s kubectl -n cell-system delete configmap cell-names-address` aus: Sie holt sich den Namen innerhalb von zehn Minuten zurück, und der neue Server lässt ihn in Ruhe.
2. Klicke auf der Seite Mail, in deinem Eingang oder im ersten Schritt des Plans auf **Mails wieder annehmen**. Die wartenden Mails kommen dann hierher.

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

- Passwörter und zweite Faktoren verlassen eine Plattform nie: Auf der neuen legen alle über eine Einladung neue fest, und die Apps kennen sie wie bisher.
- Mails von außen warten ab dem letzten Export beim Mailserver des Absenders. Er versucht es ein paar Tage lang, mancher nur einen, und sie kommen an, sobald die Adresse zur neuen Plattform führt. Die Mailprogramme im Team senden und lesen weiter auf der alten. Was sie nach dem Export senden, geht hinaus, aber die Kopie davon bleibt dort. Nach einem Tag Warten erinnert eine Mail die Admins, damit es niemand vergisst.
- In der ersten Woche antwortet auch eine neue Plattform bei unbekannten Adressen „später noch einmal versuchen“, statt die Mail zurückzuschicken: Vielleicht sind die Personen noch unterwegs. Danach geht Mail an eine unbekannte Adresse wie üblich an den Absender zurück.
- Das Support-Konto des Hosters zieht nie mit um.
- Die Grenzen des Kernels, die die Plattform erhöht hat (Netzwerkpuffer, überwachte Dateien), sind nach dem nächsten Neustart des Servers wieder die des Systems.
