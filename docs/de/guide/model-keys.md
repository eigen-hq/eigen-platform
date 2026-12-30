> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Andere Programme die Modelle der Plattform nutzen lassen

Erstelle einen Schlüssel, damit ein Editor, ein Skript oder ein anderes Programm außerhalb der Plattform ihre KI-Modelle nutzen kann.

Mit einem Schlüssel für außen nutzt ein Programm außerhalb der Plattform, etwa ein Code-Editor auf einem Laptop, ein Skript oder eine Unternehmenssoftware, dieselben KI-Modelle wie die Agenten. Das Programm hat nur seinen eigenen Schlüssel, den du jederzeit entfernen kannst. Die Schlüssel der Firma beim Anbieter bleiben auf der Plattform.

Bevor du anfängst: Du brauchst die Rolle Admin. Ein Schlüssel öffnet Zugriff von außen, deshalb kann ihn kein Agent erstellen.

## Einen Schlüssel erstellen

1. Öffne KI, `https://console.cloud.example.com/ai`, klicke auf **Schlüssel für ein Programm** und dann auf **Schlüssel erstellen**.
2. Trag unter **Wofür er da ist** einen kurzen, klein geschriebenen Namen ein, etwa `laptop`.
3. Klicke auf **Schlüssel erstellen**.
4. Kopiere sofort den Schlüssel und die Adresse, die dein Programm verlangt, und klicke auf **Ich habe ihn**. Die Console zeigt den Schlüssel nur dieses eine Mal.

Ergebnis: Der Schlüssel steht unter **Schlüssel für außen**.

## In einem Programm nutzen

Gib dem Programm den Schlüssel und die Adresse für die API, die es spricht:

- Die Messages API von Anthropic: `https://models.cloud.example.com`
- Die zu OpenAI kompatible API: `https://models.cloud.example.com/v1`

Als Modell nennt das Programm `default` (das übliche der Plattform), `fast` (das für kurze, einfache Arbeit), das eines Anbieters wie `anthropic/claude-sonnet-5-6`, oder eines, das die Plattform selbst betreibt, als `cell-` und sein Name (siehe [Offene Modelle auf der Plattform betreiben](https://get.eigen-platform.com/docs/de/guide/cell-models.md)).

## Gut zu wissen

- Ein Schlüssel gibt das Geld der Firma aus: Seine Aufrufe laufen über deren Schlüssel beim Anbieter. Gib ihm unter **Wer wie viel ausgeben darf** einen Betrag im Monat (siehe [Budgets für KI festlegen](https://get.eigen-platform.com/docs/de/guide/budget.md)) und unter **Wie die Modelle gefragt werden** ein Limit für **Tokens pro Stunde** (siehe [Die KI-Modelle auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)).
- Ein Schlüssel ruft nur Modelle auf. Er erreicht weder die Console noch die API, Apps oder Daten, sieht keine Preise und ändert keine Einstellungen.
- Seine Ausgaben in diesem Monat zeigt das Bild auf der Seite KI als `laptop key`, seine Tokens **Wer die Modelle nutzt** und sein Budget **Wer wie viel ausgeben darf**.
- Um einen zu entfernen, klicke bei ihm auf **Entfernen** und noch einmal auf **Entfernen**. Das Gateway weist ihn innerhalb weniger Sekunden ab, und sein Budget verschwindet mit ihm. Ist ein Schlüssel vielleicht in falsche Hände geraten, entferne ihn sofort und erstelle einen neuen mit einem anderen Namen.

## Wenn es nicht klappt

- Das Programm bekommt `401`: Der Schlüssel stimmt nicht, wurde entfernt oder hat sein Budget erreicht. In seiner Zeile steht dann „Budget aufgebraucht“.
- „too many requests“: Der Schlüssel hat seine **Tokens pro Stunde** verbraucht. In der nächsten Stunde geht es weiter.
- Beim Erstellen heißt es, dass es den Schlüssel schon gibt: Der Name ist vergeben. Wähle einen anderen, oder entferne zuerst den alten.
- Du hast den Schlüssel verloren: Die Plattform behält nur einen Fingerabdruck davon und kann ihn nicht mehr zeigen. Entferne ihn und erstelle einen neuen.

## Details

- **Wofür er da ist**: Buchstaben, Ziffern und Bindestriche, mit einem Buchstaben am Anfang, höchstens 40 Zeichen. Im Verbrauch der Tokens und bei den Budgets steht der Name als `laptop key`.
- Die Plattform behält nur einen Hash des Schlüssels.
- Das Gateway antwortet über HTTPS. Die meisten Programme schicken den Schlüssel als Bearer-Token (`Authorization: Bearer <key>`), ein Programm für Anthropic nimmt ihn als Auth-Token. Ein Aufruf ohne gültigen Schlüssel bekommt `401`.
- **Tokens pro Stunde** gilt für jeden Schlüssel einzeln, ohne die Angabe gibt es kein Limit. Eine Anfrage, die den Rest verbraucht, wird fertig, die nächsten bekommen „too many requests“, bis die Stunde um ist.
- Ein Schlüssel am Budget wird bis zum nächsten Monat (in der Zeitzone der Plattform) oder einem höheren Budget abgewiesen. Er kann es um etwa eine Minute überziehen, weil die Plattform das Gateway einmal in der Minute abliest. Seine Ausgaben zählen auch zum Budget für alles, und ist das aufgebraucht, wird jeder Schlüssel abgewiesen.
- **Wer die Modelle nutzt** zeigt die Tokens eines Schlüssels über die letzten 30 Tage, aufgeklappt seine Modelle und Aufrufe, seit das Gateway zuletzt startete.
