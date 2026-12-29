---
title: "Die Adressen der Plattform"
summary: "Alle Adressen dieser Plattform zum Kopieren: Console, Anmeldung, dein Assistent, die API und der Mailserver."
english: 89c8ee401b03
---

Die Adressen dieser Plattform zum Kopieren.

- Die Console, in der du alles betreust: `https://console.{{domain}}`
- Die Startseite, auf der alle hier ihre Apps öffnen: `https://start.{{domain}}`
- Der eigene Assistent, für alle auf einer eigenen Seite: `https://assistant.{{domain}}`
- Die Anmeldeseite für die Konten: `https://auth.{{domain}}`
- Dein eigener Assistent (Claude, Claude Code und andere MCP-Clients) verbindet sich mit `https://mcp.{{domain}}/mcp`
- Die API der Plattform, für Skripte: `https://api.{{domain}}`
- Die Beschreibung der API: `https://api.{{domain}}/openapi.yaml`
- Der Zugang zu den KI-Modellen, für Programme von außen mit einem Schlüssel: `https://models.{{domain}}`
- Der eigene Mailserver, für Mailprogramme: `mail.{{domain}}`
- Eine Prüfung der Erreichbarkeit von außen: `https://api.{{domain}}/v0/health/public`

## Details

Die Prüfung antwortet mit `ok`, `planned` (geplante Wartung an einem Server) oder `degraded` und HTTP 200, und mit `down` und HTTP 503, wenn die Plattform sich nicht mehr selbst prüft. Keine Antwort heißt ebenfalls, dass sie nicht läuft. Mehr verrät sie nicht, deshalb darf sie öffentlich bleiben. Dienste wie UptimeRobot können sie beobachten (Anleitung: Warnungen per Mail oder Chat bekommen).
