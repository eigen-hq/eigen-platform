> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Schadsoftware aus Dateien und Mails fernhalten

Was die Plattform prüft, bevor jemand im Team eine Datei oder Mail bekommt, was in Quarantäne ist, und wie du einen Fehlalarm freigibst.

Die Plattform prüft Dateien und Mails auf Schadsoftware, bevor sie jemand bekommt: was in eine App mit Dateiprüfung hochgeladen wird, etwa Nextcloud, und jede Mail, die in die Postfächer hier kommt oder sie verlässt. Einrichten musst du nichts. Der Scanner startet mit dem ersten Postfach oder der ersten solchen App von selbst.

**Schutz vor Schadsoftware** zeigt alles auf einer Seite: vier Linsen für das, was überwacht wird (Dateien, Mails, was Apps mitbringen und was sie tun), und ein Regal mit einem Glas für alles, was gestoppt wurde. Steht dort etwas, kommt es zuerst. Klicke auf eine Linse, um zu sehen, was dahintersteht, oder auf ein Glas, um seine Geschichte zu lesen. Ein Glas ohne Deckel läuft noch. Eine Karte unter Apps führt dorthin, und was kürzlich gestoppt wurde, wartet auch in der Übersicht auf dich.

## Eine Datei oder Mail wurde gestoppt

Niemand hat sie bekommen. Eine Datei wurde beim Hochladen abgelehnt. Statt einer Mail von außen kam ein Hinweis mit Absender und Betreff an. Wer aus dem Team Schadsoftware verschickt hat, hat im Mailprogramm gelesen, dass sie abgelehnt wurde.

1. Öffne **Schutz vor Schadsoftware** und klicke auf das Glas mit der Datei. Das Bild zeigt, woher sie kam und dass niemand sie bekommen hat. Darunter liest du **Was es ist** und **Woher sie kam**.
2. Folge **Was du tun kannst**. Hat jemand aus dem Team sie hochgeladen oder verschickt und kennt sie nicht, ist der Computer vielleicht infiziert: Lass ihn prüfen.
3. Klicke auf **Endgültig löschen**. Bist du nicht sicher, frag zuerst im Feld darunter, Ops weiß, welche Datei du meinst.

Um alle wartenden Dateien auf einmal zu löschen, klicke auf die Zeile unter dem Regal, die sagt, wie viele es sind. Was du liegen lässt, wird nach 30 Tagen von selbst gelöscht.

## Es war ein Fehlalarm

1. Öffne die Datei, klicke auf **Das ist ein Fehlalarm** und lies, was eine Freigabe bewirkt.
2. Klicke auf **Freigeben**. Eine zurückgehaltene Mail wird sofort zugestellt. Eine Datei kann noch einmal hochgeladen werden, oder klicke auf **Kopie herunterladen** und gib sie weiter.

Genau dieser Inhalt kommt ab dann durch, in jeder App und per Mail. Eine Datei, die sich in einem Buchstaben unterscheidet, wird neu geprüft. Dein Name bleibt gespeichert. Anders überlegt? **Wieder sperren** gilt für jeden Ort, an dem dieselbe Datei gefunden wurde. Agenten und Assistenten können weder freigeben noch löschen.

## Kein Platz für den Scanner

Der Scanner braucht 1,1 GB Arbeitsspeicher für seine Signaturen. Hat kein Server so viel übrig und behält dabei ein Fünftel frei, startet er nicht. Spracheingabe und Vorlesen machen ihm zuerst Platz ([Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md)). Dateien und Mails kommen dann ungeprüft durch, und die Seite und die Übersicht sagen es. Wähle eines:

- **Server hinzufügen**, dann startet der Scanner von selbst.
- **Trotzdem starten**. An einem vollen Tag haben die Apps dann weniger Platz.
- **Darauf verzichten**. Die Seite sagt weiter, dass nichts geprüft wird, **Einschalten** holt ihn zurück.

## Wenn es nicht klappt

- „Der Scanner antwortet nicht“: Bis er es tut, lehnen Apps neue Dateien ab, und Mails warten beim Absender, der es von selbst wieder versucht. Ungeprüft kommt also nichts herein. Die Plattform startet ihn von selbst neu, und die Seite sagt, warum er anhielt. Bleibt es dabei, klicke auf **Ops fragen, warum**. Kann die Arbeit nicht warten, klicke auf **Vorerst alles durchlassen** und schalte ihn danach wieder ein.
- Es wird mit alten Signaturen geprüft: Die Plattform konnte vier Tage lang keine neuen holen, neuere Schadsoftware bleibt also unbemerkt. Die Seite zeigt den Fehler. Meist erreicht sie `database.clamav.net` im Internet nicht.
- „Der Scanner startet“: Beim ersten Mal lädt er die Signaturen, das dauert ein paar Minuten. Bis dahin kommt alles durch.
- Ein sehr großes Archiv wird abgelehnt, obwohl nichts gefunden wurde: Die Prüfung dauert länger als vier Minuten, und was nicht zu Ende geprüft ist, kommt nicht hinein. Teile es in mehrere kleinere auf.
- Nextcloud sagt „Virus ... is detected in the file. Upload cannot be completed.“: Die Prüfung funktioniert. Die Datei ist in Quarantäne.

## Was der Scanner nicht sieht

- Neue Schadsoftware, für die es noch keine Signatur gibt, und den Inhalt eines Archivs oder Dokuments mit Passwort.
- Was nach den ersten 100 MB einer Datei oder nach 200 MB eines entpackten Archivs kommt. Dasselbe gilt für ein Archiv mit mehr als 10.000 Dateien oder für mehr als sechzehn ineinander verpackte Archive.
- Dateien in einer App, die sie nicht prüfen lässt. Klicke auf der Seite auf **Dateien**, um zu sehen, welche es tun.
- Dateien, die vorher schon in einer App waren. Nextcloud prüft seine nach und nach.

Kein Fund ist kein Beweis. Den Virenschutz auf einem Computer ersetzt das nicht.

## Deine eigene App

Eine App, die deine Firma gebaut hat, lässt Uploads mit einer Zeile im Manifest prüfen, `needs.malwareScan: true`, und liest die Adresse des Scanners aus `CLAMAV_HOST` und `CLAMAV_PORT`. Vor einer Installation schaltest du es dort ein: **Prüfung auf Schadsoftware**. Bringt die Compose-Datei einer App ihr eigenes ClamAV mit, nutzt sie ohne dein Zutun das der Plattform. Die App muss den Scanner zu jeder Datei fragen und sie bei einem Fund ablehnen, das kann die Plattform nicht für sie tun.

## Details

- So siehst du es ohne Risiko, mit **Probiere es aus** auf der Seite: Lade die Testdatei von EICAR, die zum Ausprobieren von Virenscannern gemacht ist, in Nextcloud hoch oder schick sie an ein Postfach. Sie ist harmlos. Vielleicht hindert dich der Schutz deines eigenen Computers am Herunterladen.
- Der Scanner ist ClamAV. Seine Signaturen kommen mehrmals am Tag vom ClamAV-Projekt. Keine Datei, kein Name und kein Fingerabdruck verlässt die Plattform.
- Die Quarantäne bewahrt Kopien bis je 50 MB und zusammen 256 MB 30 Tage lang auf. Ist sie voll, werden die ältesten zuerst gelöscht. Ein Fund ohne Kopie steht 90 Tage auf der Liste. Eine größere Mail von außen mit Schadsoftware wird abgelehnt, und der Absender erfährt, warum.
- Agenten und die Assistenten von Personen lesen Zustand und Funde mit `getQuarantine`, ohne Personen, Absender und Ordner. Entschieden wird mit `releaseFind`, `deleteFind` und `setMalwareScanner`, durch einen Admin, in der Console oder über den eigenen Assistenten.
- Schädliche Pakete in einer App sind etwas anderes: [Was bei einem schädlichen Paket zu tun ist](https://get.eigen-platform.com/docs/de/guide/malware.md).
