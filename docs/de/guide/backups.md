> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Den Speicherort für Backups festlegen

Wähle einen Ort außerhalb der Plattform für die Kopien deiner Apps, damit du ihre Daten wiederherstellen kannst.

Die Plattform sichert die Daten jeder App der Firma nach einem Zeitplan, aber erst, wenn du sagst, wohin: in ein Backup-Ziel, einen Ort außerhalb der Plattform. Bis dahin wird keine App gesichert, und Apps mit Daten bekommen keine neuen Versionen, weil die Plattform eine App vor jedem Update sichert. Wer eine App öffnen darf und ihre Einstellungen kannst du trotzdem ändern. Leg das Ziel also fest, bevor das Team Daten in die Apps bringt. Wie die Backups funktionieren, steht in [Wie Backups deine Daten schützen](https://get.eigen-platform.com/docs/de/guide/how-backups.md).

Bevor du anfängst: Du brauchst die Rolle Admin und einen Ort für die Kopien mit eigenem Zugang. Jeder davon geht:

- Cloud-Speicher (S3): ein Ordner bei einem Speicheranbieter oder auf einem eigenen Server, der S3 spricht. Du brauchst seine Adresse und zwei Schlüssel, die wie Benutzername und Passwort funktionieren: den Access Key und den Secret Key. Ihren eigenen Ordner, dort Bucket genannt, erstellt die Plattform selbst.
- SFTP, etwa eine Storage Box: ein Server, den du über SSH erreichst, mit Passwort oder SSH-Schlüssel.
- WebDAV: ein Ordner bei Nextcloud, ownCloud oder einem anderen WebDAV-Server, mit Benutzername und Passwort.
- SMB: eine Freigabe auf einem NAS oder Dateiserver in deinem eigenen Netz.

## Noch kein Ort

Nimm Cloud-Speicher bei einem Anbieter: Er steht nicht neben deinem Server, und niemand muss sich darum kümmern. Er heißt dort Object Storage oder S3-Speicher und kostet monatlich, je nachdem, wie viel darin liegt. Am besten nimmst du einen anderen Anbieter als für den Server, oder einen anderen Standort.

1. Erstelle dort ein Konto und schalte den Object Storage ein.
2. Erstelle einen Zugriffsschlüssel. Such nach Access Keys, S3 Credentials oder API-Schlüssel. Er muss lesen, schreiben und löschen und einen Bucket erstellen dürfen. Du bekommst zwei: den Access Key und den Secret Key, den die Seite nur einmal zeigt. Lass sie offen, bis beide auf der Plattform sind.
3. Notiere den Endpoint, die Adresse des Speichers. Sie beginnt mit `https://` und steht meist neben den Schlüsseln oder in der Übersicht des Speichers.
4. Öffne Backups, `https://console.cloud.example.com/backups`, klicke auf **Speicherort wählen**, dann auf **Ziel wählen**. Trag die drei ein. **Zeig mir, wie ich das bekomme** nennt dieselben Schritte neben dem Formular. Die Plattform erstellt dort ihren Ordner und legt die Kopien hinein.

Hebe Adresse und Schlüssel auf, etwa beim Notfallblatt. Du brauchst sie wieder, wenn du den Server wechselst.

## Mit einer Storage Box

Eine Storage Box ist gemieteter Speicherplatz, den du über SFTP erreichst.

1. Schalte in ihren Einstellungen SSH oder SFTP ein, und den Zugriff von außen, wenn dein Server woanders steht.
2. Lege für die Plattform einen eigenen Zugang an, der nur seinen eigenen Ordner sieht. Meist heißt er Sub-Account oder Unterkonto. Notiere Server, Port, Benutzer und Passwort. Hebe sie auf: Ein neuer Server braucht genau diesen Zugang, um alles hereinzuholen.
3. Klicke im Formular auf **Ich habe schon woanders Platz**, wähle **Storage Box oder Server** und trag sie ein.

Liegt dort schon etwas anderes, etwa die Sicherung eines NAS? Dann mach zuerst einen Snapshot der Box. Mit eigenem Zugang kommt die Plattform an den Rest nicht heran. Eine Ausnahme: Beim Umzug auf einen neuen Server nimmt der neue den Zugang des alten. Ändere das Hauptpasswort nur, wenn du es überall, wo es genutzt wird, gleich neu eintragen kannst.

## Das Ziel festlegen

1. Öffne Backups, `https://console.cloud.example.com/backups`, und klicke im Bild auf **Speicherort wählen**. Damit öffnet sich **Wohin die Backups gehen**. Klicke dort auf **Ziel wählen**.
2. Hast du noch keinen Ort, besorge dir zuerst einen, wie oben. Für Cloud-Speicher trag die Adresse und die zwei Schlüssel ein. Für alles andere klicke auf **Ich habe schon woanders Platz**, beantworte **Wo hast du Platz?** und fülle aus, was das Formular verlangt: bei SFTP den Server und ein **Passwort** oder einen **SSH-Schlüssel**, bei WebDAV die **URL** des Ordners, bei SMB die **Adresse** und die **Freigabe**.
3. Klicke auf **Prüfen und verwenden**. Die Plattform schreibt eine kleine Testdatei in das Ziel, liest sie zurück und löscht sie. Das dauert ein paar Sekunden, höchstens zwei Minuten.

Ergebnis: Beim Ziel steht **wird genutzt**, und das Bild unter **Kopien** zeigt es als erste Kopie. Ab jetzt wird jede App mit Daten nach ihrem Zeitplan gesichert, täglich, wenn ihr Hersteller nichts anderes vorgesehen hat. Willst du sofort Kopien, siehe [Jetzt sichern oder ein Backup behalten](https://get.eigen-platform.com/docs/de/guide/backup-now.md).

Tipp: Du kannst auch die Agenten im Fragefeld bitten, etwa „Sichere in meinen Bucket“. Der Agent schlägt das Ziel vor, du genehmigst es und gibst die Schlüssel selbst ein: Agenten sehen nie einen Schlüssel.

Danach: Lade dein Notfallblatt herunter, die eine Seite, mit der sich alles wiederherstellen lässt, falls die Plattform einmal weg ist ([Wie Backups deine Daten schützen](https://get.eigen-platform.com/docs/de/guide/how-backups.md)).

## Mit den Backups umziehen

Klicke unter **Kopien** im Bild auf das Ziel, dann auf **Backups umziehen**, und trag das neue Ziel genauso ein. Die Plattform wartet, bis laufende Backups und Wiederherstellungen fertig sind, wechselt dann und sichert sofort jede App dorthin. Die Konten, ihre eigenen Aufzeichnungen und deine Einstellungen folgen innerhalb einer Stunde. Frühere Kopien bleiben, wo sie waren, und wiederherstellen kann die Plattform nur aus dem neuen Ziel. Brauchst du eine alte Kopie, zieh mit dem Ziel zurück.

## An mehreren Orten eine Kopie behalten

Ein Ort außerhalb der Plattform reicht, um einen verlorenen Server zu überstehen. Ein zweiter hilft auch, wenn der Anbieter ausfällt, ein Konto gesperrt wird oder jemand das Ziel leert. Jeder Ort enthält eine Kopie derselben Backups, weiterhin mit deinem Backup-Schlüssel verschlüsselt.

Bevor du anfängst: Du brauchst Cloud-Speicher (S3) an einem anderen Ort als das Ziel, mit Schlüsseln, die dort lesen, schreiben und löschen dürfen. Ein anderer Anbieter oder Standort geht, auch ein Computer im Büro mit einem S3-Server.

1. Klicke auf der Seite Backups unter **Kopien** auf **Speicherort hinzufügen**.
2. Trag die Adresse und die zwei Schlüssel ein. **Zeig mir, wie ich das bekomme** sagt dir, wo sie stehen. Den Ordner dort erstellt die Plattform selbst, mit **Ändern** nennst du einen, den es schon gibt. Bei einem Computer im Büro, der nur über `http` erreichbar ist, kreuze an, dass er in deinem eigenen Netz steht.
3. Klicke auf **Prüfen und hinzufügen**. Die Plattform prüft den Ort wie ein Ziel und behält ihn dann. Das Backup-Ziel bleibt, wie es ist.

Ergebnis: Das Bild unter **Kopien** zeigt den Ort neben dem Ziel. Sind die Backups einer Nacht fertig, kopiert die Plattform sie an jeden Ort, und an jedem steht ein Haken mit der Zeit der letzten vollständigen Kopie. Klicke auf einen Ort, um zu sehen, was er enthält, oder auf **Diesen Speicherort entfernen**, um die Kopien zu beenden. Was er enthält, bleibt dort.

Ist die Plattform verloren, stellt dein Notfallblatt sie aus dem Ziel wieder her. Ist auch das Ziel weg, installiere die neue Plattform mit deinem Backup-Schlüssel und einem der Orte als Backup-Ziel: Er enthält dieselben Backups, die neue stellt die Apps also daraus wieder her ([Eine verlorene Plattform wiederherstellen](https://get.eigen-platform.com/docs/de/guide/lost-cell.md)). Ist nur das Ziel verloren, laufen die Apps weiter: Leg ein neues fest, die Orte behalten die bisherigen Kopien.

## Wenn es nicht klappt

- **Das neue Ziel hat die Prüfung nicht bestanden**: Die Plattform konnte es nicht nutzen, deshalb hat sich nichts geändert, und die Zeile darunter sagt, warum. Meist ist es ein falscher Schlüssel, ein Ordner, den es nicht gibt, ein Schlüssel, der keinen Ordner erstellen oder nur lesen darf, ein falscher Port (SFTP antwortet meist auf 22, manche Storage Box auf 23) oder eine Firewall. Behebe es und klicke noch einmal auf **Prüfen und verwenden**.
- **Die letzte Prüfung hat nicht geklappt** beim genutzten Ziel, und oben auf der Seite Backups steht es auch, mit **Ziel öffnen**: Die Plattform erreicht es nicht mehr, etwa weil ein Schlüssel abgelaufen, der Bucket gelöscht oder das Ziel voll ist. Die Zeile darunter sagt, was davon es ist und was zu tun ist. Behebe es beim Ziel, die Plattform prüft innerhalb von 10 Minuten erneut.
- Die Seite sagt, dass eine andere Plattform diese Backups weiterführt: Die Plattform läuft mit dem Notfallblatt schon auf einem anderen Server, und dieser wurde wieder eingeschaltet. Er liest die Backups nur noch, damit sich beide nicht mischen. Wird die Plattform hier nicht mehr gebraucht, beende sie ([Die Plattform anhalten oder löschen](https://get.eigen-platform.com/docs/de/guide/end-the-cell.md)). Soll es hier weitergehen, schalte den anderen Server aus, wähle hier **Ich habe schon woanders Platz** und gib denselben Speicher noch einmal ein.
- Eine SMB-Adresse wird abgelehnt: SMB ist über das Internet nicht sicher, deshalb nimmt die Plattform nur eine Adresse in deinem privaten Netz an.

## Details

- Was jede Art verlangt: S3 die **Adresse (Endpoint)** und zwei Schlüssel. **Ändern** öffnet, was für dich entschieden ist: die Region, die die Plattform aus der Adresse liest, wenn sie darin steht, und einen Bucket, den du dort schon hast. Ohne ihn erstellt die Plattform einen mit dem Namen ihrer Domain, etwa `mueller-bau-de-backups-x7k2qa`, und das müssen die Schlüssel dürfen. SFTP Host, Port und Benutzername, mit einem Passwort oder einem privaten Schlüssel ohne Passphrase, dessen öffentlicher Teil schon auf dem Server liegt. WebDAV mit der Art des Servers (**Nextcloud**, **ownCloud** oder **Anderer**). SMB mit **Port** (445) und bei Bedarf einer **Domain** wie `WORKGROUP`.
- Jede Art nimmt auch einen Ordner. Lässt du ihn leer, heißt er wie die Domain der Plattform mit einem Kennzeichen ihres Backup-Schlüssels, etwa `mueller-bau.de-4f2a9c`. So können sich mehrere Plattformen einen Bucket oder eine Storage Box teilen, und nach einem Umzug schreibt die neue nie zwischen die Backups der alten. Nennst du einen Ordner, der schon benutzt wird, bleibt darin alles, wie es ist: Die Plattform nimmt einen Ordner daneben, mit ihrem Kennzeichen am Ende, und die Seite sagt es. Mit demselben Zugang könnte jede aber den Ordner der anderen öffnen: Gib jeder einen eigenen, der nur ihren Ordner sieht, bei einer Storage Box einen Sub-Account.
- Einfaches `http` ohne TLS wird abgelehnt, außer du kreuzt an, dass es absichtlich in einem privaten Netz liegt, und auch dann nur zu einer privaten Adresse.
- Bei SFTP vertraut die Plattform dem Host-Schlüssel, den sie bei der Prüfung liest, und nur diesem (`Trusts host key` auf der Seite). Vergleiche den Fingerabdruck mit dem, den dein Anbieter zeigt.
- Das genutzte Ziel prüft die Plattform jede Stunde (schreiben, lesen, löschen), nach einem Fehler innerhalb von 10 Minuten erneut. Einen Fehler, der 15 Minuten anhält, meldet sie den Admins per Mail und in den Kanälen für Warnungen ([Warnungen per Mail oder Chat bekommen](https://get.eigen-platform.com/docs/de/guide/warnings.md)).
- Während des Umzugs warten neue Backups, Wiederherstellungen und Änderungen. Kopien im früheren Ziel sind als solche gekennzeichnet. Die Plattform löscht dort nichts mehr, und länger als die Aufbewahrung lassen sie sich nicht mehr behalten.
- Kopiert wird nach den Backups, wenn keines läuft und das Ziel seine Prüfung besteht. Klappt eine Kopie nicht, folgt der nächste Versuch eine Stunde später. Die erste Kopie großer Backups dauert Stunden. Ein Haken heißt, dass der Ort jedes Backup einer App enthält, das beim Start der letzten Kopie fertig war. Die Postfächer und die eigenen Aufzeichnungen der Plattform folgen mit der nächsten.
- Fehlen einem Ort die Backups länger als einen Tag (ein Schlüssel ist abgelaufen, ein Bucket voll, ein Computer aus), ist das eine Warnung: Oben auf der Seite Backups steht der Grund, mit **Mit dem Agenten beheben**, die Linie zu dem Ort bricht im Bild ab, und die Admins bekommen eine Mail, auch in ihrer Ruhezeit, weil eine Kopie weniger als gewollt Daten gefährdet. Sie endet, sobald der Ort wieder jedes Backup enthält.
- Der Name eines Ortes bleibt: Um einen anderen Bucket zu nehmen, entferne ihn und füge ihn neu hinzu.
- Eine Kopie spiegelt den Ordner des Ziels: Löscht die Plattform dort alte Backups, löscht die nächste Kopie sie auch am Ort. Nichts verschwindet sofort: Was eine Kopie löschen würde, wartet für die Dauer der Aufbewahrung in einem Ordner daneben (sein Name endet auf `.removed`). Ein geleertes Ziel leert also keinen Ort.
- Nach einem Umzug des Ziels enthält die nächste Kopie an jedem Ort die Backups des neuen. Die früheren warten ebenfalls in diesem Ordner.
- Skripte nutzen `setBackupTarget`, `getBackupTarget`, `setBackupPlace` und `removeBackupPlace`. Weder das Ziel noch die Orte zeigen je ein Geheimnis.
