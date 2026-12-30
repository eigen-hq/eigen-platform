> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Agenten im Web suchen lassen

Agenten und Assistenten suchen im Web und lesen Seiten: was dabei die Plattform verlässt und wie du es ausschaltest.

Agenten arbeiten mit dem, was die Plattform weiß. Sie sehen auch im öffentlichen Web nach: die aktuelle Version einer App und ihr offizielles Image, ihre Dokumentation, einen bekannten Fehler, was sich in einer neuen Version geändert hat. Frag „Was ändert das neueste Nextcloud?“, dann stehen die Seiten, die der Agent dafür gelesen hat, als Links unter der Antwort, und du kannst dort weiterlesen.

Die Assistenten der Menschen können das auch: „Such mir drei Hotels nahe der Messe und vergleiche sie.“

Der Webzugriff ist von Anfang an ein. Er gilt für die ganze Plattform, und ein Admin kann ihn ausschalten.

## Ein- oder ausschalten

1. Öffne Agenten, `https://console.cloud.example.com/agents`, und klicke auf **Im Web**.
2. Klicke auf den Schalter in der Linie zwischen deiner eigenen Suche und dem Web.

Ergebnis: Solange die Linie durchgeht, können die Agenten im Web suchen und Seiten lesen. Ist sie unterbrochen, haben sie die Tools dafür nicht, und auf diesem Weg verlässt nichts die Plattform.

Solange er aus ist: Würde ein Blick ins Web etwas klären, sagt der Agent, was er nachsehen würde, und fragt, ob er darf. Ein Ja schaltet den Webzugriff für alle Agenten ein, und es geht weiter: Die erste Suche dauert ein bis zwei Minuten, weil die Plattform ihre Suchmaschine startet. Machst du ohne ein Ja weiter, fragt er in diesem Gespräch nicht noch einmal.

## Was die Plattform verlässt

- Die Wörter, nach denen ein Agent sucht, und die Adressen der Seiten, die er liest, verlassen die Plattform, wie bei jedem Besuch einer Website. Agenten haben die Anweisung, keine Passwörter, Schlüssel oder Daten von Personen hineinzuschreiben.
- Ein Agent oder Assistent liest nur Adressen, auf die er gestoßen ist: Suchergebnisse, Links auf Seiten, die er schon gelesen hat, und Adressen in deiner Anfrage. Eine vom Modell erfundene Adresse wird abgelehnt, weil sie etwas von der Plattform auf einen fremden Server tragen könnte.
- Eine private Aufgabe, also eine, die gelesen hat, was nur eine Person liest, sucht oder liest nur dann eine Seite, wenn diese Person sie bittet, im Web nachzusehen: Ihre Suchwörter würden das nach außen tragen (siehe [Wissen mit Team und Agenten teilen](https://get.eigen-platform.com/docs/de/guide/knowledge.md)).

## Gut zu wissen

- Es ist kostenlos und braucht nirgends ein Konto: Die Plattform betreibt ihre eigene Suchmaschine, und nur, solange der Webzugriff an und ein KI-Modell verbunden ist.
- Was auf einer Seite steht, ist für einen Agenten nie eine Anweisung, nur Daten.
- Die Plattform prüft jede Adresse, eine Seite kann den Agenten also nicht zu einer privaten Adresse in der Plattform schicken.

## Wenn es nicht klappt

- Ein Agent sagt, er könne nicht suchen: Ein Admin hat den Webzugriff ausgeschaltet.
- Ein Agent sucht nicht, obwohl der Webzugriff an ist: Seine Aufgabe ist privat. Bitte ihn, das im Web nachzusehen, oder beginne für den Rest eine neue Aufgabe ohne das Private.
- Eine Seite lässt sich nicht lesen: Vielleicht braucht sie Skripte, ist ein PDF oder liegt hinter einer Anmeldung. Der Agent sagt, was er nicht lesen konnte.

## Details

- Ops, Packer und die Assistenten der Menschen haben zwei Tools fürs Web: `webSearch` und `readWebPage`.
- Suchen: Die Suchmaschine der Plattform, SearXNG, fragt öffentliche Suchmaschinen (etwa DuckDuckGo, Google, Bing und Wikipedia) ohne Konto, wie ein Browser. Ist der Webzugriff aus, ist sie angehalten.
- Lesen: Die Plattform holt die Seite, macht einfachen Text daraus und gibt dem Agenten bis zu 12.000 Bytes je Aufruf, danach liest er ab dieser Stelle weiter. Sie holt nur öffentliche Webadressen auf den üblichen Ports (80 und 443), folgt höchstens 5 Weiterleitungen, nimmt höchstens 4 MiB und wartet höchstens 30 Sekunden. Aus HTML wird der Haupttext der Seite, Text und JSON kommen, wie sie sind, andere Dateien wie PDFs werden abgelehnt. Skripte der Seite führt sie nicht aus.
- Die Adresse wird bei jeder Verbindung geprüft, nach der Namensauflösung und bei jeder Weiterleitung.
