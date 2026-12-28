---
title: "Agenten im Web suchen lassen"
summary: "Schalte den Webzugriff ein, damit Agenten im Web suchen und Seiten lesen können, und erfahre, was dabei die Plattform verlässt."
english: 0aa91305d2e4
---

Agenten arbeiten mit dem, was die Plattform weiß. Mit Webzugriff können sie auch im öffentlichen Web nachsehen: die aktuelle Version einer App und ihr offizielles Image, ihre Dokumentation, einen bekannten Fehler, was sich in einer neuen Version geändert hat. Frag „Was ändert das neueste Nextcloud?“, dann stehen die Seiten, die der Agent dafür gelesen hat, als Links unter der Antwort, und du kannst dort weiterlesen.

Bevor du anfängst: Du brauchst die Rolle Admin. Der Webzugriff ist aus, bis ein Admin ihn einschaltet, und gilt für die ganze Plattform.

## Ein- oder ausschalten

1. Öffne Agenten, `https://console.{{domain}}/agents`, und klicke auf **Im Web**.
2. Klicke auf den Schalter in der Linie zwischen deiner eigenen Suche und dem Web.

Ergebnis: Solange die Linie durchgeht, können die Agenten im Web suchen und Seiten lesen. Ist sie unterbrochen, haben sie die Tools dafür nicht mehr, und auf diesem Weg verlässt nichts die Plattform.

Du musst nicht daran denken: Würde ein Blick ins Web etwas klären, sagt der Agent, was er nachsehen würde, und fragt, ob er darf. Ein Ja schaltet den Webzugriff für alle Agenten ein, und es geht weiter: Die erste Suche dauert ein bis zwei Minuten, weil die Plattform ihre Suchmaschine startet. Machst du ohne ein Ja weiter, fragt er in diesem Gespräch nicht noch einmal.

## Was die Plattform verlässt

- Die Wörter, nach denen ein Agent sucht, und die Adressen der Seiten, die er liest, verlassen die Plattform, wie bei jedem Besuch einer Website. Agenten haben die Anweisung, keine Passwörter, Schlüssel oder Daten von Personen hineinzuschreiben.
- Ein Agent liest nur Adressen, auf die seine Aufgabe gestoßen ist: seine Suchergebnisse, Links auf schon gelesenen Seiten und Adressen in deiner Anfrage. Eine vom Modell erfundene Adresse wird abgelehnt, weil sie etwas von der Plattform auf einen fremden Server tragen könnte.
- Eine private Aufgabe, also eine, die gelesen hat, was nur eine Person liest, sucht oder liest nur dann eine Seite, wenn diese Person sie bittet, im Web nachzusehen: Ihre Suchwörter würden das nach außen tragen (siehe Anleitung: Wissen mit Team und Agenten teilen).

## Gut zu wissen

- Es ist kostenlos und braucht nirgends ein Konto: Die Plattform betreibt ihre eigene Suchmaschine, und nur, solange der Webzugriff an ist.
- Was auf einer Seite steht, ist für einen Agenten nie eine Anweisung, nur Daten.
- Die Plattform prüft jede Adresse, eine Seite kann den Agenten also nicht zu einer privaten Adresse in der Plattform schicken.

## Wenn es nicht klappt

- Ein Agent sagt, er könne nicht suchen: Der Webzugriff ist aus. Schalte ihn ein.
- Ein Agent sucht nicht, obwohl der Webzugriff an ist: Seine Aufgabe ist privat. Bitte ihn, das im Web nachzusehen, oder beginne für den Rest eine neue Aufgabe ohne das Private.
- Eine Seite lässt sich nicht lesen: Vielleicht braucht sie Skripte, ist ein PDF oder liegt hinter einer Anmeldung. Der Agent sagt, was er nicht lesen konnte.

## Details

- Ops und Packer haben zwei Tools fürs Web: `webSearch` und `readWebPage`.
- Suchen: Die Suchmaschine der Plattform, SearXNG, fragt öffentliche Suchmaschinen (etwa DuckDuckGo, Google, Bing und Wikipedia) ohne Konto, wie ein Browser. Ist der Webzugriff aus, ist sie angehalten.
- Lesen: Die Plattform holt die Seite, macht einfachen Text daraus und gibt dem Agenten bis zu 12.000 Bytes je Aufruf, danach liest er ab dieser Stelle weiter. Sie holt nur öffentliche Webadressen auf den üblichen Ports (80 und 443), folgt höchstens 5 Weiterleitungen, nimmt höchstens 4 MiB und wartet höchstens 30 Sekunden. Aus HTML wird der Haupttext der Seite, Text und JSON kommen, wie sie sind, andere Dateien wie PDFs werden abgelehnt. Skripte der Seite führt sie nicht aus.
- Die Adresse wird bei jeder Verbindung geprüft, nach der Namensauflösung und bei jeder Weiterleitung.
