> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Festlegen, welche Modelle eine App nutzt

Sieh, welche KI-Modelle eine App nutzt und was sie verbraucht hat, wechsle eines, ohne die App anzufassen, und erfahre, wohin ihr Diktat geht.

Eine App mit KI ruft Modelle der Plattform mit einem eigenen Schlüssel auf. Es können mehrere sein: ein starkes für schwierige Arbeit, ein schnelles und günstiges für Kleines wie einen Titel oder das Sortieren von Mails. Jedes hat in der App einen Namen, etwa `default` oder `fast`, und du entscheidest, welches Modell darauf antwortet.

Bevor du anfängst: Um ein Modell zu wechseln, brauchst du die Rolle Admin. Welche Modelle eine App nutzt, sehen alle, die sie öffnen dürfen.

## Sehen, was eine App nutzt

1. Öffne unter Apps, `https://console.cloud.example.com/apps`, die App.
2. Unter **KI** hat jeder Name, den die App aufruft, eine Zeile: wer darauf antwortet, mit dem Logo des Herstellers, und wie viele Aufrufe es gab, seit das Modell-Gateway zuletzt startete. Das genaue Modell und seine Tokens stehen unter **Technische Details**.
3. **Diktieren und Vorlesen** steht da, wenn die App das Sprachmodell und die Stimme der Plattform nutzt: wie viele Aufnahmen aufgeschrieben und wie viele Texte vorgelesen wurden.

Ergebnis: Du siehst auf einen Blick, was die App an KI kostet und wohin ihre Anfragen gehen.

Die Tokens der App je Tag über die letzten 30 Tage, und ob sie plötzlich mehr als sonst verbraucht, lesen Assistenten und Agenten mit `getModelsTokens` ([Budgets für KI festlegen](https://get.eigen-platform.com/docs/de/guide/budget.md)).

## Ein Modell wechseln

1. Klicke auf der Seite der App unter **So ist sie eingerichtet** auf **KI** und dann neben dem Namen auf **Modell ändern**.
2. Wähle das Modell: das übliche der Plattform, ihr schnelles für kurze, einfache Arbeit, das eigene eines Anbieters, eines, das die Plattform selbst betreibt, oder **Anderes Modell eines Anbieters**, das du als Anbieter und Modell eintippst, etwa `anthropic/claude-haiku-4-5`.
3. Klicke auf **Wechseln**.

Ergebnis: Das ist eine Änderung der App, die wie jede andere auf eine Genehmigung warten kann. Läuft sie, geht die nächste Anfrage der App an das neue Modell. Die App schickt weiter denselben Namen und startet deshalb nicht neu.

## Jede Frage und Antwort sehen

Läuft Langfuse auf der Plattform, kann ein Admin sich dort jede Frage an die KI der App mit ihrer Antwort zeigen lassen: Klicke auf der Seite der App auf **KI** und dann auf **Anzeigen** ([Antworten der KI ansehen und bewerten](https://get.eigen-platform.com/docs/de/guide/ai-quality.md)).

## Gut zu wissen

- Der erste Name antwortet auch auf jeden, den die App nicht angegeben hat. Software mit einem eigenen Modellnamen funktioniert also trotzdem.
- Auf der Seite KI, `https://console.cloud.example.com/ai`, zeigt das Bild, welches Modell jedem Agenten, jeder App und jedem Schlüssel antwortet und was sie diesen Monat ausgegeben haben. **Alle anzeigen ›** unter **Wer die KI nutzt** führt ihre Tokens auf, mit den Modellen einen Klick tiefer.
- Diktieren und Vorlesen laufen auf der Plattform: Aufnahmen und Texte erreichen keinen Anbieter, außer ein Admin hat dafür einen gewählt ([Die KI-Modelle auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)). Das Sprachmodell erkennt die Sprache selbst, die Stimme liest Deutsch und Englisch.
- Das Budget einer App gilt für alle ihre Modelle (siehe [Budgets für KI festlegen](https://get.eigen-platform.com/docs/de/guide/budget.md)). Sprachmodell und Stimme der Plattform kosten nichts, die eines Anbieters zählen zum Budget. Eine App darf sie 600-mal in der Stunde nutzen, damit eine in einer Schleife sie nicht für alle belegt. Danach wartet sie auf die nächste Stunde.

## Wenn es nicht klappt

- Die KI der App scheitert nach einem Wechsel: Das gewählte Modell gibt es bei diesem Anbieter vielleicht nicht. Wechsle zurück, oder prüfe dort seinen Namen.
- Die KI der App hört mit „unauthorized“ auf: Sie hat ihr Budget erreicht (siehe [Budgets für KI festlegen](https://get.eigen-platform.com/docs/de/guide/budget.md)).
- **Modell ändern** fehlt: Eine Änderung ihrer Modelle ist schon unterwegs. Öffne sie unter Änderungen, oder warte, bis sie durch ist.
- Beim Verbrauch steht „Keine Aufrufe, seit das Gateway läuft“: Es zählt ab seinem letzten Start, und jede Änderung an einem Anbieter startet es neu.

## Details

- Die App gibt ihre Modelle im Manifest unter `needs.models` an, jedes mit eigenem Namen und, wenn der Hersteller eines vorschlägt, einem Modell. `needs.speech` ergänzt Sprachmodell und Stimme. Beide teilen sich einen Schlüssel.
- Das Gateway kennt jeden Namen als `<app>/<name>`. Eine Vorlage gibt der App diesen Namen, zwei Apps können also beide ein `fast` haben, auf das ein anderes Modell antwortet.
- Der Verbrauch zählt je Modell, das geantwortet hat, zwei Namen auf demselben Modell zählen also zusammen.
- Agenten lesen eine App (`getApp`) und können den Wechsel als Änderung der App vorschlagen. Du genehmigst ihn.
