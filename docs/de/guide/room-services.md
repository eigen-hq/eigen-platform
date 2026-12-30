> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Was nur läuft, solange Platz ist

Prüfung auf Schadsoftware, Spracheingabe und Vorlesen: wann sie laufen, und wie du sie ein- oder ausschaltest.

Deine Apps bekommen den Arbeitsspeicher zuerst. Drei Dienste der Plattform laufen nur, wo dafür etwas übrig ist: **Prüfung auf Schadsoftware** (Dateien und Mails), **Spracheingabe** (das Mikrofon im Fragefeld) und **Vorlesen** (meine Antworten, gesprochen). Eine neue Plattform startet ohne sie: Die Prüfung kommt mit dem ersten Postfach oder der ersten App, die ihre Dateien prüfen lässt, die anderen beiden, sobald du sie in der Ersteinrichtung wählst, auf **Einschalten** klickst oder eine App installierst, die sie braucht. Auf einem kleinen Server warten dann manche davon. Das ist kein Fehler, alles andere funktioniert.

## Ein- und ausschalten

1. Öffne Server und klicke auf **Läuft, solange Platz ist**. Bei jedem der drei steht, ob er läuft, wartet oder aus ist, und worauf du solange verzichtest.
2. Ein wartender startet von selbst, sobald ein Server Platz hat und dabei ein Fünftel seines Arbeitsspeichers frei bleibt: wenn du einen Server hinzufügst oder eine App entfernst, die niemand braucht.
3. Willst du ihn sofort, klicke auf **Trotzdem einschalten**, lies, was es für deine Apps heißt, und klicke noch einmal auf **Trotzdem einschalten**. Das steht nur da, wo ein Server überhaupt so viel Arbeitsspeicher hat.
4. Um darauf zu verzichten, klicke auf **Ausschalten** (oder auf **Ohne weitermachen**, solange er wartet). **Einschalten** holt ihn zurück.

Ergebnis: Nach ein bis zwei Minuten sagt die Zeile, wie es steht. Was du gewählt hast, bleibt, auch nach einem Update: Nur du änderst es. Was du nicht gewählt hast, entscheidet die Plattform: Brauchen die Apps auf einem Server den Platz, halten Spracheingabe und Vorlesen an und warten wieder.

## Gut zu wissen

- Wird der Arbeitsspeicher knapp, geht die Prüfung auf Schadsoftware der Spracheingabe vor und die Spracheingabe dem Vorlesen. Auf einem einzelnen Server mit 8 GB findet vielleicht keiner der drei Platz, ab 16 GB laufen alle drei neben einer Handvoll Apps.
- Die Plattform betreibt nur, was genutzt wird. Auch ihr Mailserver, ihr Dateispeicher für Apps und ihr Server für Anrufe starten mit der ersten App oder Person, die sie braucht, und halten wieder an, wenn es niemand mehr tut.
- Backups, Wiederherstellungen und Updates warten nie auf Arbeitsspeicher: Für die eigene Arbeit der Plattform reicht es auch auf einem vollen Server.
- Agenten und die Assistenten von Personen lesen das mit `listExtras`. Festlegen tut es ein Admin (`setExtra`, die Prüfung auf Schadsoftware mit `setMalwareScanner`).
