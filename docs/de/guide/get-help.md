> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Hilfe vom Agenten bekommen

Alle, die hier arbeiten, fragen den Agenten in ihren eigenen Worten: Etwas geht nicht, etwas fehlt, etwas sieht seltsam aus. Er hilft oder holt Hilfe.

Du musst nicht wissen, wen du anrufen sollst. Der Agent unten rechts in der Console ist für alle da, die in der Firma arbeiten, nicht nur für die, die sich um die IT kümmern. Sag, was nicht stimmt oder was du brauchst, wie du es jemandem aus dem Team sagen würdest. Ein ungenauer Satz reicht: Wenn nötig, fragt er einmal zurück.

Bevor du anfängst: Melde dich unter `https://console.cloud.example.com` mit deinem gewohnten Konto an. Die Agenten brauchen ein Modell, das ein Admin einmal verbindet ([Die KI-Modelle auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)). Bis dahin wartet deine Frage: Die Admins erfahren, dass jemand eine Antwort braucht, und sie kommt von selbst, sobald eines da ist.

## Fragen

1. Klicke unten rechts auf den Agenten (am Handy auf das Gesicht in der Mitte der Leiste) oder auf der Seite Start auf **Frag mich**.
2. Schreib, worum es geht: „Notizen zeigt eine leere Seite“, „Ich brauche etwas für Rechnungen“, „Ich habe auf einen komischen Link geklickt“, „Mein Laptop ist weg“.
3. Drück Enter. Fragt er etwas, klicke auf eine der Antworten oder schreib deine eigene.

Ergebnis: Er antwortet in ein paar Sätzen, direkt dort. Was du selbst entscheiden darfst, erledigt er für dich: Er findet eine App für eine Aufgabe, fragt in deinem Namen nach Zugriff darauf, sperrt einen verlorenen Computer von dir, entfernt deine eigene App.

## Wenn etwas nicht funktioniert

1. Sag ihm, um welche App es geht und was du siehst. Den Grund musst du nicht herausfinden.

Ergebnis: Er sagt dir zuerst, ob die App für alle ausgefallen ist oder nur für dich. Dann gibt er das Problem an einen Agenten weiter, der hinter die Kulissen sehen und es reparieren darf. Du kannst die Seite schließen. Ist es gelöst oder muss zuerst eine Person etwas tun, schreibt er dir im selben Gespräch, und per Mail, wenn du nicht da bist. Melden zwei Personen dasselbe Problem, wird es einmal bearbeitet, und beide hören davon.

## Mit einer Person sprechen

1. Klicke auf die Regler im Feld und dann auf **Personen dazuholen**.
2. Klicke auf **Dazuholen**.

Ergebnis: Wer sich um eure IT kümmert, bekommt eine Mail mit deiner Frage, mit dem, was der Agent verstanden und geprüft hat, und mit einem Link zum Gespräch. Du musst es nicht zweimal erzählen.

## Wenn es nicht klappt

- „Ich bin noch mit dem beschäftigt, was du vorher wolltest“: Der Agent arbeitet schon an drei Dingen für dich. Warte, bis eines fertig ist, oder schreib ihm dort.
- „Von hier aus erreiche ich noch niemanden“: Wer sich um eure IT kümmert, hat auf der Plattform keine Mailadresse. Sag es ihnen direkt. Sie finden dein Gespräch unter Agenten, außer es gehört nur dir.
- Er sagt, dass es eine App gibt, sie aber nicht für dich offen ist: Bitte ihn um Zugriff. Er schickt die Frage an einen Admin, und du bekommst die Antwort ([Über Anfragen aus dem Team entscheiden](https://get.eigen-platform.com/docs/de/guide/requests.md)).
- Er sagt, dass noch keine KI verbunden ist: Lass die Frage stehen. Die Admins wissen, dass jemand wartet, und die Antwort kommt im selben Gespräch und per Mail. **Frage zurückziehen** nimmt sie zurück.

## Details

- Admins können lesen, was du und der Agent hier schreiben, damit sie helfen können. Sonst niemand.
- Hat der Agent etwas geöffnet, das nur du lesen darfst, etwa eine Mail oder Datei von dir, gehört das ganze Gespräch nur dir. Admins sehen dann, dass es da ist und ob es fertig ist, nicht, was darin steht. Holst du mit **Personen dazuholen** jemanden dazu, liest diese Person alles, antworten kannst dort weiter nur du.
- Der Agent hat deine Rechte und nicht mehr: Er liest und tut, was du selbst tun könntest. Er gibt dir nie etwas, das nicht für dich offen ist.
- Er gibt weiter, was du ihm über das Problem erzählt hast. Zurück kommt eine kurze Antwort, ohne Namen anderer und ohne technische Aufzeichnungen.
- Für Agenten und Assistenten: `createTask` beginnt ein Gespräch, `replyTask` setzt eines fort, `listTasks` listet die eigenen auf. `reportProblem` ruft der Agent in einem Gespräch auf, und `handOver` holt eine Person dazu.
