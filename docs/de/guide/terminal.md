> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Im Terminal arbeiten

Der Befehl eigen macht im Terminal, was die Console macht: Apps, Backups, Menschen, Maschinen, eigener Code. Auch Skripte und KI-Agenten nutzen ihn.

Der Befehl `eigen` läuft auf dem Mac und unter Linux. Er hat dein Konto und deine Rechte, mehr nicht.

## Einrichten

1. Installiere ihn, nur für dich:
   ```
   curl -fsSL https://api.cloud.example.com/v0/cli/install.sh | sh
   ```
2. Melde dich an. Dein Browser öffnet sich und fragt nach Passwort und zweitem Faktor:
   ```
   eigen login cloud.example.com
   ```
3. Sieh nach, ob es klappt:
   ```
   eigen status
   ```

Ergebnis: der Zustand deiner Apps und Maschinen und was auf dich wartet.

## Jeden Tag

```
eigen apps list                      deine Apps
eigen apps install                   eine aus dem Katalog wählen
eigen apps logs nextcloud -f         ein Protokoll mitlesen
eigen backups restore nextcloud      Daten zurückholen
eigen people invite anna@cloud.example.com
eigen deploy                         den aktuellen Ordner als App betreiben
eigen inbox                          beantworten, was auf dich wartet
eigen ask "Warum ist Nextcloud langsam?"   die Agenten nachsehen lassen
```

Lässt du einen Namen weg, kannst du auswählen. `--help` hinter jedem Befehl zeigt, was er annimmt.

## In Skripten und für KI-Agenten

- `--json` gibt ein JSON-Dokument aus und fragt nie. Steht `error` darin, ging etwas schief. Nur `eigen apps logs` gibt je Zeile ein Dokument aus.
- `--fields name,url` behält einzelne Felder, `--jq` filtert.
- Der Rückgabewert ist 0, wenn es erledigt ist, 1, wenn es nicht geklappt hat, 2, wenn im Aufruf etwas fehlt oder falsch ist, 3, wenn sich jemand anmelden muss, 4, wenn es auf das Ja eines Menschen wartet.
- Was sich schwer zurücknehmen lässt, braucht `--yes` und den genauen Namen: einen Kontonamen oder eine Mailadresse, nicht "Anna".
- `eigen apps remove` löscht Daten nur mit `--delete-data` endgültig. Die eigene App eines Menschen geht immer samt Daten, dort braucht ein Skript also beides.
- Eine Freigabe nennt, was angesehen wurde: Nimm `revision` aus `eigen changes view <Änderung> --json` und gib sie `eigen changes approve` als `--revision` mit. Hat sich die App inzwischen geändert, passiert nichts.
- `eigen --help --json` beschreibt alle Befehle auf einmal. `eigen api` ruft jede Operation der Plattform auf.
- Ein Skript meldet sich mit einem eigenen Konto an. Gib ihm `EIGEN_COMPANY`, `EIGEN_ACCOUNT` und `EIGEN_PASSWORD`, das App-Passwort dieses Kontos.

## Wenn es nicht klappt

- Nach dem Installieren wird er nicht gefunden: Die Installation nennt eine Zeile für die Einstellungen deiner Shell. Trage sie ein und öffne ein neues Terminal.
- Der Computer hat keinen Browser: `eigen login --no-browser` zeigt eine Adresse. Öffne sie irgendwo, melde dich an und kopiere den Code zurück. Gib diesen Code niemandem.
- Du sollst dich neu anmelden: Eine Anmeldung endet wie die im Browser. Manche Änderungen, etwa jemanden zum Admin zu machen, brauchen eine frische.

## Details

Die Anmeldung liegt im Schlüsselbund deines Computers. Gibt es keinen, wie auf vielen Servern, liegt sie in einer Datei, die nur du lesen kannst. `eigen logout` beendet sie, ebenso das Abmelden überall in der Console. `eigen update` bringt den Befehl auf die Version deiner Plattform. Für eine weitere Firma melde dich mit `eigen login` auch dort an und wechsle mit `eigen switch`.
