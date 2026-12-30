> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Lesen, was sich die Agenten merken

Lies, ergänze, berichtige und vergiss die Notizen, die Agenten über Aufgaben hinweg behalten.

Agenten machen sich Notizen, damit die nächste Aufgabe nicht bei null beginnt: eine gefundene Ursache und ihre Lösung, eine Eigenheit einer App, eine Regel eures Hauses. Lies sie, um zu sehen, wonach die Agenten sich richten, ergänze, was sie nicht herausfinden können, und berichtige, was falsch ist.

Bevor du anfängst: Du brauchst die Rolle Admin. Die Notizen stehen in den Einstellungen, `https://console.cloud.example.com/me`. Unter Agenten zeigt **Was sie sich merken** die neuesten.

## Die Notizen lesen

1. Klicke in den Einstellungen auf **Alle Notizen**. Dort liegen sie als Zettel: zuerst die, die **Alle Aufgaben** lesen, dann die jeder App, die nur Aufgaben zu dieser App lesen.
2. Das Gesicht auf einem Zettel ist das eines Agenten, bei einer Person stehen ihre Initialen. Klicke auf den Zettel, um zu sehen, wer ihn geschrieben hat, mit **Gespräch ›** zur Aufgabe, aus der er stammt.

Oder öffne die Seite einer App und klicke auf **Meine Notizen**: Dort steht, was über diese App notiert ist und was ein Agent für wann zugesagt hat.

## Eine Notiz ergänzen

1. Klicke auf den leeren Zettel: **Für alle Aufgaben**, oder den einer App. Hat die App noch keine Notiz, klicke zuerst neben **Andere App** auf ihr Logo.
2. Schreib eine Tatsache, etwa „Backups gehen auf das NAS im Büro. Neustarts erst nach 18:00 Uhr.“
3. Klicke auf **Merken**.

Ergebnis: Jede spätere Aufgabe in diesem Bereich beginnt mit der Notiz.

Für eine Notiz zu einer App öffne auf ihrer Seite **Meine Notizen**, schreib sie dort und klicke auf **Merken**.

Ergänze, was stimmt und was Agenten nicht herausfinden können: eine Richtlinie, eine Vorliebe, den Grund für eine ungewöhnliche Einstellung. Eine Notiz ist ein Hinweis, den die Agenten prüfen, nie eine Anweisung. Für eine Regel, die gelten muss, nutze die **Anweisungen** des Agenten ([Festlegen, was die Agenten dürfen](https://get.eigen-platform.com/docs/de/guide/crew.md)).

## Eine Notiz berichtigen oder vergessen

1. Klicke auf den Zettel und dann auf **Berichtigen**.
2. Ändere den Text und klicke auf **Speichern**.

Sollen Agenten eine Notiz nicht mehr lesen, klicke stattdessen auf **Vergessen**.

Ergebnis: Die alte Notiz bleibt 30 Tage unter „vergessen, 30 Tage aufgehoben“. **Wiederherstellen** bringt sie zurück. Soll sie gar nicht bleiben, klicke dort auf sie und dann auf **Endgültig löschen**.

## Gut zu wissen

- Arbeit in einer App, etwa mit ihren Befehlen, endet mit einer Notiz zu dieser App, auch wenn es in der Aufgabe um die ganze Plattform ging: Der Agent notiert, was er in den Apps gelernt hat, in denen er gearbeitet hat, und in keiner anderen. Aufgaben zu dieser App beginnen mit der Notiz.
- Die Notiz eines Agenten dürfen Agenten berichtigen oder vergessen. Die einer Person bleibt: Nur ein Admin ändert sie.
- Schreib nie ein Passwort oder einen Schlüssel in eine Notiz.

## Wenn es nicht klappt

- Ein Agent wiederholt immer wieder etwas Falsches: Wähle bei der Notiz **Vergessen** oder **Berichtigen**.
- Ein Agent schreibt eine falsche Notiz noch einmal: Ergänze eine eigene, die sagt, was stimmt.
- Eine neue Notiz wird abgelehnt: Ein Bereich fasst höchstens 50 Notizen. Berichtige oder vergiss zuerst eine.
- Eine Aufgabe wartet ohne sichtbaren Grund: Vielleicht lassen sich die Notizen nicht lesen, weil die Datenbank der Plattform nicht antwortet. Versuche es gleich noch einmal. Bleibt es so, zeigt der Zustand der Plattform, was ausgefallen ist.

## Details

- Eine Notiz hat höchstens 500 Zeichen. **Alle Notizen** sagt oben, mit wie vielen Notizen jede Aufgabe beginnt.
- Den Bereich bestimmt die Aufgabe, nie das Modell. Eine Aufgabe zu einer App liest die Notizen der Plattform und die dieser App und darf die der App schreiben. Eine zur Plattform liest und schreibt deren Notizen. Wozu ein Log einer App einen Agenten überredet, erreicht also nur spätere Aufgaben zu dieser App. Notizen über eine Person entstehen nur in Aufgaben zur Plattform, und nur die Aufgaben dieser Person lesen sie.
- Jede Aufgabe bekommt ihre Notizen in den Anweisungen, je eine Zeile mit Namen und Datum. Lassen sie sich nicht lesen, beginnt die Aufgabe nicht, sondern wartet.
- Eine Notiz zu einer App übersteht eine Neuinstallation, weil sie die App nennt, nicht eine Installation.
- Eine Notiz ist eine Tatsache, ein eigenes Wort deiner Firma („die Cloud“ heißt Dateien) oder eine Regel. Sie kann auch von einer Person handeln: Dann lesen sie nur deren Aufgaben, und die Person liest und vergisst sie in ihren Einstellungen ([Den Agenten sagen, wie du es magst](https://get.eigen-platform.com/docs/de/guide/agents-and-you.md)).
- Agenten ändern nur Notizen von Agenten, im Bereich ihrer Aufgabe. Ist die Aufgabe privat (sie hat gelesen, was nur eine Person liest), schreibt ein Agent nur eine Notiz, wenn diese Person darum bittet. So gelangt ein privater Eintrag nicht von selbst in Notizen, die alle Aufgaben lesen.
- **Wiederherstellen** legt ab, was die Notiz ersetzt hat. **Endgültig löschen** und dann **Ja, endgültig löschen** entfernt eine abgelegte Notiz sofort, sonst verschwindet sie nach 30 Tagen bei der nächsten Änderung.
