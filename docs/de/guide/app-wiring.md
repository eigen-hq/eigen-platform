> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Sehen, was eine App nutzt

Finde heraus, welche Apps, Agenten und Assistenten eine App nutzen, was sie selbst nutzt, und was nicht mehr geht, wenn sie weg ist.

Apps hängen voneinander ab: Eine Auswertung liest die Datenbank des Shops, ein Formular schickt Eingaben an ein Wiki, Assistenten rufen die Tools einer App auf. Bevor du eine App oder eine geteilte Datenbank entfernst, oder wenn eine langsam ist, willst du wissen, was mit ihr spricht.

Bevor du anfängst: Du brauchst die Rolle Admin.

## Sehen, was eine App nutzt

1. Öffne Apps, `https://console.cloud.example.com/apps`, und dort die App.
2. **So ist sie aufgebaut** zeichnet die App, wie sie ist: wer sie nutzt, der Server, auf dem sie läuft, ihre Dateien und ihre Datenbank, womit sie arbeitet und welche Wege nach außen führen. Bewegt sich eine Linie, läuft die App. Klicke auf **Alles, womit sie arbeitet**, am Handy danach auf **Verbindungen**. Der Abschnitt **Was ohne** die App **nicht geht** führt auf, was sie braucht: andere Apps, die sie aufrufen, ihre Tools für Personen nutzen oder ihre Datenbank teilen, Agenten, die in ihr arbeiten, und Personen, deren Assistent ihre Tools aufruft. Darunter steht, was die App selbst nutzt: eine geteilte Datenbank, ein Modell, die Plattform.
3. Jede Zeile sagt, wie viel in den letzten 7 Tagen, etwa Aufrufe, Tool-Aufrufe oder Arbeitsminuten der Datenbank. **vorgesehen** heißt, dass die Einstellungen der App oder des Agenten es nennen. Es steht also auch da, wenn es diese Woche niemand genutzt hat.

Ergebnis: Du weißt, was nicht mehr ginge, wenn du die App entfernst.

## Ops fragen

Frag Ops „Was spricht mit der Lohn-App?“, „Was geht kaputt, wenn ich die geteilte Datenbank entferne?“ oder „Welche App überflutet den Shop?“. Es liest dieselben Zahlen, für die letzte Stunde, den letzten Tag, die Woche oder den Monat, und sagt sie, wie sie sind.

## Gut zu wissen

- Eine App, die nur ab und zu genutzt wird, zeigt vielleicht eine Woche lang nichts. Eine vorgesehene Zeile zählt trotzdem.
- Es sind nur Zahlen, nie Inhalte: Die Plattform zeichnet nicht auf, was eine App schickt, welche Seite sie öffnet oder was ein Tool gefragt wurde.

## Wenn es nicht klappt

- Die Liste ist leer: Nichts nutzt die App, und sie nutzt nichts.
- **Alles, womit sie arbeitet** fehlt auf der Seite einer App: Nur Admins und Auditoren sehen es.
- Ein erwarteter Aufruf fehlt: Die Plattform zählt Aufrufe von App zu App über ihre Adressen. Erreicht eine App die andere anders, sieht sie es nicht.

## Details

- Gemessen werden: Aufrufe über den Ingress aus den Pods jeder App (Adresse und Route jeder Anfrage, 7 Tage im Log aufbewahrt, jede Minute gezählt), Tool-Aufrufe über das MCP-Gateway durch die Assistenten von Personen und durch Apps, die die Tools einer anderen für Personen nutzen ([Eine App die Daten einer anderen nutzen lassen](https://get.eigen-platform.com/docs/de/guide/app-uses-app.md)), die Verbindungen jeder App zu einer geteilten PostgreSQL-Datenbank (jede Minute: wie viele offen sind, wie viele gerade etwas abfragen), die Aktionen von Agenten an jeder App und die Tokens, die Apps und Agenten bei jedem Modell verbraucht haben. Die Zahlen bleiben je Stunde 35 Tage lang.
- Nicht gemessen werden: die eigene Datenbank einer App, geteilte MariaDB- und MySQL-Datenbanken und eine Adresse, die zu keiner App gehört (sie erscheint als etwas anderes auf der Plattform).
- Für Assistenten und Skripte: `getWiring` mit `app` und `range` (1h, 24h, 7d oder 30d). Admins und Auditoren lesen es. Ein Agent, der an einer App arbeitet, liest nur deren Verbindungen.
