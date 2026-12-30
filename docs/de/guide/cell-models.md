> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Offene Modelle auf der Plattform betreiben

Lass die Plattform ein offenes KI-Modell auf ihren eigenen Servern betreiben, damit nichts, was du es fragst, sie verlässt.

Ein offenes Modell ist ein KI-Modell, dessen Datei jeder kostenlos herunterladen kann, etwa Gemma oder Qwen. Die Plattform kann eines auf ihren eigenen Servern betreiben: Nichts, was du es fragst, verlässt sie, es braucht keinen Schlüssel und kostet nichts vom Budget. Es weiß weniger als das Modell eines Anbieters und antwortet langsamer, passt also für private Daten, einfache Fragen und Apps, die ein eigenes Modell brauchen. Auch die Agenten der Plattform arbeiten damit, brauchen ohne Grafikkarte aber Minuten für eine Antwort und liegen mit einem kleinen Modell öfter falsch. Sollen sie für dich reparieren und einrichten, ist ein Anbieter die bessere Wahl.

## Ein offenes Modell alles beantworten lassen

1. Öffne KI, `https://console.cloud.example.com/ai`, klicke unter **Modelle nach Aufgabe** auf **Ändern ›** und dann auf **Anbieter hinzufügen**. Die Ersteinrichtung stellt dieselbe Frage.
2. Klicke unter **Woher kommen die Antworten?** auf **Deine eigene Plattform**.
3. Nimm das Modell mit **Empfohlen**: das beste, für das deine Server gerade Platz haben. Bei jedem steht, wofür es gut ist, wie viel Arbeitsspeicher es braucht und ob es passt.
4. Klicke auf **Speichern**.

Ergebnis: Die Plattform lädt das Modell einmal herunter und startet es, das dauert ein paar Minuten. Agenten und Apps warten, bis es antwortet. Gibt es auch einen anderen Anbieter, sagt die Reihenfolge unter **Modelle nach Aufgabe**, wer zuerst antwortet.

## Eines neben deinem Anbieter betreiben

Klicke auf der Seite KI neben **Was nie nach außen geht** auf **Deine Modelle ›**. Betreibt die Plattform noch keines, führt auch **Eigenes Modell starten ›** dorthin.

1. Klicke auf **Modell hinzufügen** und wähle eines.
2. Für ein Modell, das nicht in der Liste steht, klicke auf **Anderes Modell per Link** und füge die Adresse seiner Seite bei Hugging Face ein, oder die einer GGUF-Datei von woanders. Die Plattform findet die Datei, die auf deinen Servern läuft, und berechnet den Arbeitsspeicher.
3. Klicke auf **Hinzufügen**.

Ergebnis: In der Zeile des Modells steht **Startet** und dann **Antwortet**. Apps und Agenten fragen es über seinen Namen mit `cell-` davor, etwa `cell-gemma-4-e4b`. Mit **Für alles verwenden** antwortet es jedem Agenten und jeder App, die kein anderes nennen.

## Gut zu wissen

- Ein Admin lässt einen Agenten auf dessen Seite unter Agenten mit dem Modell arbeiten (siehe [Festlegen, was die Agenten dürfen](https://get.eigen-platform.com/docs/de/guide/crew.md)), und eine einzelne Aufgabe kann es im Fragefeld wählen. Ein Programm von außen erreicht es mit einem Schlüssel (siehe [Andere Programme die Modelle der Plattform nutzen lassen](https://get.eigen-platform.com/docs/de/guide/model-keys.md)).
- **Ändern** bei einem Modell ändert Arbeitsspeicher, Kopien und Datei. Jede Kopie beantwortet eine Anfrage nach der anderen, mehr Kopien also mehr gleichzeitig, und **Wo gerade Platz für eine Kopie ist** zeigt, wie viele passen. `0` Kopien hält es an und lässt es in der Liste. **Modell entfernen** im selben Formular löscht es mit seiner Datei. Was es noch mit Namen anspricht, scheitert, bis es ein anderes nennt. Das Modell, das alles beantwortet, kann erst weg, wenn es ein anderes tut.
- Ein Modell mit **Findet deine Dokumente** ist das kleine, mit dem die Suche nach der Bedeutung findet. Es beantwortet keine Fragen, und **Wissen** auf seiner Karte führt dorthin, wo du es änderst (siehe [Wissen mit Team und Agenten teilen](https://get.eigen-platform.com/docs/de/guide/knowledge.md)).
- Spracheingabe (das Mikrofon im Fragefeld) und **Vorlesen** laufen mit kleinen Modellen auf der Plattform, außer du hast dafür einen Anbieter gewählt ([Die KI-Modelle auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)). Sie sind aus, bis du sie auf der Seite Server einschaltest oder in der Ersteinrichtung wählst, oder eine App sie braucht. Dann laufen sie, solange ein Server Platz dafür hat ([Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md)).

Tipp: Bitte die Agenten „Betreib ein offenes Modell auf der Plattform“. Der Agent schlägt es vor und zeigt, **Wo gerade Platz für eine Kopie ist**, und du klickst auf **Ja, mach das**.

## Wenn es nicht klappt

- Agenten warten, nachdem du ein offenes Modell eingeschaltet hast: Es lädt noch. Warte.
- **Gerade kein Platz** neben einem Modell: Nimm ein kleineres, oder klicke auf **Server hinzufügen** (siehe [Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md)). Aus Mangel an Hardware wird nichts abgelehnt: Ein trotzdem hinzugefügtes Modell wartet, seine Zeile sagt, was fehlt, und es startet von selbst, sobald Platz ist.
- **Abgebrochen**: Die Zeile sagt den Grund, etwa zu wenig Arbeitsspeicher, ein Link ins Leere oder ein Modell, das neuer ist, als die Plattform betreiben kann, und was hilft.
- Ein Link wird nicht gefunden: Er muss zur Seite eines einzelnen Modells führen, die ohne Konto offen ist. Gibt es keine Datei, die auf deinen Servern läuft, such dasselbe Modell mit GGUF im Namen.
- Eine Aufgabe mit Bildern oder PDFs scheitert mit einem offenen Modell: Es kann sie nicht sehen. Hat die Plattform einen anderen Anbieter, wähle im Fragefeld für diese Aufgabe dessen Modell.
- Eine App oder ein Agent scheitert an einem `cell-`-Modell: Es läuft nirgends, und auf einen Anbieter von außen wird nie ausgewichen. Nenn ein anderes, oder starte es unter **Deine eigenen Modelle**.
- Das Mikrofon fehlt: Der Browser kann nicht aufnehmen.
- Das Mikrofon sagt, die Spracheingabe sei aus: Noch hat niemand darum gebeten, oder ein Admin hat sie ausgeschaltet. Ein Admin klickt direkt dort auf **Einschalten** oder auf der Seite Server auf **Einschalten**, alle anderen fragen einen Admin.
- Das Mikrofon sagt, die Spracheingabe warte auf Arbeitsspeicher: Kein Server hat Platz, also wartet sie, statt ihn einer App wegzunehmen. Sie startet von selbst, sobald welcher frei ist. Auf der Seite Server steht, wie viel sie braucht, und dort kannst du sie trotzdem einschalten oder darauf verzichten ([Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md)). Tippe deine Frage solange. Für **Vorlesen** gilt dasselbe.
- **Vorlesen** braucht einen Moment, oder die Stimme antwortet nicht: Beim ersten Mal nach einem Neustart lädt sie die Stimmen neu, und das braucht das Internet. Die Seite der Aufgabe zeigt den Fehler.

## Details

- Die Liste, das beste zuerst: Gemma 4 26B (16 GB Arbeitsspeicher, 14 GB zum Herunterladen), Gemma 4 E4B (6 und 5 GB), Qwen 3.5 4B (5 und 3 GB), Gemma 4 E2B (4 und 3 GB) und Qwen 3.5 2B (3 und 1 GB), alle unter Apache-2.0. Jedes wurde auf vier Prozessorkernen ohne Grafikkarte ausprobiert, auf Deutsch und mit einem Tool. Dort schrieben sie etwa 4 bis 18 Wörter in der Sekunde. Die Agenten lesen vor der ersten Antwort etwa 12.000 Tokens, das dauert eine halbe Minute bis mehrere Minuten. Danach geht es im selben Gespräch schneller.
- Sie laufen mit llama.cpp auf den Prozessoren, mit Platz für etwa 32.000 Tokens gleichzeitig, und antworten, ohne vorher für sich nachzudenken. Grafikkarten werden noch nicht genutzt.
- Ein Modell, das nicht in der Liste steht, läuft unerprobt: Die Plattform nimmt seine Datei mit etwa 4 Bit, bleibt bei der heutigen Version und rechnet als Arbeitsspeicher mit der Datei, einem Viertel mehr und 1 GB dazu. **Arbeitsspeicher pro Kopie** unter **Ändern** korrigiert das. Eine Adresse hat höchstens 2048 Zeichen, ein Name höchstens 40 Kleinbuchstaben, Ziffern und Bindestriche. Größen gehen so, wie du sie schreibst (8 GB, 512 MB), oder wie bei Kubernetes (8Gi), ein GB ist hier ein GiB.
- **Arbeitsspeicher für weitere** zeigt jeden Server als Balken: was die Software darauf verlangt, gemessen an dem, was er bietet, und „nimmt keine neuen Kopien“ bei einem, der nicht bereit oder pausiert ist. Es zählt, was ein Server bietet, abzüglich dessen, was die Software darauf verlangt, nicht der gerade belegte Arbeitsspeicher. Die Plattform liest es etwa alle 30 Sekunden.
- Bevor **Modell entfernen** löscht, nennt das Formular, wer das Modell nutzt. **Entfernen** bestätigt, **Behalten** bricht ab.
- Eine App verlangt ein Modell in ihrem Manifest unter `needs.models` als `cell-<name>`, mit einem eigenen Schlüssel fürs Gateway, und ihre Aufrufe zählen unter ihrem Namen. Das Modell eines Anbieters darf keinen Namen mit `cell-` haben.
- Agenten und dein eigener Assistent sehen die Liste mit `listOpenModels` (mit `link` jedes andere Modell), prüfen `listCellModels` und `getModelRoom` und schlagen dann `setCellModel` vor, oder `setModels` für das, das alles beantwortet. Ein Modell entfernst du selbst, in der Console.
- Spracheingabe: Der Browser nimmt bis zu fünf Minuten auf. Die Wörter erscheinen, während du sprichst, und du bearbeitest sie vor dem Senden. NVIDIA Parakeet schreibt sie auf und erkennt die Sprache selbst (25 europäische Sprachen). Die Aufnahme wird nicht aufbewahrt, eine über 25 MB abgelehnt. Das Modell belegt etwa 1 GB Arbeitsspeicher, bei einer langen Aufnahme mehr. Auf einem einzelnen Server mit 8 GB findet es keinen Platz und wartet.
- **Vorlesen**: bei einer fertigen Aufgabe, für Admins, bis zu 5000 Zeichen, mit einer deutschen Stimme für deutschen Text und einer englischen für alles andere. Der Text wird nicht aufbewahrt. Die Stimmen lädt die Plattform beim ersten Mal und nach jedem Neustart des Dienstes aus dem Internet.
