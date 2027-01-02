> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Den Server wechseln oder ganz aufhören

Alles kommt mit: Apps, Daten, Konten mit Passwort und die Mails. Jeder Schritt steht auf einer Seite.

Nutze das, wenn die Firma mit ihrer Plattform auf einen neuen Server zieht oder die Plattform endgültig verlässt. Die Plattform erstellt den Plan aus dem, was sie enthält, bevor sich etwas ändert: was mitkommt, wie lange alle warten, was sie merken und was bleibt.

Du brauchst nur mehr Platz? Dafür musst du nicht umziehen. Die meisten Anbieter vergrößern einen Server an Ort und Stelle: Backup machen, herunterfahren, nächste Größe wählen, starten. Adresse und Daten bleiben. Oder nimm einen zweiten dazu ([Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md)).

Bevor du anfängst: Du brauchst die Rolle Admin und ein Backup-Ziel (siehe [Den Speicherort für Backups festlegen](https://get.eigen-platform.com/docs/de/guide/backups.md)). Der neue Server beginnt mit dem, was dort liegt.

## Den Plan ansehen

1. Öffne Backups, `https://console.cloud.example.com/backups`, und klicke auf **Server wechseln**, oder auf **Gehen, anhalten oder löschen** und dort auf **Endgültig gehen**.
2. Lies den Plan: Unter **Details** steht, was alle merken und was zurückbleibt. Immer nur ein Schritt ist offen; klicke auf einen anderen, um ihn zu lesen. Noch hat sich nichts geändert.

Du kannst auch im Fragefeld fragen, etwa „Wir wollen auf einen neuen Server, was heißt das für uns?“ Die Agenten lesen denselben Plan (`moveOutPlan`).

## Was mitkommt

Die Adresse, alle Apps mit ihren Daten und Schlüsseln, auch die auf der Plattform gebauten, alle Konten mit Passwort und Handy, die Postfächer, das Wissen, die Einstellungen und die Backups. Mails von außen warten solange und kommen auf dem neuen Server an.

Die persönlichen Assistenten ziehen mit Gesprächen, Gedächtnis, Gelerntem und Einstellungen um. Alle melden ihren auf dem neuen Server wieder an und verbinden seine Tools neu. Anmeldungen in seinem Browser und installierte Programme bleiben zurück.

Zwei weitere Dinge bleiben: Apps, die jemand für sich ausprobiert, und der Platz einer App. Lief eine App nur auf Servern an einem Standort oder auf vertrauenswürdigen und hat die neue Plattform keinen davon, läuft sie auf denen, die da sind. Die Mail am Ende nennt sie.

Die Apps sind weg, von dem Moment an, in dem die Plattform sie schließt, bis der neue Server läuft: etwa eine Stunde. Nimm einen Abend.

## Schritt 1: Den neuen Server besorgen

Das kann Tage dauern, fang also früh an. Der Plan sagt, wie viel Arbeitsspeicher und Festplatte er braucht und welche Ports. Jeder Schritt: `https://get.eigen-platform.com/docs/de/setup/server/`.

Stell am Tag davor die TTL der Einträge deiner Domain auf 300 Sekunden oder „5 Minuten“: Dann finden alle den neuen Server innerhalb von Minuten. Willst du vorher sehen, ob alles ankommt? Probe es unter einer Testadresse: `https://get.eigen-platform.com/docs/de/setup/try-first/`.

Mit eigenem Mailserver: Setze beim Anbieter den Reverse DNS der neuen Adresse auf `mail.cloud.example.com` und lass ausgehende Mail auf Port 25 freigeben: Gib die Adresse im Plan ein, dann zeigen **Reverse DNS eintragen** und **Port 25 öffnen**, was du wo einträgst. Beides zieht nicht mit um, weil es zur Adresse gehört. So geht es: `https://get.eigen-platform.com/docs/de/setup/mail/`.

## Schritt 2: Die Seite für den neuen Server speichern

Klicke auf **Seite herunterladen** und speichere sie auf deinem eigenen Computer. Darauf steht jeder weitere Schritt mit Befehl und Code, denn die Console ist weg, wenn du sie brauchst. Dein Notfallblatt ersetzt sie nicht: Darauf fehlen die DNS-Einträge. Ändern sich diese oder der Ort deiner Backups danach noch, bittet dich der Plan, sie neu zu speichern.

Achtung: Wer die Seite hat, kann alle eure Backups lesen. Schick sie niemandem.

Sag dann deinem Team Bescheid: Wähle im Plan Tag und Uhrzeit und klicke auf **Mail senden**. Alle lesen, wann und wie lange die Apps nicht erreichbar sind. **Anderer Zeitpunkt** und **Absage senden** erreichen dieselben Leute.

## Schritt 3: Den Umzug starten

1. Klicke auf **Umzug starten**. Pflegt die Plattform DNS-Einträge selbst, trag die Adresse des neuen Servers ein: Sie ändert diese und nennt dir die, die du selbst änderst (Schritt 4).
2. Klicke auf **Umzug jetzt starten**. Die Plattform sichert alle Apps, während alle arbeiten, schließt dann die Apps, sichert, was sich seither geändert hat, und hält an. Du siehst, wie weit sie ist.

Kommt etwas dazwischen? Klicke auf **Doch hierbleiben**: Die Apps gehen wieder auf, und Mail kommt an. Scheitert ein Backup, bricht die Plattform den Umzug selbst ab und sagt, warum.

## Schritt 4: Die DNS-Einträge ändern

Der Plan und die Seite zeigen jeden Eintrag und was jetzt darin steht. Trag beim DNS-Anbieter stattdessen die Adresse des neuen Servers ein. Gibt es auch einen AAAA-Eintrag? Setze ihn auf die IPv6-Adresse des neuen Servers oder lösche ihn: Ein alter verhindert die Zertifikate. Ein Name vom Namensdienst zieht von selbst um.

## Schritt 5: Den neuen Server starten

1. Führe auf dem neuen Server den Befehl von der Seite aus und füge den Code ein, wenn er danach fragt.
2. Öffne die Console wie immer und melde dich an wie bisher. Unter Backups siehst du, wie die Apps ankommen, und die Admins bekommen eine Mail, sobald alle da sind.
3. Klicke dort auf **Neues Blatt laden** und bewahre es statt des alten auf.

## Schritt 6: Den alten Server löschen

Lass dir eine Woche Zeit und sieh vorher nach: Du und eine zweite Person könnt euch anmelden, jede App zeigt, woran ihr zuletzt gearbeitet habt, eine Mail kommt an und eine geht raus, und auf der Seite Backups ist alles gesichert. Der alte Server steht solange still und behält alles.

1. Melde dich auf dem alten Server an und gib `hostname -I` ein. Steht dort die Adresse des neuen, hör auf: Du bist auf dem falschen.
2. Führe `sudo cell-remove --purge` aus. Am Ende steht der Nachweis, dass dort nichts von der Plattform übrig ist. Lief die alte Plattform auf mehreren Rechnern? Führe ihn auf jedem aus, die Seite nennt sie.
3. Kündige den alten Server beim Anbieter. Bis dahin zahlst du ihn weiter.

Achtung: Lösche nie die Backups mit. Der neue Server arbeitet mit ihnen weiter.

## Doch bleiben

Bis du den alten Server löschst, kannst du zurück.

1. Halte den neuen Server bei seinem Anbieter an.
2. Trag in deinen DNS-Einträgen wieder die alte Adresse ein.
3. Führe auf dem alten Server den Installationsbefehl von der Seite aus. Er kommt mit allem zurück, wie es beim Anhalten war.

Was auf dem neuen Server gemacht wurde, und Mails, die dort ankamen, bleiben dort.

## Mit einem Export umziehen

Nimm diesen Weg, wenn die Plattform eine neue Adresse bekommt oder ein Hoster die neue installiert und den Speicher für Backups mitbringt. Klicke im Plan auf **Mit einem Export umziehen**. Alle legen dann neue Passwörter fest, auf der Plattform gebaute Apps bleiben zurück, und persönliche Assistenten kommen nur mit dem Backup-Schlüssel der alten Plattform mit, der auf ihrem Notfallblatt steht.

### Den letzten Export machen

1. Sag dem Team, dass es aufhören soll zu arbeiten. Was ab jetzt geändert wird, bleibt zurück.
2. Klicke im ersten Schritt des Plans auf **Jetzt exportieren**. Mails von außen warten solange.
3. Folge dem Plan: Richte die Adresse auf den neuen Server und installiere dort.
4. Öffne den Link am Ende der Installation und leg ein Konto für den Umzug an. Nimm dafür eine andere Mailadresse als bisher, auch mit einem anderen Teil vor dem @. Mit derselben gilt dein altes Konto als schon vorhanden und bleibt zurück.

### Den Backup-Speicher verbinden

1. Öffne auf der neuen Plattform Backups und klicke auf **Speicherort wählen**, dann auf **Ziel wählen**.
2. Klicke auf **Ich habe schon woanders Platz** und trag denselben Speicher und denselben Zugang ein wie auf der alten Plattform. Ein neuer Sub-Account, der nur seinen eigenen Ordner sieht, findet den Export nicht.
3. Nur bei Cloud-Speicher: Klicke auf **Ändern** und trag auch den Bucket der alten Plattform ein.
4. Klicke auf **Prüfen und verwenden**.

### Alles hereinholen

1. Klicke unter Backups auf **Etwas wiederherstellen**, dann auf **Alles**, dann auf **Umziehen oder hierher holen**, und geh zu **Plattform hierher holen**.
2. Klicke bei deinem Export auf **Hineinsehen**. Du siehst, was mitkommt. Für die Assistenten gibst du den **Backup-Schlüssel** der alten Plattform ein und klickst auf **Entsperren**.
3. Klicke auf **Alles hierher holen** und warte, bis jede App da ist. Die Seite kannst du schließen.
4. Klicke auf **Einladungen senden**. Alle wählen ein neues Passwort und verbinden ihr Handy neu. Für alle, die nur ein Postfach auf dieser Plattform haben, zeigt die Liste ein Einmalpasswort: Gib es selbst weiter.
5. Melde dich mit deinem alten Konto an und entferne das für den Umzug.
6. Rolle die Apps, die auf der alten Plattform gebaut wurden, neu aus ([Eine eigene App installieren](https://get.eigen-platform.com/docs/de/guide/own-apps.md)). Behalte die alte Plattform, bis ihre Daten dort sind, wo du sie brauchst.
7. Mit eigenem Mailserver: Öffne Mail und ändere beim DNS-Anbieter jeden Eintrag, der nicht **Eingetragen** ist. Verschickt der alte Server noch Mail, etwa für deine Website, nenne in SPF beide Adressen. Erstelle neue Mail-Passwörter für die Mailprogramme im Team ([Postfächer einrichten](https://get.eigen-platform.com/docs/de/guide/mailboxes.md)).
8. Beende die alte Plattform mit `sudo cell-remove --purge` und lösche den Export aus dem Speicher. Bis auf die Assistenten ist er nicht verschlüsselt.

Du willst auf der alten Plattform bleiben? Richte die Adresse zurück und klicke auf der Seite Mail oder im ersten Schritt des Plans auf **Mails wieder annehmen**.

## Wenn jemand die Plattform für dich hostet

Du ziehst mit einem Export um, mit diesen Unterschieden:

- Liegen deine Backups im Speicher des Hosters, beginnt der Plan mit einem eigenen Backup-Ziel: Jener Speicher endet mit deinem Vertrag, und der letzte Export darin auch. Klicke auf **Eigenen Speicherort wählen**. Der Schritt verschwindet, sobald die Backups dorthin gehen.
- Zugriff auf den Server brauchst du nicht. Den Namen der Plattform, falls er vom Namensdienst stammt, lädst du im Plan mit **names.env herunterladen** herunter. Leg die Datei auf dem neuen Server als `/etc/cell/names.env` ab, bevor du dort installierst. Wer sie hat, bestimmt, wohin deine Adresse führt.
- Der Hoster kann die neue Plattform schon bei der Installation alles hereinholen lassen (`CELL_MOVE_IN`, mit dem alten Backup-Schlüssel in `CELL_MOVE_IN_KEY`). Dann bekommen alle ihre Einladung per Mail, und die Admins eine Mail, was kam und was fehlt.
- Statt die Plattform selbst zu entfernen, kündigst du im letzten Schritt beim Hoster. Er löscht sie dann mitsamt den Servern. Hast du einen eigenen Server hinzugefügt, führe dort vorher `sudo cell-remove` aus.

Übernimmst du den Server mitsamt der Plattform, und nur der Hoster geht, führt er die Installation noch einmal mit `CELL_HOSTING=none` aus. Sein Vertrag und sein Support-Konto sind dann von der Plattform verschwunden, und am Ende steht, was vielleicht noch ihm gehört: SSH-Schlüssel auf dem Server, das Backup-Ziel und der Zugang zum Mailserver. Ersetze, was nicht dir gehört.

## Endgültig gehen

1. Klicke im ersten Schritt des Plans auf **Jetzt exportieren** und warte, bis er fertig ist.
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

- Der Umzug hat von selbst aufgehört: Der Plan sagt, warum. Die Plattform läuft weiter wie bisher. Behebe das und starte noch einmal.
- Die Installation sagt, dass der alte Server noch antwortet: Er hat noch nicht angehalten, oder jemand hat ihn wieder gestartet. Warte ein paar Minuten und führe den Befehl noch einmal aus.
- Eine App ist nicht zurückgekommen: Backups nennt sie und sagt, was zu tun ist. Ihr Backup ist noch da.
- Der letzte Export ist gescheitert oder enthält eine App nicht vollständig: Der Plan nennt sie unter **Details**. Repariere die App und exportiere noch einmal.
- Die neue Plattform sagt „Aktualisiere zuerst diese Plattform und hol den Export dann hierher“: Die alte läuft mit einer neueren Version. Aktualisiere die neue und sieh dann noch einmal hinein. Umgekehrt ist nichts zu tun: Ein Export aus einer älteren Version kommt herein, wie er ist. Zu alt sind nur Exporte aus den ersten Wochen der Plattform, weil ihnen die Schlüssel der Apps fehlen: Mach auf der alten einen neuen.
- Die neue Plattform bekommt ihre Zertifikate nicht: Der Eintrag deiner Domain zeigt noch nicht auf den neuen Server. Prüfe ihn und starte die Installation noch einmal.
- Der Mailserver lässt neue Mails nicht warten, deshalb begann der Export nicht: Mails kommen an wie bisher. Sieh auf der Seite Mail nach, `https://console.cloud.example.com/mail`, und klicke dann noch einmal auf **Jetzt exportieren**.
- Der neue Server startete neu, während alles hereinkam: Es geht innerhalb von zwei Minuten von selbst weiter, und nichts kommt doppelt. Nach drei Neustarts hört es auf und sagt es: Klicke auf **Neu starten**, dann holt es nur, was noch fehlt.
- Die Admins bekommen eine Mail „Ein anderer Server belegt den Namen der Plattform“: Der neue Server hat den Namen wie geplant übernommen. Beende die alte Plattform mit `sudo cell-remove`, oder siehe „Doch bleiben“.
- cell-remove sagt, dass noch etwas da ist: Es nennt jedes davon. Führe noch einmal `sudo cell-remove --purge --yes` aus. Bleibt es, starte den Server neu und führe `sudo cell-remove --check` aus.

## Details

- Mit einem Export verlassen Passwörter und zweite Faktoren die Plattform nie: Auf der neuen legen alle über eine Einladung neue fest, und die Apps kennen sie wie bisher.
- Mails von außen warten ab dem letzten Schritt des Umzugs oder ab dem letzten Export beim Mailserver des Absenders. Er versucht es ein paar Tage lang, mancher nur einen, und sie kommen an, sobald die Adresse zur neuen Plattform führt. Mit einem Export senden und lesen die Mailprogramme im Team weiter auf der alten. Was sie dann senden, geht hinaus, aber die Kopie davon bleibt dort. Nach einem Tag Warten erinnert eine Mail die Admins, damit es niemand vergisst.
- Für einen Assistenten: Die Schritte 5 und 6 laufen über SSH, die anderen in der Console oder über die MCP-Werkzeuge der Plattform (`moveOutPlan`, `announceMove`, `startMoveOut`), für die er sich auf dem neuen Server neu anmelden muss. Nur der Mensch lädt die Seite herunter und gibt ihren Code ein. Der Auftrag, umzuziehen und den alten Server abzuschalten, ist noch nicht das Ja zum Löschen: Sag, was endgültig weg ist, warte die Woche ab und frag noch einmal.
- Let's Encrypt gibt für dieselben Namen höchstens 5 Zertifikate in einer Woche aus. Ein Umzug braucht eines davon, probier ihn also unter einer anderen Adresse aus.
- In der ersten Woche antwortet auch eine neue Plattform bei unbekannten Adressen „später noch einmal versuchen“, statt die Mail zurückzuschicken: Vielleicht sind die Personen noch unterwegs. Danach geht Mail an eine unbekannte Adresse wie üblich an den Absender zurück.
- Das Support-Konto des Hosters zieht nie mit um.
- Die Grenzen des Kernels, die die Plattform erhöht hat (Netzwerkpuffer, überwachte Dateien), sind nach dem nächsten Neustart des Servers wieder die des Systems.
