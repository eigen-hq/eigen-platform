> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Eine App mit Problemen reparieren

Sieh, was mit einer App nicht stimmt, starte sie neu, lass den Agenten Ops den Grund finden, oder probiere eine Lösung an einer Kopie aus.

Ist eine App langsam, antwortet sie nicht mehr oder klappt ein Update nicht, sagt ihre Seite, was los ist. Vieles repariert die Plattform selbst: Sie startet abgestürzte Container neu, rollt ein gescheitertes Update zurück und gibt dem Agenten Ops eine Aufgabe, wenn eine App Hilfe braucht.

## Sehen, was nicht stimmt

1. Öffne Apps, `https://console.cloud.example.com/apps`, und klicke auf die App.
2. Lies die Überschrift. Sie nennt die App so, wie ihr es tut, mit dem Produkt daneben, etwa „Passwörter (Vaultwarden)“, und sagt, ob sie läuft, einen Blick braucht, nicht antwortet, ausgefallen ist, noch nie gestartet ist oder gerade von einem Agenten repariert wird. Die Zeile darunter sagt in einfachen Worten, warum, und was von selbst weitergeht: Die Plattform versucht es weiter, und die App öffnet sich, sobald das Hindernis weg ist. „Läuft, aber ein Teil fehlt“ heißt: Ihr könnt damit arbeiten, aber etwas, das sie braucht, etwa ihre Mail, fehlt seit einer Viertelstunde.
3. Stimmt etwas nicht, steht der nächste Schritt oben unter **Wartet auf dich**. Was die Plattform genau gesehen hat, Wort für Wort, steht dort unter **Technische Details**.
4. Was die App selbst geschrieben hat, zeigt oben **Log**. **Auslastung im Verlauf** hat ihre Diagramme, und **Ereignisse** zeigt gescheiterte Downloads von Images, Volumes, die sich nicht einbinden ließen, und beendete Container. **Technische Details** am Ende führt jeden Container mit Arbeitsspeicher und eigenem Log auf.

## Eine App ist ausgefallen

Die Zeilen unter **Wartet auf dich** stehen in der Reihenfolge, die am häufigsten hilft. Bei den ersten zwei geht nichts verloren.

1. **Bis zur letzten Änderung lief sie**: Die App fiel nach einem Update oder einer anderen Änderung aus. Klicke auf **Rückgängig machen**, dann läuft sie wieder wie davor.
2. **Neu starten**: Klicke auf **Neu starten**. Das dauert ein, zwei Minuten.
3. **Stelle ein Backup wieder her**, auf einer Plattform ohne KI: Klicke auf **Zeitpunkt wählen** und wähle einen, an dem sie noch lief. Was danach in der App gespeichert wurde, fehlt dann in ihr. Es bleibt in einem Sicherheits-Backup, und **Rückgängig** bringt es wieder.
4. Mit KI lässt **Reparieren** den Agenten Ops den Grund finden.

Die App geht auf, zeigt aber seit dem letzten Update einen Fehler, und auf ihrer Seite steht, dass sie läuft? Klicke unter **Version** neben diesem Update auf **Rückgängig** ([Apps aktuell halten](https://get.eigen-platform.com/docs/de/guide/updates.md)). Hilft das nicht, kopiere den Fehler ins Fragefeld.

## Was das Team solange sieht

Wer die App öffnet, während nichts in ihr antwortet, bekommt eine Seite der Plattform in der eigenen Sprache: dass sie startet, aktualisiert wird, aus einem Backup zurückkommt, ausgefallen oder ausgeschaltet ist, seit wann, und wie lange es letztes Mal dauerte. Die App heißt dort wie auf ihrer Kachel, etwa „Passwörter“. Ist sie wieder da, öffnet die Seite sie von selbst. Niemand muss es also immer wieder versuchen oder herumfragen. Eine öffentliche Seite ohne Anmeldung sagt nur, dass sie gleich wieder da ist, ohne den Namen der App. Was die App selbst antwortet, etwa die Wartungsseite bei ihrem eigenen Update, bleibt, wie es ist.

## Neu starten

1. Ist die App ausgefallen, klicke unter **Wartet auf dich** auf **Neu starten**. Sonst klicke oben auf der Seite auf **Neu starten** und dann auf „Ja, neu starten“. Oder schreib „Starte sie neu“ ins Fragefeld.

Ergebnis: Neue Container starten, Einstellungen und Daten bleiben. Danach sagt die Seite, dass sie läuft.

## Den Agenten Ops den Grund finden lassen

1. Klicke unter **Wartet auf dich** auf **Reparieren**. Ohne KI-Modell steht dort stattdessen **KI verbinden** ([Die KI-Modelle auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)). Oder schreib ins Fragefeld unter **Stimmt etwas nicht mit** der App, was dir aufgefallen ist.
2. Verfolge die Aufgabe ab „Ops sieht nach.“

Ergebnis: Der Agent antwortet mit dem, was er verstanden hat, den geprüften Ursachen, seinem Plan und dem Beleg für das Ergebnis. Eine Lösung, die sich rückgängig machen lässt, etwa ein Neustart, setzt er vielleicht selbst um. Alles andere wartet auf dich.

Tipp: Frag im Fragefeld auf der Seite der App, etwa „Warum geht <app> nicht?“ oder „Ist <app> bald an ihren Grenzen?“.

## Eine Lösung an einer Kopie ausprobieren

Bist du nicht sicher, ob eine Lösung gefahrlos ist, probiere sie zuerst an einer Kopie der App.

1. Klicke unter Backups auf **Etwas wiederherstellen**, wähle den Weg für eine einzelne **Datei**, klicke in der Zeile der App auf **Kopie öffnen** und dann noch einmal auf **Kopie öffnen** (Admins).
2. Die Kopie `<name>-copy` startet sofort und läuft unter einer eigenen Adresse.
3. Lass Ops die Lösung dort ausprobieren. Bist du fertig, entferne die Kopie mit **Entfernen und löschen**.

## Wenn es nicht klappt

- Die Console öffnet sich gar nicht: Öffne eine andere Website. Geht die auch nicht, liegt es an deinem Internet. Wenn doch, ist der Server, auf dem die Plattform läuft, vielleicht aus oder hängt: Starte ihn auf der Seite des Anbieters neu. Die Console versucht es weiter und öffnet sich, sobald die Plattform antwortet. Ist sie endgültig weg, öffne dein Notfallblatt ([Eine verlorene Plattform wiederherstellen](https://get.eigen-platform.com/docs/de/guide/lost-cell.md)).
- Die App antwortet nicht, und ihre Seite zeigt keinen Fehler: Warte nach einer Installation oder einem Update eine Minute und starte sie dann neu.
- Die App ist nach einem Update nicht bereit: Das Update geht innerhalb der Prüfzeit von selbst zurück. Lies die Änderung auf ihrer Seite.
- Ein Neustart klappt nicht: Die neuen Container wurden nicht rechtzeitig gesund. Lies **Log** und **Ereignisse**, oder lass Ops nachsehen.
- „Wartet auf Zertifikat“: Die App läuft, und ihre Adresse öffnet sich, sobald das Zertifikat da ist, meist innerhalb einer Minute. Steht dort „Hier hilft nur Zeit“, liegt es weder an der App noch an der Plattform: Entweder ist das Wochenlimit von Let's Encrypt für neue Zertifikate deiner Domain aufgebraucht, oder Let's Encrypt hat gerade selbst ein Problem, das meist nach Minuten vorbei ist. Lass die App installiert: Die Plattform fragt zur genannten Zeit wieder, und die App öffnet sich dann von selbst. Steht dort „Das hält es auf“, tu, was es nennt, oft ist Port 80 zu. Warte dann, die Plattform fragt von selbst wieder.
- „No space left on device“ in einem Log: Die Plattform misst, wie voll jede App ist, und gibt einer App der Firma ab 85 Prozent von selbst mehr Platz, höchstens viermal am Tag. Läuft sie trotzdem voll, sagt es die Seite Start, und Ops sucht den Grund: Auf den Festplatten ist kein Platz mehr, oder die App schreibt ohne Ende. Um selbst mehr zu geben, klicke unter **So ist sie aufgebaut** auf **Dateien**, am Handy auf **Speicher**, und stelle unter **Mehr Platz geben** größere Werte in GB ein. Es wird nur größer: Kein Rollback macht es wieder kleiner. Einer persönlichen App gibt die Person mehr, der sie gehört.
- Container werden beendet, weil Arbeitsspeicher fehlt: Im Diagramm liegt er am Limit. Frag Ops, was die App braucht.
- Auf der Seite Start steht bei der App **wurde angehalten, weil es auf dem Server eng wurde**: Arbeitsspeicher oder Speicherplatz war knapp, und die Plattform hat die App angehalten, die am weitesten über dem lag, was sie angefordert hat. So liefen Anmeldung, Console und die anderen Apps weiter. Auf einem Server mit Platz startet sie wieder. Ops hat schon nachgesehen: Öffne die Zeile und genehmige die Empfehlung, meist fordert die App dann an, was sie wirklich braucht, oder es kommt ein Server dazu.
- Im Log steht eine Verbindung ins Internet mit Zeitüberschreitung: Die App braucht einen ausgehenden Port. Frag Ops, es schlägt den fehlenden vor.
- Sie erreicht ein Gerät im Büro nicht, oder eine Adresse wie 192.168.1.20 antwortet nicht: siehe [Einer App Zugriff auf ein Gerät im Büro geben](https://get.eigen-platform.com/docs/de/guide/office-devices.md).
- Eine Person sieht die Seite der Plattform statt der App: siehe [Festlegen, wer eine App öffnen darf](https://get.eigen-platform.com/docs/de/guide/access.md).
- Die App bleibt aus, nachdem eine Wiederherstellung mitten beim Ersetzen der Daten abbrach: Die Zeile unter der Überschrift sagt es. Lass Ops nachsehen.
- Die App ist **vom Netz getrennt**: Die Plattform hat ein schädliches Paket in ihr gefunden. Siehe [Was bei einem schädlichen Paket zu tun ist](https://get.eigen-platform.com/docs/de/guide/malware.md).
- Die App wartet auf einen Zugang zum Mailserver: Er hat ihr noch keinen gegeben. Sobald sie ihn hat, startet sie.

## Details

- **Technische Details** auf der Seite der App zeigt ihre Bereitschaftsprüfung, wie die Plattform sie zuletzt gelesen hat. Zustände unter Apps: läuft, wird installiert, wird aktualisiert, geht zurück, wird wiederhergestellt, vom Netz getrennt, Aktion erforderlich, wird entfernt, und ausgefallen oder antwortet nicht, wenn die App gestartet ist, ihre Adresse aber nicht antwortet.
- Bei mehreren Servern zeigt **So ist sie aufgebaut** den Server, auf dem die App läuft. Klicke auf seinen Namen, um sie zu verschieben. Die zweite Kopie darunter zeigt, ob die Volumes einer App der Firma auch auf einem anderen Server liegen, damit sie einen ausgefallenen ohne Datenverlust verlässt. **Zweite Kopie erstellen** legt eine an. Sie braucht noch einmal so viel Speicherplatz, und Schreiben wird etwas langsamer.
- **Auslastung im Verlauf** zeichnet Prozessor und Arbeitsspeicher, wie gut die App erreichbar war und Anfragen mit Fehlern, über 1 Stunde, 24 Stunden oder 7 Tage, mit Markierungen für Aktionen der Plattform. Jeder Container öffnet sein **Log**. Container, Logs und Ereignisse sehen nur Admins, Betrachter, Manager und Auditoren lesen Zustand, Änderungen und Backups.
- Vor einem Neustart gibt es kein Backup, und der Cache der App läuft weiter. Manager dürfen ihn für eine App genehmigen, die nur für ihre Abteilungen offen ist.
- Die Plattform sucht jede Minute nach Neustartschleifen, knappem Arbeitsspeicher, Problemen mit Zertifikaten und vollen Festplatten: Jedes ist eine Aufgabe für Ops, und die Admins bekommen nur dann eine Mail, wenn es eine Person braucht ([Warnungen per Mail oder Chat bekommen](https://get.eigen-platform.com/docs/de/guide/warnings.md)). Pro Ursache gibt es eine Aufgabe (eine gescheiterte Wiederherstellung oder Änderung, Prüfungen, die länger scheitern, als die App erlaubt), nie für eine Kopie. Eine gescheiterte Installation bleibt, damit ein Agent den Grund findet. Eine beeinträchtigte Plattform bekommt eine eigene Aufgabe, und einen Server, der hängt, startet sein Watchdog neu ([Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md)).
- Mehr Platz geht, wenn der Speicher der Plattform wachsen kann. Bei einer persönlichen App gilt es sofort.
- Eine Kopie hat Daten und Anmeldung des Originals, schreibt keine Backups, erreicht nichts außerhalb ihres eigenen Bereichs und hat keine weiteren Adressen, Ports oder Tools des Originals. Pro App gibt es eine. Änderungen eines Agenten an einer Kopie gelten von selbst. **Wiederherstellen** stellt die App selbst wieder her ([Daten aus einem Backup wiederherstellen](https://get.eigen-platform.com/docs/de/guide/restore.md)).
- Agenten lesen dasselbe über `listPods`, `appLogs`, `appEvents` und `appUsage`. Ein Aufruf liefert höchstens 512 KiB vom Ende des Logs eines Containers. Gib ein Zeitfenster und einen Suchtext an.
