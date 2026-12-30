> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Wenn eine App etwas Verdächtiges getan hat

Was passiert, wenn eine App schürft, jemandem von außen eine Kommandozeile gibt oder die Passwortdatei des Systems liest, und wie du entscheidest, wie sie zurückkommt.

Eine App kann im Betrieb übernommen werden: durch eine Lücke in ihrem Code, ein gestohlenes Passwort oder ein fehlerhaftes Update. Ein Sensor auf jedem Server beobachtet, was die Apps tun, und greift bei dem ein, was keine App für ihre Arbeit braucht. Ops, der Agent der Plattform, sieht sich jeden Fall zuerst an. Du hörst also nur, was dich braucht. Einrichten musst du nichts.

**Schutz vor Schadsoftware** zeigt es hinter der Linse **Was Apps tun**: auf wie vielen Servern der Sensor läuft, was offen ist, was eine App sofort vom Netz trennt und was Ops sich zuerst ansieht. Ein Alarm, der auf dich wartet, steht auch oben auf der Seite Sicherheit unter **Wartet auf dich**, mit **Vom Netz trennen** und **Das ist harmlos** gleich dabei ([Sehen, ob du geschützt bist](https://get.eigen-platform.com/docs/de/guide/security.md)).

## Eine App wurde vom Netz getrennt

Der Sensor trennt eine App sofort, wenn sie eine Kryptowährung schürft, eine Kommandozeile an eine Netzwerkverbindung übergibt oder die Passwortdatei des Systems liest. Ein Webserver, der am eigenen Port der App antwortet, zählt nicht dazu. Eine getrennte App kann niemand mehr öffnen, und sie erreicht nichts außer ihrer eigenen Datenbank und ihren Dateien. Hat sie Backups, macht die Plattform eines, die Daten sind unberührt. Du bekommst eine einzige Mail, und die Übersicht sagt, welche App vom Netz getrennt ist und was sie getan hat.

1. Öffne die App und klicke auf **Ansehen und entscheiden**. Unter **Details** siehst du den Befehl oder die Datei, die Adresse, mit der sie sich verbunden hat, warum das wichtig ist und was Ops gefunden hat.
2. Hält Ops es für einen Angriff: **Backup wiederherstellen** holt einen Stand von davor zurück. Hat die App kein Backup, klicke auf **Reparieren lassen**: Ops kümmert sich darum. Oder entferne die App. Ändere die Passwörter und Schlüssel, die sie hatte.
3. War es ein Fehlalarm, sagt es die Mail ganz oben: Klicke auf **Wieder laufen lassen**. Tut die App das für ihre Arbeit, öffne **Details** und klicke auf **Dauerhaft erlauben**.

Ergebnis: Die App öffnet sich wieder unter ihrer Adresse. Wer wann entschieden hat, steht in ihren Änderungen. Ein Fall unter Datenschutz, mit seinen 72 Stunden, öffnet sich nur, wenn Ops die App nicht für harmlos hält oder nach zehn Minuten noch nicht entschieden hat.

## Ops konnte es nicht beurteilen

Eine Kommandozeile zu starten oder ein heruntergeladenes Programm auszuführen gehört bei vielen Apps zur Arbeit, aber auch zu der von jemandem, der eine übernommen hat. So eine App trennt die Plattform nicht. Ops sieht sich zuerst Logs und letzte Änderungen an. Was es für harmlos hält, bleibt mit dem Grund unter **Geklärt**, und niemand wird gestört. Kann es das nicht sagen, bekommst du eine Mail und eine Zeile in der Übersicht.

1. Öffne den Alarm und lies, was Ops geprüft hat. **Ops antworten oder ansehen, was geprüft wurde** öffnet das Gespräch.
2. Klicke auf **Vom Netz trennen**, wenn du der App nicht traust, auf **Das ist harmlos**, wenn du weißt, warum sie das tut, oder auf **Dauerhaft erlauben**, wenn es zu ihrer Arbeit gehört.

## Die App ist inzwischen entfernt

Von einer entfernten App läuft nichts mehr, aber ihre Daten bleiben, bis du sie löschst. War jemand darin, kommt das, was in den Daten hinterlassen wurde, bei einer neuen Installation zurück. Deshalb wartet ein Alarm, den niemand beurteilt hat, solange die Daten da sind.

1. Öffne den Alarm und klicke auf **Daten löschen** und dann auf **Endgültig löschen**. Die Backups bleiben.
2. Weißt du, warum die App das getan hat, klicke auf **Das ist harmlos** und behalte die Daten.

Ergebnis: Der Alarm verschwindet von der Seite Start. Unter **Schutz vor Schadsoftware** kannst du ihn weiter lesen.

## Etwas dauerhaft erlauben

**Dauerhaft erlauben** lässt eine App ab jetzt eine bestimmte Sache tun, etwa Forgejo bei jedem Push eine Kommandozeile starten. Der Sensor meldet das bei dieser App nicht mehr, andere überwacht er wie bisher. Was du erlaubt hast, steht auf derselben Seite unter **Dauerhaft erlaubt**, **Rückgängig** überwacht die App wieder. Eine neu installierte App wird von Anfang an überwacht.

## Gut zu wissen

- Eine vom Sensor getrennte App kommt nur zurück, wenn ein Admin sie wieder verbindet. Ops kann das nicht und ein Assistent auch nicht.
- Der Sensor erkennt Schürfprogramme an ihrem Namen und an den Pools, die sie nennen. Eines mit neuem Namen oder eines, das in das Programm der App eingebaut ist, bemerkt er nicht.
- Er sieht nicht, was eine App mit den Rechten tut, die sie für ihre Arbeit hat, etwa wenn sie ihre eigenen Daten irgendwohin schickt.
- Er braucht auf jedem Server etwa 110 MiB Arbeitsspeicher und ein Zehntel eines Kerns.

## Wenn es nicht klappt

- Der Sensor läuft nicht, oder ein Server wird nicht überwacht: Er startet mit dem Server. Frag Ops, warum er dort nicht läuft. Was Apps auf diesem Server tun, bleibt solange unbemerkt.
- „Ops sieht nach“ steht lange da: Ops ordnet innerhalb von Minuten ein. Läuft es nicht, wartet der Alarm, und du kannst selbst entscheiden.
- Ein Fehlalarm kommt immer wieder: Erlaube es für diese App dauerhaft.

## Details

- Die Regeln: `miner`, `reverse-shell`, `secrets` und `fan-out` (die App hat in einer Minute mehr Server erreicht, als erlaubt ist) trennen die App sofort. `shell` (eine Kommandozeile, die das Programm der App startet) und `new-program` (ein Programm, das die App im Betrieb geschrieben hat) gehen zuerst an Ops. Die eigene Kommandozeile eines Admins in einer App zählt nicht.
- Ein Alarm bleibt 90 Tage, nachdem die App es zuletzt getan hat, Wiederholungen werden gezählt. Hast du eine App wieder verbunden und sie tut es noch einmal, ist das ein neuer Alarm, und sie wird wieder getrennt.
- Apps in der Sandbox werden über die Sandbox selbst überwacht, Apps auf dem Server über dessen Kernel. Was die Plattform neben einer App betreibt, etwa ihre Datenbank, bleibt außen vor.
- Skripte und Assistenten lesen es über die API: `listAlerts` und `getAlert`. Entschieden wird mit `decideAlert`, `setSensorAllowed` und `reconnectApp`, durch einen Admin. Ein Agent fragt vorher nach einem Ja oder folgt dem, was der Admin zum Alarm gesagt hat.
