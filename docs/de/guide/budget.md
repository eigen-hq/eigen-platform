> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Budgets für KI festlegen

Begrenze, was KI im Monat kostet: ein Budget für alles und, wenn du willst, darunter eines für einen Agenten, eine Abteilung, eine App, die eigenen Apps einer Person, einen Schlüssel für außen oder die Suche im Wissen.

Anbieter berechnen jedes Token, das ein Agent, eine App oder ein Programm von außen verbraucht. Ein Budget begrenzt alles zusammen je Kalendermonat, damit dich keine Rechnung überrascht. Der erste Anbieter, den du verbindest, bringt eines mit: 50 $ im Monat, wenn du neben dem Schlüssel nichts anderes einträgst. Ein Modell auf einem eigenen Server ist kostenlos und bringt keines mit. Ohne Budget begrenzt nichts die Kosten. Limits für einen einzelnen Agenten, eine App oder eine Person sind freiwillig und liegen darunter.

Bevor du anfängst: Du brauchst die Rolle Admin. Agenten können keine Budgets festlegen. Sie lesen, was je Tag ausgegeben wurde, und den Betrag für alles, die anderen nicht.

## Das Budget für alles festlegen

1. Öffne KI, `https://console.cloud.example.com/ai`.
2. Klicke unter **Wie viel es kosten darf** auf + oder −, bis der Betrag stimmt. Unter der kleinsten Stufe steht **Kein Limit**.
3. Klicke auf **Übernehmen**, oder auf **Verwerfen**, um es zu lassen, wie es war.

Ergebnis: Die Linie im Bild rückt auf den neuen Betrag, und die Seite sagt, ob der Monat hineinpasst. Er gilt für die Agenten, die Apps, die eigenen Apps und Assistenten von Personen, Schlüssel für außen und die Suche im Wissen zusammen.

## Einzelnen ein eigenes Limit geben

1. Öffne KI, `https://console.cloud.example.com/ai`, und klicke unter **Wie viel es kosten darf** auf **Einzelne Limits ›**.
2. Trag einen Betrag für **Die gesamte KI** ein, oder lass ihn leer für kein Limit.
3. Trag einen Betrag für **Eigene Apps, pro Person** ein, damit die Apps, die jemand für sich selbst baut, KI-Modelle nutzen dürfen: ein Betrag für alle, gezählt je Person über alle ihre eigenen Apps. Ab dem ersten Anbieter sind es 5. Ist er leer, sind die Modelle für diese Apps gesperrt.
4. Klicke auf **Agenten**, **Abteilungen**, **Apps** oder **Schlüssel für außen** und trag bei allen, die ein eigenes Budget brauchen, einen Betrag ein, und bei **Suche im Wissen**, wenn ein Anbieter dafür die Texte liest. Tippe ihn ein, oder klicke auf + und −. Die anderen lass leer.
5. Öffne **Was ein Modell kostet**, um die **Währung** zu wählen, etwa Euro, und zu sehen, was jedes Modell für eine Million gelesene und eine Million geschriebene Tokens nimmt. Die Modelle, die die Plattform kennt, füllt sie selbst aus, du musst also nichts eintragen. Steht dort „geschätzt“, kannst du den Preis von der Seite deines Anbieters eintragen.
6. Klicke auf **Speichern**.

Ergebnis: **Wer wie viel ausgeben darf** zeigt neben jedem Betrag als Balken, was in diesem Monat ausgegeben wurde.

## Was passiert, wenn das Budget erreicht ist

- Das Budget für alles: Alles mit KI pausiert, also alles, was hier folgt. Apps laufen weiter und antworten ohne KI, Backups und Updates hören nie auf.
- Ein Agent an seinem Budget oder an dem für alles: Woran er arbeitet und was ihn jetzt jemand fragt, wartet, und das Gespräch sagt es. Erhöht ein Admin das Budget, macht er sofort dort weiter, sonst am Ersten des nächsten Monats. Nichts, was inzwischen gefragt wurde, geht verloren.
- Eine Abteilung an ihrem Budget: Nur Aufgaben ihrer Personen warten. Die der anderen gehen weiter.
- Die Seite Start fragt die Admins einmal je aufgebrauchtem Budget, sobald etwas darauf wartet: wer wartet, und **Auf … erhöhen**, mit einem Betrag, der beim bisherigen Tempo bis zum Monatsende reicht und ein Zehntel übrig lässt. Ein Klick genügt. Derselbe Knopf steht in einem wartenden Gespräch.
- Eine App oder ein Schlüssel für außen am Budget: Sie werden innerhalb von etwa einer Minute abgewiesen, und in der Zeile steht, dass das Budget aufgebraucht ist.
- Die eigenen Apps einer Person am Limit: Alle werden innerhalb von etwa einer Minute abgewiesen, und die Zeile der Person sagt es. Eine App zu entfernen, macht nichts frei: Was im Monat ausgegeben wurde, bleibt bei der Person.
- Die Suche im Wissen am Budget: Sie fragt den Anbieter nichts mehr und findet Einträge bis zum nächsten Monat oder einem höheren Budget über ihre Wörter.
- Bei 80 Prozent eines Budgets bekommen die Admins eine Mail, „Ein KI-Budget ist fast aufgebraucht“, und seine Zeile sagt „fast am Limit“. Ist es aufgebraucht, kommt noch eine, „Ein KI-Budget ist aufgebraucht“.
- Modelle, die die Plattform selbst betreibt, kosten nichts und antworten auch am Limit.

## Die Ausgaben je Tag sehen

Die Seite KI zeichnet diesen Monat Tag für Tag: was alle KI gekostet hat, blass dahinter den letzten Monat mit Namen und Betrag, das Budget als Linie quer darüber, und wo der Monat beim Tempo seiner vollen Tage endet (ab dem vierten Tag). Das Bild oben zeigt, wohin das Geld dieses Monats ging: links, wer gefragt hat, rechts das Modell, das geantwortet hat, jeweils mit den Kosten, dazwischen ein Strom aus Lichtern, so breit wie das Geld. Ein Modell auf deiner Plattform kostet nichts und hat keinen Strom, bei einem mit unbekanntem Preis steht „geschätzt“. Unter **Wer die KI nutzt** nennt die Seite, wer viel mehr als an einem üblichen Tag verbraucht hat, und bietet an, den Grund zu finden. Für Assistenten und Skripte und für die Agenten:

- `getModelsSpend` nennt für jeden Tag dieses und des ganzen letzten Monats, was die Plattform für KI ausgegeben hat: `all` für alles (Agenten, Apps, Schlüssel für außen, die eigenen Apps und Assistenten von Personen, die Suche im Wissen) und `agents` für den Teil der Agenten, mit dem Budget für alles als `monthly`. Tage sind die der Plattform in ihrer Zeitzone, wie beim Monat des Budgets, heute zählt bis jetzt. Die `all` dieses Monats ergeben zusammen, was **Wer wie viel ausgeben darf** für die gesamte KI zeigt.
- `getModelsSpend` nennt auch `models`: diesen Monat je Konto und Modell, mit Kosten und Tokens, für „Welches Modell kostet am meisten?“. Ein Agent, der an einer App arbeitet, liest dort nur deren Werte.
- `getModelsTokens` nennt die Tokens jedes Agenten, jeder App und jedes Schlüssels je Tag über die letzten 30 Tage, und die letzten 24 Stunden im Vergleich zu einem üblichen Tag: `growth` 3 heißt dreimal so viel wie sonst. Ein üblicher Tag unter 1000 Tokens ist zu wenig zum Vergleichen und hat kein `growth`. Was am meisten gewachsen ist, steht zuerst, „Welche App nutzt plötzlich mehr KI?“ ist also die erste Zeile. Frag Ops „Was ist gewachsen?“, dann antwortet es mit diesen Zahlen.

Die Ausgaben sind, was die Tokens zu den jetzigen Preisen kosten, wie beim Budget. Die API rechnet nichts voraus: nur, was verbraucht wurde. Die Funken bis zum Monatsende auf der Seite KI stammen von der Console, aus dem Tempo der bisherigen vollen Tage.

## Gut zu wissen

- Ein Monat geht von Mitternacht am Ersten bis zum Ende des letzten Tages in der Zeitzone der Plattform. Woher sie kommt und wie du sie änderst, steht in [Apps aktuell halten](https://get.eigen-platform.com/docs/de/guide/updates.md). In dieser Zone laufen Monate und Tage der KI. Ein Budget, das du mitten im Monat speicherst, zählt mit, was schon ausgegeben ist.
- Die eigenen Beträge der Agenten zusammen dürfen nicht höher sein als der für alles. Die anderen Limits schon: Es gilt, was zuerst aufgebraucht ist.
- Das Budget einer Abteilung zählt die Aufgaben ihrer Personen und die ihrer Teams. Eine Person in zwei Abteilungen zählt bei beiden.
- Was eine App, ein Schlüssel, ein Assistent oder die Suche im Wissen ausgibt, zählt auch zum Budget für alles. Die Suche kostet nur etwas, wenn ein Anbieter die Texte liest (siehe [Wissen mit Team und Agenten teilen](https://get.eigen-platform.com/docs/de/guide/knowledge.md)).
- Der Schlüssel, mit dem du einen Anbieter verbindest, reicht: Jede Antwort sagt, wie viele Tokens sie verbraucht hat, und die Plattform zählt sie zum Preis des Anbieters für jede Art: gelesen, aus dem Zwischenspeicher des Anbieters gelesen, dort abgelegt und geschrieben. Das kommt der Rechnung nahe, und die gilt. Was du mit demselben Konto außerhalb der Plattform verbrauchst, steht nur auf der Rechnung.

## Wenn es nicht klappt

- Die Seite KI sagt, sie weiß nicht, was ein Modell kostet: Es fehlt in der Preisliste, sein Verbrauch zählt also mit einem eher hohen geschätzten Preis, und ein Budget kann zu früh aufgebraucht sein. Alles läuft weiter. Klicke auf der Seite KI auf **Preis eintragen** und gib an, was auf der Seite deines Anbieters steht. Der bisherige Monat wird mit diesem Preis neu gezählt.
- Ein eigener Server (unter einer Adresse in deinem Netz) zählt als kostenlos. Gibt er die Fragen an einen bezahlten Anbieter weiter? Dann trag dessen Preis ein.
- **Das Budget ist aufgebraucht**: Das Budget für alles ist ausgegeben, und alles mit KI wartet bis zum nächsten Monat oder einem höheren Budget. Erhöhe es mit dem Knopf auf der Seite Start oder KI, oder warte auf den nächsten Monat. Deine Apps, Backups und Updates laufen in jedem Fall weiter.
- Es kam keine Mail zur Warnung: Die Plattform hat keinen Mailserver oder der Admin keine Adresse (siehe [Den Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md)). Dann siehst du es nur in der Console.

## Details

- Ein Budget haben können: alle KI zusammen; ein Agent, etwa Ops; eine Abteilung, also die Mitglieder der Gruppe dieser Art und ihrer Teams; eine App, deren Manifest `needs.models` enthält, für ihre eigenen Aufrufe; die eigenen Apps einer Person zusammen; ein Schlüssel für außen (siehe [Andere Programme die Modelle der Plattform nutzen lassen](https://get.eigen-platform.com/docs/de/guide/model-keys.md)); die Suche im Wissen. Jeder Betrag ist größer als 0, und nur vorhandene Abteilungen, Apps und Schlüssel können einen haben.
- Eine Aufgabe kann um einen Modellaufruf über das Limit gehen. Eine App oder ein Schlüssel am Budget bekommt bis zum nächsten Monat oder einem höheren Budget `401`.
- Woher ein Preis kommt: aus dem, was ein Admin eingetragen hat, sonst aus der Preisliste des Release für die Modelle der üblichen Anbieter. Ein eigener Server ist kostenlos, eine Version, die neuer ist als die Liste, zählt wie die davor, und ein unbekanntes Modell mit einem Preis, der höher ist als der von neun aus zehn Modellen. `getModelsBudget` nennt solche Modelle als `unpriced`, und `guess` ist der Preis, mit dem sie zählen.
- In einer anderen Währung als US-Dollar wird ein Preis aus der Liste zum Referenzkurs der Europäischen Zentralbank vom Stand des Release umgerechnet, und ein Zehntel kommt dazu, damit das Budget auch bei steigendem Dollar reicht. Wechselst du die Währung, werden die anderen Budgets umgerechnet.
- Ein Modell mit einem Datum im Namen, etwa `gpt-5-2025-08-07`, bekommt den Preis des Namens ohne Datum (`gpt-5`), wenn es keinen eigenen hat. Mit **Anderes Modell** unter **Was ein Modell kostet** gibst du einem Modell einen Preis, bevor die Plattform es nutzt.
- Agenten melden ihre Tokens nach jedem Aufruf, Apps und Schlüssel zählt die Plattform einmal in der Minute am Gateway. Ein Budget kann also um etwa einen Aufruf oder eine Minute überschritten werden.
- Nicht gezählt werden: die Tokens eines gescheiterten Aufrufs, die einer Aufgabe, die ohne weitere Meldung endet, und die von Apps und Schlüsseln, während die API ausgefallen war.
- Die Mail zur Warnung geht einmal je Budget und Monat an jeden Admin mit einer Adresse, über den Mailserver der Plattform, und nennt jedes Budget, das fast oder ganz aufgebraucht ist, mit den Ausgaben. Mit einem neuen Monat beginnen die Warnungen neu, und ein erhöhtes Budget, das wieder aufgebraucht ist, wird noch einmal gemeldet.
- Das Limit **Tokens pro Stunde** unter **Wie die Modelle gefragt werden** zählt Tokens, kein Geld (siehe [Die KI-Modelle auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)).
