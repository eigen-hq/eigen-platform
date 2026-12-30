> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Den Brief des Agenten lesen

Einmal in der Woche sieht der Agent von selbst nach allem und schreibt dir, was er getan hat, was ansteht und was er empfiehlt.

Du musst nicht wissen, wonach du fragen sollst. Jeden Montagmorgen um sechs geht der Agent deine ganze Plattform durch, wie es eine gute IT-Leitung täte: was immer wiederkommt, was wann ausläuft, ob du etwas verlieren könntest, wer hineinkommen könnte, was du bezahlst und niemand nutzt. Was sich rückgängig machen lässt, repariert er sofort. Dann schreibt er dir einen kurzen Brief.

Manches geht so langsam schief, dass keine Warnung kommt. Danach sucht die Plattform vor jedem Brief selbst, und der Agent greift es auf: eine App, die jeden Tag etwas mehr Arbeitsspeicher braucht und in ein paar Wochen stehen bliebe, ein Konto, das seit drei Monaten niemand benutzt hat, etwas, das seit mehr als einer Woche auf dich wartet.

Ein echtes Problem wartet nie darauf. Eine Warnung, ein gescheitertes Update oder eine Anfrage wird sofort bearbeitet.

Bevor du anfängst: Die Agenten brauchen ein Modell ([Die KI-Modelle auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)). Der erste Brief kommt am Morgen nach deiner ersten App.

## Lesen und antworten

1. Öffne den Brief aus der Mail, auf der Seite Start, wenn sonst nichts wartet (**Meinen Brief lesen**), oder auf der Seite Agenten unter **Routinecheck**.
2. Er beginnt damit, wie es steht. Ist alles gut, ist das der ganze Brief.
3. Darunter steht, was er empfiehlt, mit dem Nutzen für dich und was ohne passiert. Klicke auf **Das nehmen wir** bei dem, was du willst. Jede Empfehlung steht für sich: Ein Ja zu einer lehnt die anderen nicht ab. Ihr Knopf bleibt, heute und später in der Woche.
4. Willst du etwas fragen oder nein sagen, schreib in das Feld darunter, etwa „Warum ist das Wiki ausgefallen?“ oder „Lass Bens Konto, er ist im Urlaub“. Der Agent liest das vor dem nächsten Routinecheck und spricht es nicht wieder an.

Ergebnis: Der Agent führt aus, wozu du ja gesagt hast, und berichtet unter dem Brief. Der Brief selbst bleibt, wie er war, mit **Zugestimmt** oder der Änderung unter dem, was jemand angenommen hat.

## Jetzt nachsehen lassen oder den Rhythmus ändern

1. Öffne Agenten, `https://console.cloud.example.com/agents`, und klicke auf **Routinecheck**.
2. Klicke auf **Jetzt nachsehen**, wenn du wissen willst, wie es heute steht, etwa vor einem Urlaub.
3. Wähle unter **Wie oft** entweder **Täglich**, **Wöchentlich**, **Monatlich** oder **Auf Zuruf**.

Du kannst es auch dem Agenten oder deinem eigenen Assistenten sagen: „Sieh jetzt nach allem“, „Schreib mir nur einmal im Monat“.

## Wenn es nicht klappt

- Es heißt, dass noch keine KI verbunden ist: Verbinde eine ([Die KI-Modelle auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)).
- Es heißt, dass kein Agent den Routinecheck macht: Ops ist pausiert, oder der Routinecheck ist ausgeschaltet. Klicke auf seiner Seite auf **Fortsetzen**, oder schalte ihn unter **Übernimmt** wieder ein ([Festlegen, was die Agenten dürfen](https://get.eigen-platform.com/docs/de/guide/crew.md)).
- Es kam keine Mail, aber der Brief steht unter Agenten: Die Plattform kann noch keine Mails senden, oder die Admins haben keine Adresse ([Den Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md)).

## Details

- Der Brief geht einmal an jeden Admin, höchstens zwei Tage nach dem Routinecheck. Hast du ihn mit **Jetzt nachsehen** gestartet, kommt keine Mail: Du liest den Brief dort, wo du gefragt hast. Er läuft genauso wie am Montag und liest nichts, was nur du sehen darfst, jeder Admin darf den Brief also lesen. Das bleibt so, wenn jemand von euch antwortet: Privat werden kann nur, was ihr beide seitdem geschrieben habt, etwa weil der Agent dafür deine Mails geöffnet hat.
- Er kommt um 06:00 Uhr in der Zeitzone der Plattform: wöchentlich am Montag, monatlich am Ersten.
- Beim Routinecheck liest der Agent alle Apps der Firma und ändert nur, was sich rückgängig machen lässt. Von sich aus installiert er nie eine App, öffnet nichts für andere, lädt niemanden ein und gibt kein Geld aus: Das steht als Empfehlung im Brief. Persönliche Apps lässt er in Ruhe.
- Ein Routinecheck kostet, was seine Arbeit kostet, im Rahmen deines Budgets ([Budgets für KI festlegen](https://get.eigen-platform.com/docs/de/guide/budget.md)). Meist ist das eine Aufgabe in der Woche.
- Für Skripte und Assistenten: `getRounds` und `setRounds`. `listNoticed` enthält, was die Plattform für den nächsten Brief gefunden hat. Sofort startest du einen Routinecheck mit `createTask` und der Art `round`.
