> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Eine App entfernen

Entferne eine App von der Plattform und entscheide, ob ihre Daten bleiben.

Entferne eine App, wenn sie niemand mehr braucht. Du entscheidest, ob ihre Daten bleiben oder mit gelöscht werden.

Bevor du anfängst: Du brauchst die Rolle Admin. Eine persönliche App entfernt die Person, der sie gehört, genauso.

## Die App entfernen

1. Öffne unter Apps, `https://console.cloud.example.com/apps`, die Seite der App und geh weit unten zu **Wenn du sie nicht mehr brauchst**.
2. Klicke neben **Entfernen, Daten behalten** auf **Entfernen**, oder neben **Entfernen und Daten löschen** auf **Entfernen und löschen**. Bei einer persönlichen App oder einer Kopie gibt es nur das Zweite, ihre Daten werden immer mit gelöscht.
3. Bestätige. Die Console fragt noch einmal nach. Das ist die Genehmigung, das Entfernen beginnt also sofort.

Ergebnis: Die App ist weg. Eine App der Firma hat die Plattform vorher gesichert, und ihre Backups bleiben in beiden Fällen am Speicherort ([Den Speicherort für Backups festlegen](https://get.eigen-platform.com/docs/de/guide/backups.md)). Eine persönliche App hat keine Backups.

Achtung: **Entfernen und löschen** löscht die Daten der App auf der Plattform, und das lässt sich nicht rückgängig machen.

## Gut zu wissen

- Bei **Entfernen, Daten behalten** bleiben die Daten auf der Plattform. Eine App, die du später unter demselben Namen installierst, übernimmt sie.
- Bittest du einen Agenten, eine App zu entfernen, tut er es sofort. Die Daten bleiben, eine neue Installation holt sie also zurück. Schlägt er es selbst vor, wartet es auf dich, und das endgültige Löschen der Daten ebenso.

## Wenn es nicht klappt

- Das Entfernen wird abgelehnt: Es würde einer anderen App schaden. Eine Datenbank der Plattform ([Von außen auf die Datenbank einer App zugreifen](https://get.eigen-platform.com/docs/de/guide/databases.md)) lässt sich nicht entfernen, solange Apps sie nutzen. Entferne zuerst diese Apps.
- **Entfernen und löschen** hält an, weil das Backup davor nicht geklappt hat: Gelöscht wurde nichts. Wähle **Entfernen, Daten behalten**, das geht auch bei einer kaputten App. Bist du sicher, dass niemand die Daten braucht, lösche sie danach unter Speicher.
- Die App ist noch da: Das Entfernen läuft noch oder hat nicht geklappt. Nach einer Stunde endet die Änderung und sagt es, und die Plattform versucht es weiter. Öffne sie unter Änderungen, `https://console.cloud.example.com/changes`.

## Details

- Agenten entfernen eine App mit `removeApp`. Sollen auch die Daten gelöscht werden, wartet es auf eine Person, weil sich das nicht rückgängig machen lässt. Die Frage sagt vorher, und zwar von der Plattform selbst und nicht vom Agenten, was gelöscht wird, ob es davor ein Backup gibt und welche Backups bleiben.
