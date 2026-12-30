> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Festlegen, was die Agenten dürfen

Pausiere einen Agenten, lass ihn vorher fragen oder ändere sein Modell, seine Anweisungen, seine Aufgaben und seine Tools.

Jeder Agent der Plattform hat ein eigenes Konto mit genau den Rechten, die du ihm gibst, und die Plattform prüft jeden seiner Aufrufe. Du kannst einen Agenten pausieren, ihn vor jeder Änderung fragen lassen oder einschränken, was er tun darf.

Bevor du anfängst: Du brauchst die Rolle Admin. Alles steht unter Agenten, `https://console.cloud.example.com/agents`: eine Karte für jeden Agenten mit seinen Aufgaben, seiner Woche Tag für Tag und dem, was er gerade tut oder zuletzt getan hat. Klicke auf sein Gesicht, um seine Seite zu öffnen.

Zwei Agenten bringt die Plattform mit. **Ops** findet heraus, warum eine App Aufmerksamkeit braucht, und beantwortet Fragen: Admins zur ganzen Plattform, allen anderen zu dem, was ihres ist. **Packer** macht aus einer Compose-Datei oder einem Repository eine App und schlägt ihre Installation vor. Neu starten, wiederherstellen, entfernen oder aktualisieren kann er Apps nicht.

## Einen Agenten pausieren

Das hilft, wenn ein Agent sich falsch verhält, wenn du kein Geld mehr ausgeben willst oder während du seine Einstellungen änderst.

1. Öffne die Seite des Agenten und klicke unter **Wie ich arbeite** auf **Pausieren**.

Ergebnis: Auf seiner Karte steht **Pausiert**. Er nimmt keine neue Aufgabe an, und seine laufenden warten. Nichts geht verloren. Mit **Fortsetzen** arbeitet er wieder.

## Ein Recht geben oder nehmen

Klicke unter Agenten auf **Was sie dürfen**. Jede Zeile ist etwas, das ein Agent tun kann, etwa „Eine App neu starten“, mit einem Zeichen je Agent: ein Haken heißt von selbst, ein Fragezeichen, dass er dich vorher fragt, ein Strich gar nicht. Links steht, was sich rückgängig machen lässt, rechts, was nie ohne dein Ja passiert. **Was ich darf** auf der Seite eines Agenten sagt dasselbe, mit einem Schalter für jedes.

1. Klicke auf das Zeichen.
2. Wähle **Von selbst**, **Fragt dich** oder **Gar nicht**.

Ergebnis: Es gilt ab dem nächsten Aufruf des Agenten, auch in laufenden Aufgaben. **Rückgängig** stellt es zurück. Steht **In einer App arbeiten** auf **Fragt dich**, warten auch die Aufrufe wieder auf dich, die du in Apps von selbst laufen lässt. Die Regeln dafür bleiben. Was sich nicht rückgängig machen lässt, wartet immer auf dich, egal, was du wählst, und was du genommen hast, lehnt die Plattform ab. Ein Agent kann das also nicht umgehen ([Wie Änderungen ablaufen](https://get.eigen-platform.com/docs/de/guide/how-changes.md)).

## Modell, Anweisungen oder Tools ändern

1. Öffne die Seite des Agenten und klicke unter **Wie ich arbeite** auf **Ändern**.
2. Ändere die Felder, die du brauchst (siehe unten).
3. Klicke auf **Speichern**.

Ergebnis: Auf der Seite steht „Gespeichert“. Ein Tool oder Modell gilt ab dem nächsten Aufruf des Agenten, auch in laufenden Aufgaben.

- **Modell**: **Übliches Modell**, das der Plattform, das gründlich nachdenkt; **Schnelles Modell**, für kurze, einfache Arbeit zu einem kleineren Preis; oder **Anderes Modell**, etwa `anthropic/claude-opus-5-6`. Lass einen Agenten, der Ursachen findet oder etwas ändert, beim üblichen.
- **Anweisungen**: was der Agent in jeder Aufgabe gesagt bekommt, etwa „Antworte auf Deutsch. Neustarts erst nach 18:00 Uhr.“ Nutze das für Regeln, die gelten müssen.
- **Aufgaben gleichzeitig**: wie viele Aufgaben er nebeneinander bearbeitet. Bei mehr läuft mehr auf einmal, und das Geld ist schneller ausgegeben. Der Rest wartet.
- **Übernimmt**: welche Arten von Aufgaben er annimmt: **Ursachen finden**, **Neue Apps vorbereiten**, **Fragen beantworten**, **Auffällige Apps prüfen** (was der Sensor gesehen hat, [Wenn eine App etwas Verdächtiges getan hat](https://get.eigen-platform.com/docs/de/guide/sensor.md)), **Nach dem Rechten sehen** (sein Routinecheck, [Den Brief des Agenten lesen](https://get.eigen-platform.com/docs/de/guide/round.md)).
- **Werkzeuge**: ein Schalter für jeden Aufruf der Plattform, den er nutzen darf, etwa „restart app“. Ein ausgeschaltetes Tool lehnt die Plattform ab, ein Agent kann das also nicht umgehen.

## Ein gegebenes Recht zurücknehmen

Ein Agent, dem ein Recht fehlt, bittet darum ([Die Agenten fragen](https://get.eigen-platform.com/docs/de/guide/agents.md)). Hast du mit **Immer** geantwortet, behält er es, bis du es zurücknimmst.

1. Öffne die Seite des Agenten.
2. Klicke unter **Auf Nachfrage erlaubt** neben dem Recht auf **Widerrufen**.

Ergebnis: Der nächste Aufruf des Agenten wird abgelehnt, auch in einer laufenden Aufgabe.

## Gut zu wissen

- Im Gespräch mit dir erreicht ein Agent, was du erreichst, und tut, worum du bittest. Was die Plattform von selbst begonnen hat, etwa warum eine App gescheitert ist, bleibt bei dieser App, außer du hast ihm ein Recht zu einer anderen gegeben. Nur sein Routinecheck sieht sich alle an ([Den Brief des Agenten lesen](https://get.eigen-platform.com/docs/de/guide/round.md)). Ein Passwort oder einen Schlüssel sieht er nie.
- Von sich aus ändert kein Agent Personen, Gruppen oder wer eine App öffnen darf, installiert keine App und gibt kein Geld aus: Er empfiehlt es, und du entscheidest.
- Ein Agent liest nur, was geteilt wurde ([Wissen mit Team und Agenten teilen](https://get.eigen-platform.com/docs/de/guide/knowledge.md)), und das Web nur, wenn es eingeschaltet ist ([Agenten im Web suchen lassen](https://get.eigen-platform.com/docs/de/guide/web-access.md)).

## Wenn es nicht klappt

- **Pausiert**: Seine Aufgaben warten. Klicke auf **Fortsetzen**.
- Ein Agent nimmt keine Aufgabe an: Unter **Übernimmt** ist nichts angekreuzt. Kreuze etwas an.
- Ein Agent sagt, ein Aufruf sei abgelehnt (403): Das Tool ist ausgeschaltet oder gehört nicht zur App seiner Aufgabe. Er kann dich um das Recht bitten, oder du schaltest das Tool ein.
- Beim Speichern heißt es, dass sich inzwischen etwas geändert hat: Ein anderer Admin war schneller. Öffne den Agenten neu und mach deine Änderung noch einmal.

## Details

- Jede Karte zeigt in den Worten des Agenten, was er tut: woran er gerade arbeitet, ob er dich etwas fragt oder pausiert ist, seine Aufgaben dieser Woche je Tag mit denen, die er nicht fertig bekam, und was er aus deinen Entscheidungen gelernt hat, wenn es etwas zu bestätigen gibt. Auf seiner Seite kommen die Aufgaben jedes Tages dazu, sein Modell, was er übernimmt, seine Tools, seine Anweisungen und wie viele Aufgaben er gleichzeitig bearbeitet.
- **Anderes Modell** nimmt `provider/model` eines Anbieters von der Seite KI oder ein Modell, das die Plattform betreibt (`cell-` und sein Name). Solange ein Agent eines seiner Modelle nutzt, lässt sich ein Anbieter nicht ändern oder entfernen.
- **Anweisungen** haben höchstens 8192 Zeichen und gelten ab der nächsten Aufgabe. **Aufgaben gleichzeitig** geht von 1 bis 20, voreingestellt sind 3.
- Zugriff, Speicher, eine neue Version einer App mit Daten, Entfernen und Wiederherstellen warten immer auf eine Person, egal, was bei ihm steht.
- Was unter **Übernimmt** nicht angekreuzt ist: Eine Aufgabe direkt an den Agenten wird abgelehnt, andere gehen an einen Agenten, der sie annimmt, oder warten. **Werkzeuge** zeigt, wie viele von allen an sind. Ein Update der Plattform lässt aus, was du ausgeschaltet hast. Ein Tool, das es in einer neueren Version nicht mehr gibt, hat keinen Schalter, bleibt aber aus.
- Ein Recht unter **Auf Nachfrage erlaubt** gilt für ein Tool und eine App, unabhängig von den Schaltern unter **Werkzeuge**: Der Agent behält es für diese App auch, wenn du das Tool ausschaltest. Nimm beides weg, um es zu beenden.
- Ops hat jedes Tool, das Agenten nutzen dürfen. Packer liest den Katalog, installiert und liest Dateien und Manifest der Installation, Logs, Ereignisse, Notizen und das Web.
- Kein Agent darf Schlüssel und Budgets für außen erstellen, Reihenfolge und Limits der Modelle ändern oder einen Anbieter entfernen. Wer eine App öffnen darf, kann ein Agent als Teil eines Updates vorschlagen, und das wartet auf dich.
- Ein Agent kann einen Teil seiner Aufgabe an einen anderen geben (`askAgent`): eine untergeordnete Aufgabe mit derselben App und Person und nie mehr Rechten als ein Agent darüber, geprüft bei jedem Aufruf. Es gibt höchstens 3 Ebenen und höchstens 10 untergeordnete je Aufgabe. Sich selbst, einen Agenten darüber, einen pausierten oder einen, der solche Aufgaben nicht annimmt, kann er nicht fragen. Eine Frage daraus geht an den Agenten darüber, solange dessen Aufgabe läuft. Eine Aufgabe zu stoppen, stoppt alle darunter.
- Unter Team führt die Spalte **Agenten** im Organigramm jeden Agenten auf. Sein Konto ist `agent-` und sein Name, etwa `agent-ops`. Agenten melden sich nie auf einer Seite an. Mit dem Konto nennt das Aktivitätsprotokoll den Agenten, der gehandelt hat.
