---
title: "Nachweise für eine Prüfung bereitstellen"
summary: "Lade in einer Datei herunter, wie Änderungen, Zugriffe, Backups und Updates in einem Zeitraum geregelt waren und was ausfiel, und behebe zuerst, was dabei noch offen ist."
english: eef95a071cd3
---

Ein Kunde, eine Versicherung oder eine Prüferin fragt, wie eure IT geregelt ist: wer Änderungen genehmigt, wer was darf, ob sich Backups wirklich wiederherstellen lassen, was schiefging und was daraufhin geschah, ob Software aktuell und frei von bekannten Sicherheitslücken ist. All das hat die Plattform von selbst aufgezeichnet. Du wählst den Zeitraum und lädst die Nachweise herunter, von Hand schreibt niemand etwas.

Bevor du anfängst: Du brauchst die Rolle Admin.

## Die Nachweise herunterladen

1. Öffne Nachweise, `https://console.{{domain}}/evidence`. In der Leiste ist es ein Reiter von **Schutz und Updates**, als **Nachweise**.
2. Wähle den Zeitraum, nach dem gefragt wurde: **7 Tage**, **30 Tage**, **Quartal**, **Jahr**, oder **Von bis** und zwei Tage.
3. Der Ring zeigt die sieben Teile: hell, wo die Plattform es belegen kann, orange, wo noch etwas zu beheben ist. Die Liste daneben sagt dasselbe in Worten.
4. Klicke auf **Nachweise herunterladen**.

Ergebnis: eine ZIP-Datei, benannt nach dem Zeitraum, etwa `evidence-2026-09-22-to-2026-12-21.zip`. Leite diese eine Datei so weiter, wie sie ist, mehr braucht es nicht. Ihren Fingerabdruck bewahrt die Plattform im Aktivitätsprotokoll auf.

## Zuerst beheben, was offen ist

Übergeben kannst du die Nachweise jederzeit. **Wonach der Prüfer fragen kann** nennt, was in allen Teilen noch offen ist. Klicke auf **Bring sie mit mir in Ordnung**, dann geht der Agent es mit dir durch, oder neben einem Punkt auf **Ansehen**, um die Seite dazu zu öffnen. Lade die Datei danach neu herunter: Sie zeigt die Plattform, wie sie jetzt ist.

Klicke auf einen Teil, um ihn zu öffnen: seine Zahlen, was darin offen ist und unter **Technische Details** die Kontrollen, die er belegt, und die Dateien in der ZIP-Datei, in denen er steht.

Du kannst auch den Agenten fragen, etwa „Für die Prüfung brauchen wir Nachweise vom letzten Quartal“. Er antwortet mit den Teilen, dem, was zuerst zu beheben ist, und **Nachweise herunterladen** gleich in der Antwort.

## Was in der ZIP-Datei steckt

- `summary.html`: die Zusammenfassung zum Lesen und Übergeben, in der Sprache deiner Firma. Öffne sie im Browser und drucke sie, um sie als PDF zu behalten.
- Die Daten für die Programme der Prüfung: `evidence.json` mit allem und eine CSV je Teil: die Änderungen und wer jede genehmigt hat, das Aktivitätsprotokoll, Backups, Wiederherstellungstests, die Backups jeder App im Moment, die Vorfälle, Personen, wer jede App öffnet, Änderungen an Rechten, installierte und wartende Updates, die Server und die bekannten Lücken jeder App aus der nächtlichen Prüfung.
- `manifest.json` und `SHA256SUMS`: der Fingerabdruck jeder Datei.

## Zeigen, dass nichts verändert wurde

Vielleicht wird gefragt, ob die Datei wirklich die der Plattform ist. Im Ordner der entpackten Datei prüft `sha256sum -c SHA256SUMS` jede einzelne. Die letzte Zeile von `SHA256SUMS` ist der Fingerabdruck von `manifest.json`. Denselben bewahrt die Plattform im **Aktivitätsprotokoll** auf, bei dem Eintrag von dem Moment, in dem du die Nachweise heruntergeladen hast. Stimmen beide überein, wurde nichts verändert.

## Wenn es nicht klappt

- „Dem Zeitraum fehlt der Anfang“, „Der Zeitraum endet, bevor er anfängt“ oder „Der Zeitraum ist länger als ein Jahr“: Wähle ihn neu. Eine Datei umfasst höchstens 366 Tage.
- „So weit zurück reichen die Aufzeichnungen nicht“: Die Plattform bewahrt dieses Jahr und die drei davor auf. Für die Zeit davor nimm die ZIP-Datei, die du damals heruntergeladen hast.
- Die Plattform konnte eine ihrer Quellen nicht lesen (das Aktivitätsprotokoll, die Personen, die Apps): Dann entsteht keine Datei, und die Meldung nennt die Quelle. Versuch es in einer Minute noch einmal. Bleibt es dabei, frag den Agenten.

## Details

- Für den ganzen Zeitraum enthalten: die Änderungen (wer sie wollte, der Grund einer Person, wer entschied, eine Person oder eine Regel, wie sie ausging, das Backup davor), das Aktivitätsprotokoll, jedes Backup und jeder Wiederherstellungstest, die installierten Updates und jeder Vorfall: ein Ausfall einer App oder eines Teils der Plattform, ein Anzeichen für einen Angriff, etwas in Gefahr, jeweils mit Beginn, Ende und Ausgang. Einer, der noch andauert, steht unter dem, was zu beheben ist. Mit dem Stand beim Herunterladen: die Personen, ihre Rollen, Admins, zweite Faktoren und letzte Anmeldung, wer jede App von wo öffnet, die Regeln für die Anmeldung, wartende Updates, die Versionen der Server und was die letzte nächtliche Prüfung in den Images jeder App fand (kritische und hohe Lücken, für welche es eine Lösung gibt, Images, die sie nicht lesen konnte), daneben die Änderungen an Rechten in dem Zeitraum.
- Nicht enthalten: der Grund eines Agenten für eine Änderung und die Ausgabe eines Befehls, weil beides aus Logs zitieren kann, außerdem Mailadressen. Passwörter und Schlüssel nie.
- Jeder Teil nennt die Kontrollen aus SOC 2 und ISO 27001, die er belegt. Ob eine erfüllt ist, entscheidet, wer euch prüft.
- Wiederherstellungstests und Vorfälle werden ab dieser Version einzeln aufbewahrt. Für die Zeit davor zeigt jede App ihren letzten Test, und Vorfälle fehlen.
- Zeiten in der Zusammenfassung gelten in der Zeit deiner Firma, in den Daten in UTC.
- Die API dahinter ist `getEvidence` für die Teile und `createEvidence` für die ZIP-Datei. Agenten lesen die Teile in einer Aufgabe von einem Admin, herunterladen können die Datei nur Personen.
