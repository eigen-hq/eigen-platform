> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Eine ganze Aufgabe abgeben

Jemand fängt an, wechselt oder geht, eine Abteilung entsteht, eine App öffnet sich für ein Team: Sag es in einem Satz, sieh, was geändert wurde, und nimm alles mit einem Klick zurück.

Jemand fängt am Montag an, eine Abteilung wird geteilt, die Finanzen brauchen die neue App: Sag es in einem Satz, und der Agent Ops macht alles davon in der richtigen Reihenfolge. Du führst keine Liste, und ein Klick nimmt alles zurück.

Bevor du anfängst: Du brauchst die Rolle Admin, und die Agenten brauchen ein Modell ([Die KI-Modelle auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)).

## Sagen, was gelten soll

1. Klicke auf einer beliebigen Seite unten rechts auf den Agenten und schreib die Aufgabe, zum Beispiel:

- „Ben Krause fängt am Montag in der Abteilung Büro an, ben@example.com.“
- „Richte die Abteilungen Vertrieb, Support und Finanzen ein. Der Vertrieb bekommt das CRM und die App für Rechnungen, die Finanzen die für Buchhaltung.“
- „Anna wechselt vom Vertrieb in die Finanzen.“
- „Nimm Anna in Nextcloud in die Gruppe editors auf.“

Ops liest, wer in welcher Gruppe ist, wer welche App öffnen darf und was jede App die Plattform darin tun lässt. Hast du jede App, Gruppe und Person genannt, erledigt es die ganze Aufgabe sofort.

Musste es etwas ergänzen oder löscht ein Schritt etwas, fragt es zuerst mit einer Karte: jeder Schritt der Reihe nach und in einfachen Worten, etwa „Finanzen als Abteilung erstellen“ oder „CRM für Finanzen öffnen (bisher: Vertrieb)“. Bei einem Schritt, der sich nicht zurücknehmen lässt, steht, was er bedeutet, etwa dass nichts ihn wiederherstellt und Mails dorthin ab dann zurückkommen. Was ein Schritt sonst noch einstellt, steht darunter, etwa ob jemand auch von einer Adresse schreiben darf. Klicke auf **Ja, mach das**, um loszulegen, oder auf **Nein**, um es zu lassen. Soll etwas anders sein, antworte in deinen Worten („Die Finanzen sollen das CRM nicht bekommen“), dann zeigt dir Ops eine neue.

Dieselbe Karte steht mit jedem Schritt auf deiner Startseite, auch auf dem Handy. Sind es mehr als vier, klicke auf **Ansehen und entscheiden** und lies zuerst alle.

Ergebnis: Die Schritte laufen der Reihe nach, in deinem Namen. Gruppen und Personen ändern sich sofort. Wer eine App öffnen darf und Schritte in einer App werden zu Änderungen unter Änderungen, die einen Moment später laufen, mit einem Backup vorher, wo die App Daten hat.

## Sehen, was geändert wurde, und es zurücknehmen

Unter der Antwort steht **Was ich geändert habe**: alles, was wirklich getan wurde, aus den Aufzeichnungen der Plattform und nicht aus den Worten des Agenten.

1. Lies es. Die falsche Abteilung, ein Tippfehler im Namen? Klicke auf **Rückgängig**, oder schreib „mach das rückgängig“.

Ergebnis: Alles ist wie vorher: Das Konto ist weg, und der Link in der Einladung öffnet nichts mehr, die Gruppe ist weg, wer gewechselt hat, ist zurück, und die Apps sind für die offen, für die sie es vorher waren. Der Anmeldename ist wieder frei, du kannst die Aufgabe also noch einmal richtig sagen.

Dasselbe **Rückgängig** steht im Aktivitätsprotokoll beim Eintrag dieser Arbeit, auch Wochen später ([Das Aktivitätsprotokoll lesen](https://get.eigen-platform.com/docs/de/guide/audit.md)).

Was sich damit nicht zurücknehmen lässt, steht dort schon vor dem Klick, etwa ein Befehl, der in einer App lief.

## Gut zu wissen

- Ein Passwort geht nie durch einen Plan: Der Agent gibt dir einen Link, unter dem nur du es eingibst oder liest.
- Eine Person zu entfernen, wartet auf deine Genehmigung, mit einer eigenen Karte.
- Eine Gruppe entfernt ein Plan, wenn du darum bittest: „Entferne die Gruppe Vertrieb, wir haben sie aufgelöst.“ Der Schritt sagt, wer welche App verliert, und der Plan wartet auf deine Genehmigung ([Personen in Gruppen ordnen](https://get.eigen-platform.com/docs/de/guide/groups.md)).
- Eine Einladung geht nur per Mail raus. Ohne Mail lade die Person selbst ein, dann siehst du einmal ihr Einmalpasswort ([Eine Person hinzufügen](https://get.eigen-platform.com/docs/de/guide/people.md)).

## Wenn es nicht klappt

- Ein Schritt scheitert: Dort hält der Plan an. Die Schritte davor bleiben, der Rest lief nicht, und **Rückgängig** nimmt die gelaufenen zurück. Der Agent sagt, welcher Schritt warum gescheitert ist, und schlägt einen Plan für den Rest vor.
- „Ben Krause hat sich inzwischen angemeldet“, „Büro wird inzwischen benutzt“ oder „wurde inzwischen erneut geändert“, wenn du auf **Rückgängig** klickst: Inzwischen arbeitet jemand damit, deshalb ändert die Plattform nichts. Die Meldung sagt, was im Weg ist und was du stattdessen tun kannst.
- **Rückgängig** fehlt: Nur Admins haben es, und hier nur für das, was mit Personen, Gruppen und dem Zugriff auf Apps getan wurde. Eine Änderung einer App hat ihr eigenes ([Entscheiden, was auf dich wartet](https://get.eigen-platform.com/docs/de/guide/changes.md)).

## Details

- Dahinter steht das Tool `runPlan`. Seine Antwort enthält als `undo` die Nummer des Eintrags in den Aufzeichnungen, und `undoAction` mit dieser Nummer nimmt es zurück. Dein eigener Assistent nutzt dieselben beiden.
- Bevor etwas zurückgenommen wird, prüft die Plattform alles. Es läuft in deinem Namen und braucht dieselben Rechte wie die Aufgabe. Im Aktivitätsprotokoll ist es ein eigener Eintrag.
- Ein neues Konto, das niemand benutzt hat, ist sofort endgültig weg, nicht erst nach 20 Tagen wie bei einer Person, die du entfernst.
