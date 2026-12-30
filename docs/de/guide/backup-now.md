> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Jetzt sichern oder ein Backup behalten

Mach ein Backup, bevor du etwas Riskantes tust, und behalte eines länger als üblich.

Mach vor etwas Riskantem ein Backup von Hand: vor einem großen Update, dem Umzug auf einen anderen Server, dem Urlaub. Behalte eines, wenn du es vielleicht noch nach den üblichen 30 Tagen brauchst.

## Jetzt sichern

1. Öffne Backups, `https://console.cloud.example.com/backups`, klicke unter **Kopien** auf **Alle Backups und Einstellungen** und dann auf **Alle Apps sichern**.
2. Nur einzelne? Klicke stattdessen auf **Einzelne Apps sichern** und wähle sie aus. Haben Apps kein brauchbares Backup, sichert der erste Knopf genau diese.

Ergebnis: Die Apps werden nacheinander gesichert und laufen dabei weiter. Einen Tag lang steht im Fenster, wie es lief. Was fehlschlug, steht mit dem Grund unter **Was nicht geklappt hat**.

Tipp: Auf der Seite einer App sichert **Jetzt sichern** nur diese App.

## Ein Backup behalten

1. Such unter **Tag für Tag** in **Alle Backups und Einstellungen** das Backup, etwa das von kurz vor einem riskanten Update.
2. Klicke auf **Behalten**.

Ergebnis: Es steht unter **Länger behalten** mit dem Hinweis **Aufbewahrt**, und die Plattform löscht es nicht. Brauchst du es nicht mehr, klicke auf **Nicht mehr behalten**. Ist es älter als die Aufbewahrung, wird es dann mit den nächsten Backups der App gelöscht.

## Wenn es nicht klappt

- Eine App wird übersprungen: Sie hat keine Backups, etwa eine persönliche App oder eine ohne Daten. Die Zeile sagt, warum.
- Ein Backup sagt, dass es noch nicht losgegangen ist: Der Grund steht daneben. Es beginnt von selbst, sobald das vorbei ist. Nach 15 Minuten gilt es als fehlgeschlagen.
- **Behalten** fehlt bei einem Backup: Eines in einem früheren Ziel, eines, das nicht fertig wurde, und eines von einer entfernten App lassen sich nicht behalten.

## Details

- Die Plattform markiert ein behaltenes Backup sofort, und innerhalb von Minuten steht die Markierung auch im Ziel. Eine Plattform, die diese später am selben Ziel ersetzt, liest sie dort. Bis dahin sagt die Seite, dass die Markierung noch fehlt.
- Ein Agent darf die App sichern, an der er arbeitet (`createBackup`, oder `createBackups` für mehrere), weil ein Backup nichts ändert. Er darf auch eines behalten (`keepBackup`), etwa bevor er eine App repariert. Freigeben kann es nur ein Admin (`releaseBackup`), weil die Plattform danach Daten löschen darf.
