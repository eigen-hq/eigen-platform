> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Die Plattform anhalten oder löschen

Halte die ganze Plattform an und behalte ihre Daten für später, leere den Server und behalte die Backups, oder lösche alles endgültig. Und wie sie zurückkommt.

Nutze das, wenn die Firma die Plattform eine Weile nicht braucht, den Server neu aufsetzt oder alles weg haben will. Eine Frage entscheidet: Was soll bleiben? Um auf einen anderen Server zu gehen, zieh stattdessen um ([Den Server wechseln oder ganz aufhören](https://get.eigen-platform.com/docs/de/guide/move-or-leave.md)).

| Was bleibt | Was geht | Wie sie zurückkommt |
|---|---|---|
| **Alle Daten** (empfohlen) | Nur die laufende Plattform: Apps, Anmeldung, Mail und Console halten an | Ein Befehl auf demselben Server, auch nach Monaten |
| **Nur die Backups** | Die Plattform und alle Daten auf ihren Servern | Auf jedem Server, mit dem Notfallblatt ([Eine verlorene Plattform wiederherstellen](https://get.eigen-platform.com/docs/de/guide/lost-cell.md)) |
| **Nichts** | Auch die Backups, die Exporte und die Kopien an anderen Orten | Gar nicht |

Bevor du anfängst: Du brauchst die Rolle Admin. Sag zuerst dem Team Bescheid, es endet für alle.

## Anhalten oder löschen

1. Öffne Backups, `https://console.cloud.example.com/backups`, klicke auf **Gehen, anhalten oder löschen** und dort auf **Anhalten oder löschen**.
2. Wähle unter **Was soll bleiben?** und klicke auf **Weiter**. Noch ist nichts passiert.
3. Lies, was du gleich tust: was **Unwiederbringlich weg** ist oder nur anhält, was **Bleibt**, und wie die Plattform zurückkommt. Bei **Alle Daten** kopiere den Befehl dafür und bewahre ihn auf: Diese Seite verschwindet mit der Plattform. **Zurück** ändert deine Wahl.
4. Nimm mit, was unter **Vorher speichern** steht. Bei **Nur die Backups** ist das das Notfallblatt, nur darauf steht ihr Schlüssel: Ohne ein aktuelles endet die Plattform nicht, außer du hakst an, dass niemand die Backups mehr öffnen muss. Bei **Nichts** ist es eine Kopie von allem als ein Download. Ist die letzte alt, klicke auf **Neu erstellen**.
5. Tippe die Adresse der Plattform ein und klicke auf **Plattform anhalten**, **Löschen, Backups behalten** oder **Alles endgültig löschen**.

Ergebnis: Innerhalb weniger Minuten sind Anmeldung, alle Apps und die Console weg. Steht dem etwas im Weg, läuft die Plattform weiter, und die Seite sagt, warum.

Du kannst auch im Fragefeld oder deinen eigenen Assistenten bitten, etwa „Fahr die Plattform herunter, aber behalte die Daten“. Er sagt, was endgültig verloren ist, was bleibt und wie sie zurückkommt, und wartet auf deine Genehmigung (`endPlan`, `endCell`).

## Eine angehaltene Plattform wieder starten

1. Melde dich als root auf dem Server der Plattform an.
2. Führe den Befehl von der Seite aus, denselben, mit dem die Plattform installiert wurde:

   ```bash
   curl -fsSL https://get.eigen-platform.com | bash
   ```

Ergebnis: Die Plattform startet mit allen Konten und Passwörtern, jeder App, allen Daten und deinen Einstellungen. Sie nimmt das neueste Release. Kamen inzwischen neuere heraus, zieht sie die Daten Schritt für Schritt nach, wie bei jedem Update. Hat die Datenbank dann eine neue Hauptversion, ziehen die Daten Minuten nach dem Start von selbst dorthin um. Hinzugefügte Server kommen von selbst dazu, sobald sie laufen. Führt die Adresse inzwischen woandershin, richte sie zuerst wieder auf den Server.

## Was es kostet, solange sie angehalten ist

Die Daten liegen auf deinem Server, du bezahlst also ihn und den Speicher der Backups. Neue Backups entstehen inzwischen nicht. Endet der Server, enden auch seine Daten: Dann kommt die Plattform aus den Backups zurück, mit dem Stand vom Tag, an dem du sie angehalten hast.

## Auf dem Server selbst

Öffnet sich die Console nicht mehr, tu dasselbe auf dem Server:

```bash
sudo cell-remove
```

Es fragt, was weg soll. Ohne Fragen: `sudo cell-remove --keep-data --yes`, `--purge --yes` oder `--purge-backups --yes`. `sudo cell-remove --check` sieht nur nach und ändert nichts. Nach dem Anhalten löscht `sudo cell-remove --purge` die behaltenen Daten. Bevor es eine laufende Plattform löscht, sagt es, ob jemand das Notfallblatt erstellt hat. Tippe dort `key`, dann siehst du Ort und Schlüssel der Backups auf deinem Bildschirm.

## Wenn es nicht klappt

- Die Seite sagt, der Speicher habe nicht alle Backups gelöscht: Die Plattform ist noch da. Oft schützt der Speicher sie eine Zeit lang (Object Lock), oder der Zugang darf nicht löschen. Ändere das dort, oder wähle **Nur die Backups**.
- Die Seite sagt, die Adresse führe zu einem anderen Server: Du bist umgezogen, und die neue Plattform nutzt diese Backups. Wähle **Nur die Backups**.
- Die Seite sagt, die Plattform aktualisiere sich gerade: Warte, bis das Update durch ist, und versuche es noch einmal.
- Die Installation sagt, die Daten hätten das Format einer neueren Version: Du hast ein älteres Release genannt. Lass die Version weg, dann nimmt sie das neueste. Geändert hat sich nichts.
- Du willst eine neue, leere Plattform auf diesem Server: Lösche zuerst die behaltenen Daten mit `sudo cell-remove --purge` und installiere dann.

## Details

- Die Plattform bei einem Hoster endet mit deinem Vertrag dort. Die Seite führt dorthin.
- Nicht gelöscht wird, was nicht der Plattform gehört: die gemieteten Server, der Bucket des Speichers selbst, deine Domain und ihre DNS-Einträge. Kündige sie dort, wo du sie hast.
- Deine Adresse von einem Namensdienst bleibt der Plattform. Ihre Einträge verschwinden nach 30 Tagen ohne sie und kommen mit ihr zurück.
- **Nichts** löscht die Backups zuerst und den Server zuletzt. Lehnt der Speicher ab, stehst du also nie mit gelöschtem Server und vergessenen Backups da.
- Um stattdessen eine App zu entfernen, mit oder ohne ihre Daten, siehe [Eine App entfernen](https://get.eigen-platform.com/docs/de/guide/remove-app.md).
