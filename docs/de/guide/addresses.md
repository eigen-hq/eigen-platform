> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Die Adressen der Plattform

Alle Adressen dieser Plattform zum Kopieren: Console, Anmeldung, dein Assistent, die API und der Mailserver.

Die Adressen dieser Plattform zum Kopieren.

- Die Console, in der du alles betreust: `https://console.cloud.example.com`
- Die Startseite, auf der alle hier ihre Apps öffnen: `https://start.cloud.example.com`
- Der eigene Assistent, für alle auf einer eigenen Seite: `https://assistant.cloud.example.com`
- Die Anmeldeseite für die Konten: `https://auth.cloud.example.com`
- Dein eigener Assistent (Claude, Claude Code und andere MCP-Clients) verbindet sich mit `https://mcp.cloud.example.com/mcp`
- Die API der Plattform, für Skripte: `https://api.cloud.example.com`
- Die Beschreibung der API: `https://api.cloud.example.com/openapi.yaml`
- Der Zugang zu den KI-Modellen, für Programme von außen mit einem Schlüssel: `https://models.cloud.example.com`
- Der eigene Mailserver, für Mailprogramme: `mail.cloud.example.com`
- Eine Prüfung der Erreichbarkeit von außen: `https://api.cloud.example.com/v0/health/public`

## Details

Die Prüfung antwortet mit `ok`, `planned` (geplante Wartung an einem Server) oder `degraded` und HTTP 200, und mit `down` und HTTP 503, wenn die Plattform sich nicht mehr selbst prüft. Keine Antwort heißt ebenfalls, dass sie nicht läuft. Mehr verrät sie nicht, deshalb darf sie öffentlich bleiben. Dienste wie UptimeRobot können sie beobachten ([Warnungen per Mail oder Chat bekommen](https://get.eigen-platform.com/docs/de/guide/warnings.md)).
