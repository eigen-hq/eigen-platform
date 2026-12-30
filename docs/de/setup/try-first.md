> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Erst ausprobieren

Unter einer Testadresse installieren, dich umsehen oder einen Umzug proben, dann richtig starten. An dem, was heute läuft, ändert sich nichts.

## Eigen ausprobieren

1. [Bereite einen Server vor](https://get.eigen-platform.com/docs/de/setup/server.md). Mail kannst du überspringen.
2. Leg beim Domain-Anbieter einen Eintrag an: `*.test.example.com` auf die Adresse deines Servers. Alle anderen Einträge bleiben.
3. [Installiere](https://get.eigen-platform.com/docs/de/setup/install.md) und gib als Domain `test.example.com` ein.

> [!TIP]
> Die Domain lässt sich später nicht ändern. Nimm einen Namen, den du auch behalten würdest, etwa `cloud.example.com`, dann musst du nie neu anfangen.

## Einen Umzug proben

Eigen läuft bei dir auf einem anderen Server, und du willst vor dem Umzug sehen, ob alles ankommt? Die alte Installation läuft dabei weiter.

1. Öffne auf der alten Backups und klicke auf **Alles exportieren**, dann auf **Jetzt exportieren**. Klicke nicht auf **Umzug starten**: Das hält die alte an.
2. Installiere auf dem neuen Server unter einer Testadresse, wie oben. Klicke auf **Erst mal umsehen** und richte weder Mail noch ein KI-Modell ein.
3. Verbinde den Speicher und hol alles herein, wie unter [Mit einem Export umziehen](https://get.eigen-platform.com/docs/de/guide/move-or-leave.md#mit-einem-export-umziehen). Klicke **nicht** auf **Einladungen senden**.
4. Öffne deine Apps mit dem Konto, das du bei der Installation angelegt hast.

> [!WARNING]
> Holt eine App Bestellungen ab oder schickt etwas woandershin, passiert das jetzt doppelt. Pausiere sie auf ihrer Seite.

**Wo sind Postfächer und Passwörter?**

Sie bleiben bei einer Probe zurück, wie in Eigen gebaute Apps. Beim richtigen Umzug kommen sie mit.

Sieht alles gut aus? Leere den neuen Server wie unten, dann [zieh richtig um](https://get.eigen-platform.com/docs/de/guide/move-or-leave.md).

## Richtig starten

1. Du willst etwas aus dem Test behalten? Exportiere es: Backups, **Alles exportieren**. Dafür brauchst du einen [Speicherort für Backups](https://get.eigen-platform.com/docs/de/guide/backups.md).
2. Leere den Server. Das löscht alles darauf, sieh dir also vorher die Adresse an:

   ```bash
   hostname -I
   sudo cell-remove --purge
   ```

3. [Richte deine richtige Domain darauf](https://get.eigen-platform.com/docs/de/setup/domain.md) und [installiere](https://get.eigen-platform.com/docs/de/setup/install.md) noch einmal.
4. Verbinde denselben Speicher und [hol den Export herein](https://get.eigen-platform.com/docs/de/guide/move-out.md). Leg das erste Konto mit einer anderen Mailadresse an als im Test, sonst bleibt dein altes zurück.
5. Lösche den Export aus dem Speicher. Er ist nicht verschlüsselt.

**Wie oft du neu anfangen kannst**

Let's Encrypt gibt einer Domain in 7 Tagen 50 neue Zertifikate, alle Unterdomains zusammen, und demselben Namen höchstens 5. Eigen braucht etwa zehn, dazu eines je App. Lass bei vielen Apps also eine Woche zwischen Probe und Umzug. Ist die Grenze erreicht, sagt die Installation, ab wann es wieder geht.

