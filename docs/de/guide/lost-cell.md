> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Eine verlorene Plattform wiederherstellen

Der Server ist kaputt oder weg: Bring alle Personen, jede App und alle Daten auf einem neuen zurück, mit oder ohne Notfallblatt.

Ist die ganze Plattform verloren, stellt dein Notfallblatt sie auf einem neuen Server wieder her ([Wie Backups deine Daten schützen](https://get.eigen-platform.com/docs/de/guide/how-backups.md)). Das dauert etwa eine Stunde und braucht kein IT-Wissen. Mit wenig Daten dauerte es in unseren Tests 9 bis 24 Minuten.

## Mit dem Notfallblatt

1. Öffne das gespeicherte Blatt und prüfe zuerst, wie es dort steht, ob die Plattform wirklich weg ist. Oft hilft schon ein Neustart beim Anbieter.
2. Besorge einen neuen, leeren Server und richte deine Adresse darauf. Das Blatt nennt die Größe und den einen Eintrag, den du änderst.
3. Führe auf dem neuen Server die eine Zeile vom Blatt aus, `curl -fsSL https://get.eigen-platform.com | bash`, und füge den Code ein, wenn er danach fragt. Die neue Plattform öffnet die Backups, startet mit allen Konten und deinen Einstellungen und holt dann jede App von selbst herein, mit Daten und Schlüsseln.
4. Melde dich an wie bisher. Die Seite Backups zeigt, wie weit die Apps sind, und die Admins bekommen eine Mail, wenn alle zurück sind oder eine einen Blick braucht.
5. Lade ein neues Notfallblatt herunter.

Ergebnis: Alle haben ihre Apps, Daten, Passwörter und zweiten Faktoren mit dem Stand vom letzten Backup.

Kein Blatt, oder dein Hoster bewahrt die Backups auf? Ein Hoster stellt sie für dich wieder her: Schreib ihm. Sonst geht es unten weiter.

## Ohne Notfallblatt

Du brauchst den Zugang zum Speicher mit den Backups und den Backup-Schlüssel ([Wie Backups deine Daten schützen](https://get.eigen-platform.com/docs/de/guide/how-backups.md)). Ohne den Schlüssel kann niemand die Backups lesen, und er lag nur im Notfallblatt, in der Plattform und dort, wo du ihn notiert hast.

Läuft die alte Plattform noch, zieh stattdessen um ([Den Server wechseln oder ganz aufhören](https://get.eigen-platform.com/docs/de/guide/move-or-leave.md)): Dann fehlt nichts aus den letzten Minuten.

1. Besorge einen neuen, leeren Server, richte deine Adresse darauf und führe dort `curl -fsSL https://get.eigen-platform.com | bash` aus.
2. Tippe bei der Frage nach der Domain `backup`. Wähle, wo die Backups liegen (Storage Box oder anderer SFTP-Server, S3, WebDAV oder Netzlaufwerk), und gib den Zugang und den Backup-Schlüssel ein.
3. Der Installer findet die Backups dort und macht weiter wie mit dem Blatt: Alle Konten, deine Einstellungen und jede App kommen von selbst zurück.
4. Melde dich an wie bisher und lade unter Backups das neue Notfallblatt herunter.

Ergebnis: Alle haben ihre Apps, Daten, Passwörter und zweiten Faktoren mit dem Stand vom letzten Backup.

## Was zurückkommt

Jede App wird so installiert, wie sie auf der verlorenen Plattform lief, dann kommen Schlüssel, Dateien und Datenbank zurück, und sie startet. Sie öffnet also auch, was sie mit einem Schlüssel der verlorenen Plattform verschlüsselt hat, und kennt alle wie bisher. Unter Backups zeigt jede App ihre Schritte in einer Zeile. Läuft sie, steht dort, wie viele Daten kamen, und **Öffnen** öffnet sie.

Die Personen kommen bei der Installation zurück, vor den Apps: Alle melden sich mit ihrem bisherigen Passwort und zweiten Faktor an, in denselben Gruppen und mit derselben Rolle, mit dem Stand von wenigen Minuten vor dem Verlust. Auch du meldest dich an wie bisher. Der Installer sagt das, statt einen Link für ein erstes Konto zu zeigen.

Mit ihnen kommen deine Einstellungen: die Modellanbieter mit ihren Schlüsseln, der Mailserver, die Kanäle für Warnungen, die Agenten mit dem, was sie dürfen und vorher fragen, verbundene Tools, Budgets, Orte und die Regeln der Plattform. Was du bei der neuen Installation nennst, etwa einen anderen Mailserver, gilt statt des alten.

Auch die eigenen Aufzeichnungen der Plattform kommen zurück: die Gespräche mit den Agenten, ihre Notizen, das Aktivitätsprotokoll, das Wissen und die Kosten der Modelle. Die alten Gespräche lassen sich lesen, aber nicht fortsetzen: Beginne dafür eine neue Aufgabe. Nichts, was die verlorene Plattform abgeschlossen hat, läuft noch einmal, und was beim Verlust noch lief, gilt als beendet.

Hatte die verlorene Plattform ihren eigenen Mailserver, kommen die Postfächer von selbst zurück, und er signiert wie bisher. Oft darf ein neuer Server noch keine Mails verschicken: Dann steht auf der Startseite, worum du seinen Anbieter bittest, und die Plattform beginnt von selbst, sobald er darf. Programme außerhalb der Plattform, die die Datenbank einer App lesen, bekommen einen neuen Zugang, weil die Adresse eine andere ist.

Hinweis: Persönliche Apps kommen nicht mit, ihre Besitzer installieren sie selbst neu. Ihr Assistent kommt mit, samt Gesprächen und Gedächtnis, und ruht, bis sie ihn wieder anmelden. Ein Backup aus der Zeit, bevor Backups Schlüssel enthielten, geht auch nicht: Nur die verlorene Plattform konnte es öffnen.

## Nur die Apps holen

Ein Ziel, das du erst später unter Backups festlegst, bringt die Apps zurück, aber nicht die Personen, Einstellungen und Aufzeichnungen. Installiere die Plattform dafür noch einmal wie oben, solange niemand auf ihr arbeitet.

1. Öffne Backups, `https://console.cloud.example.com/backups`, klicke auf **Etwas wiederherstellen**, wähle **Alles**, klicke auf **Umziehen oder hierher holen** und geh zu **Plattform hierher holen**. Innerhalb weniger Minuten stehen dort **Backups von** den Apps, **die hier nicht laufen**, mit dem neuesten Backup und der Größe. **Jedes Backup, nach App** zeigt die Backups jeder App mit Datum und Größe. **Erneut nachsehen** sieht sofort nach.
2. Klicke auf **Hineinsehen**. Du siehst, welche Apps zurückkommen, jede aus ihrem neuesten Backup mit Schlüsseln, welche nicht und warum, und was Backups nicht enthalten, jeweils mit dem, was zu tun ist. Noch ändert sich nichts.
3. Klicke auf **Alles hierher holen**.

## Wenn es nicht klappt

- Der Installer findet im Speicher keine Backups: Adresse oder Benutzer ist ein anderer, oder sie liegen tiefer als drei Ordner. Nenne den Ordner dann in der Einstellungsdatei (`CELL_BACKUP_PREFIX`).
- Der Installer sagt, der Schlüssel öffne die Backups nicht: Er gehört zu einer anderen Plattform, oder ein Zeichen fehlt. Es hat sich nichts geändert.
- Die neue Plattform zeigt keine Backups der verlorenen: Der Ordner im Ziel ist ein anderer, oder es fehlt hier keine ihrer Apps. Sind die Backups einer App mit einem anderen Backup-Schlüssel verschlüsselt, steht es unter **Jedes Backup, nach App**: Installiere die Plattform noch einmal mit dem Schlüssel der verlorenen.
- Der Installer sagt, die alte Plattform antworte noch: Sie ist nicht verloren, deshalb hat sich nichts geändert. Zwei Plattformen dürfen nie in dieselben Backups schreiben. Schalte den alten Server endgültig aus und führe die Zeile noch einmal aus.
- Der Installer wartet auf deine Adresse: Der Eintrag führt noch zum alten Server. Ändere ihn, wie das Blatt es sagt. Der Installer sieht eine Stunde lang von selbst wieder nach.
- Der Code wird abgelehnt: Kopiere ihn noch einmal vollständig vom Blatt, mit dem Knopf dort. Ein altes Blatt gilt nicht mehr, wenn sich der Ort der Backups oder ihr Schlüssel geändert hat.
- Eine App ist beim Zurückkommen gescheitert: Der Schritt, an dem sie stehen blieb, ist markiert, mit dem Grund und ihrer Änderung unter **Details**. Entferne die App auf ihrer Seite, klicke auf **Erneut nachsehen** und hol sie noch einmal herein.

## Details

- Enthält das Ziel die Konten und die Datenbank einer verlorenen Plattform, beginnt die neue mit den neuesten Kopien davon, bis zur letzten Änderung im Ziel. Das dauert ein paar Minuten der Installation. Kann sie das Ziel nicht lesen, hält die Installation dort an, weil ein leerer Start verbergen würde, was die verlorene hinterlassen hat. In denselben Minuten übernimmt sie die Einstellungen, bevor sich jemand anmeldet, jede dort, wo die Installation nichts festgelegt hat. **Hineinsehen** nennt Personen oder Einstellungen, die nicht zurückkamen. Ältere Plattformen hatten keine Kopie der Konten und Einstellungen: Dann fügst du die Personen neu hinzu und legst die Einstellungen neu fest. Zurückgekommene Aufgaben sind in `listTasks` und `getTask` als schreibgeschützt markiert, und eine Antwort darauf oder eine Übernahme wird abgelehnt.
- Eine aus Backups installierte Plattform holt ihre Apps von selbst herein und versucht einen Tag lang, alle zu finden. Beantwortet niemand den Installer, kommt der Code vom Blatt in `CELL_RECOVERY_CODE`, oder Speicher und Schlüssel kommen in die Einstellungsdatei: Zum Kopieren steht sie unter `https://get.eigen-platform.com/docs/de/setup/trouble/#der-server-ist-verloren`.
- Auf einer neuen Plattform sieht der Operator alle 6 Stunden im Backup-Ziel nach, und bei **Erneut nachsehen** sofort (`lookForBackups`), ob dort Ordner von Apps liegen, die hier nicht laufen, und liest deren Backups mit einem Schlüssel, der nur lesen kann. `listFoundBackups` gibt die Liste, `checkMoveIn` und `startMoveIn` mit `backups` holen sie herein, wie bei einem Umzug. Ein Backup enthält die App so, wie sie installiert war. Ältere nennen keine App: Installiere sie dann unter ihrem Namen neu und stell ihr Backup auf ihrer Seite wieder her.
