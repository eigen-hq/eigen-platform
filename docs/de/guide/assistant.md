> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Deinen eigenen Assistenten verbinden

Der KI-Assistent, den du schon nutzt, ob als Chat-App, im Code-Editor oder im Terminal, arbeitet mit der Plattform in deinem Namen und mit deinen Rechten.

Der KI-Assistent, den du schon nutzt, kann in deinem Namen und mit deinen Rechten mit der Plattform arbeiten: nachsehen, wie es ihr und den Apps geht, suchen, was andere geteilt haben, den Agenten Arbeit geben und die Tools der Apps nutzen, die du nutzen darfst. Er verbindet sich mit der MCP-Adresse der Plattform und meldet sich mit deinem Konto an. Ein Passwort oder Token musst du nicht kopieren.

Die MCP-Adresse der Plattform: `https://mcp.cloud.example.com/mcp`

Öffnest du `https://mcp.cloud.example.com` im Browser, landest du auf der folgenden Seite.

Die Seite **Dein Assistent**, `https://console.cloud.example.com/assistant`, zeigt deine Assistenten, die Plattform und deine Apps in einem Bild. Wähle unter **Verbinde den, den du nutzt** deinen aus. Code-Editoren und die Kommandozeile stehen unter **Editoren und Terminals ›**. Daneben stehen seine Schritte mit dieser Adresse, seinem Befehl oder seiner Konfigurationsdatei zum Kopieren, und wo der Assistent es anbietet, ein Knopf, der die Plattform mit einem Klick hinzufügt. Die Schritte sind abgehakt, sobald sich dein Assistent anmeldet. Die Seite steht in den Einstellungen unter **Auch deins**, für alle, die hier arbeiten. Bei jedem Assistenten öffnet die Anmeldung die Anmeldeseite unter `https://auth.cloud.example.com`. Melde dich mit deinem Konto an und stimme diesem Assistenten einmal zu. Sie fragt nach deinem Passwort, auch wenn du schon angemeldet bist. So kann niemand an deinem offenen Computer einen eigenen verbinden. Die Seite nennt, wer fragt: den Dienst, wenn sich eine Chat-App oder ein Editor über seine Website anmeldet (ChatGPT, Claude, VS Code, ...), oder den Namen, den der Assistent angegeben hat, mit dem Zusatz „auf diesem Computer“, wenn er sich dort anmeldet. Stimme nur einem Assistenten zu, den du gerade selbst verbunden hast.

Willst du einen eigenen Assistenten, der auf der Plattform lebt und dem du Mails schreibst, lies [Deinen Assistenten auf der Plattform einschalten](https://get.eigen-platform.com/docs/de/guide/own-assistant.md).

## Chat-Apps

ChatGPT, auf chatgpt.com, in Workspaces mit Business, Enterprise und Edu:

1. Öffne Plugins, klicke auf + und wähle „Add custom MCP server“. Nenne ihn `cell` und trage unter Connection `https://mcp.cloud.example.com/mcp` ein.
2. Wähle OAuth als Anmeldung, bestätige den Hinweis und klicke auf „Create as a plugin“. Installiere das Plugin und melde dich auf der Seite der Plattform an.
3. Schreib in einem neuen Chat `@cell`, um sie zu nutzen.

In einem Business-Workspace erstellen nur Admins und Owner solche Plugins. Bei Enterprise und Edu vergibt ein Admin das Recht „Create plugins with MCPs“. ChatGPT Pro nutzt von einem eigenen Server nur die lesenden Tools, und die App auf dem Handy kann keinen hinzufügen.

Claude, auf claude.ai, in der Desktop-App oder auf dem Handy:

1. Öffne in den Einstellungen von Claude die Konnektoren und füge einen eigenen mit der Adresse `https://mcp.cloud.example.com/mcp` hinzu.
2. Verbinde ihn und melde dich auf der Seite der Plattform an. Die Claude-Apps auf Computer und Handy nutzen denselben Konnektor.

Bei Team und Enterprise fügt ein Owner den Konnektor einmal in den Einstellungen der Organisation unter Konnektoren hinzu. Danach verbindet ihn jede Person für sich.

Mistral Vibe, früher Le Chat, auf chat.mistral.ai:

1. Öffne Connectors, klicke auf „+ Add Connector“ und öffne den Tab „Custom MCP Connector“. Nenne ihn `cell` und trage `https://mcp.cloud.example.com/mcp` als Server-URL ein.
2. Klicke auf Connect und melde dich auf der Seite der Plattform an.

Nur ein Admin fügt einen eigenen Konnektor hinzu. Bei Free, Pro und Student ist das die Person, der das Konto gehört.

Perplexity, auf perplexity.ai:

1. Öffne Plugins in der Seitenleiste, klicke auf „Add custom“, dann auf „Add MCP connector“ und wähle Remote. Nenne ihn `cell` und trage `https://mcp.cloud.example.com/mcp` als MCP-Server-URL ein.
2. Lass unter Advanced OAuth und Streamable HTTP stehen, bestätige den Hinweis, füge ihn hinzu und melde dich auf der Seite der Plattform an.

In einer Organisation schaltet ein Admin vorher „Allow members to add custom connectors“ ein, in den Einstellungen der Organisation unter Connectors.

Langdock, auf app.langdock.com, für Chats, Agenten und Langdock Code:

1. Öffne Plugins in der Seitenleiste, klicke auf Create und wähle „Connect remote MCP“. Trage `https://mcp.cloud.example.com/mcp` als Server-URL ein.
2. Wähle „OAuth 2.0 (CIMD)“ als Anmeldung, klicke auf „Create and connect“ und melde dich auf der Seite der Plattform an. Klicke dann auf „List Server Features“, hake die gewünschten Tools an und speichere.
3. Erwähne die Plattform im Chat mit `@` oder frag einfach. Langdock Code nutzt dieselbe Verbindung.

Eine Integration fügen nur Editors und Admins hinzu, sie haben das Recht „Create integrations“. Danach verbinden sich alle mit ihrem eigenen Konto. Lehnt Langdock CIMD ab, nimm „OAuth 2.0 (Dynamic Client Registration)“.

## Code-Editoren

VS Code, mit GitHub Copilot:

1. Wähle unter **Dein Assistent** VS Code und klicke auf **In VS Code installieren**. VS Code öffnet den Server `cell` zum Ansehen und Installieren. Von Hand gehört in die `.vscode/mcp.json` eines Arbeitsbereichs `{"servers": {"cell": {"type": "http", "url": "https://mcp.cloud.example.com/mcp"}}}`.
2. Startet der Server, bittet VS Code um die Anmeldung. Erlaube sie und melde dich auf der Seite der Plattform an. Nutze sie im Copilot Chat im Agent-Modus.

Grok Build, früher Cursor:

1. Wähle unter **Dein Assistent** Grok Build und klicke auf **Zu Grok Build hinzufügen**. Grok Build öffnet sich und fragt, ob es den Server `cell` installieren soll. Von Hand gehört in die `~/.cursor/mcp.json` `{"mcpServers": {"cell": {"url": "https://mcp.cloud.example.com/mcp"}}}`.
2. Nutzt Grok Build den Server zum ersten Mal, melde dich auf der Seite der Plattform an.

Devin Desktop, früher Windsurf:

1. Trage die Plattform in die `~/.config/devin/mcp_config.json` ein (unter Windows `%APPDATA%\devin\mcp_config.json`), neben die Server, die dort schon stehen: `{"mcpServers": {"cell": {"url": "https://mcp.cloud.example.com/mcp"}}}`.
2. Öffne Customize in der Seitenleiste des Agenten und klicke auf MCPs. Steht bei `cell` „Needs authentication“, klicke auf Authenticate und melde dich auf der Seite der Plattform an.

Zed:

1. Öffne Settings, dann AI und MCP Servers, klicke auf „Add Server“, dann auf „Add Remote Server“, und trage `https://mcp.cloud.example.com/mcp` ein. Von Hand gehört in die `settings.json` `{"context_servers": {"cell": {"url": "https://mcp.cloud.example.com/mcp"}}}`.
2. Zed öffnet die Anmeldeseite der Plattform von selbst. Melde dich dort an.

## Kommandozeile

Claude Code, in einem Terminal auf deinem Computer:

1. Führe `claude mcp add --transport http cell https://mcp.cloud.example.com/mcp` aus.
2. Starte Claude Code, gib `/mcp` ein, wähle den Server `cell` und melde dich auf der Seite der Plattform an.

Codex, der Coding-Agent von OpenAI:

1. Führe `codex mcp add cell --url https://mcp.cloud.example.com/mcp` aus.
2. Codex öffnet gleich danach die Anmeldeseite der Plattform. Melde dich dort an. Später erneut anmelden: `codex mcp login cell`

Gemini CLI, der Agent von Google:

1. Führe `gemini mcp add --transport http --scope user cell https://mcp.cloud.example.com/mcp` aus.
2. Starte Gemini CLI, gib `/mcp auth cell` ein und melde dich auf der Seite der Plattform an. Es braucht einen Browser auf demselben Computer, über SSH geht die Anmeldung nicht.

GitHub Copilot CLI:

1. Führe `copilot mcp add --transport http cell https://mcp.cloud.example.com/mcp` aus.
2. Starte Copilot CLI, gib `/mcp auth cell` ein und melde dich auf der Seite der Plattform an.

opencode:

1. Trage die Plattform in der `opencode.json` deines Projekts unter den MCP-Servern ein: `{"mcp": {"servers": {"cell": {"type": "remote", "url": "https://mcp.cloud.example.com/mcp"}}}}`
2. Führe `opencode mcp auth cell` aus und melde dich auf der Seite der Plattform an.

## Ein anderer MCP-Client

Jeder Client, der MCP über HTTP spricht und sich mit OAuth anmeldet, verbindet sich mit derselben Adresse. Er findet die Anmeldung der Plattform und weist sich entweder mit der Beschreibung aus, die sein Hersteller veröffentlicht (Client ID Metadata Document, so machen es Claude und Claude Code), oder registriert sich selbst (Dynamic Client Registration). Die Plattform gibt ihm eine eigene Anmeldung. Ein Client mit Beschreibung heißt nach seinem Namen und der Adresse, die sie veröffentlicht, etwa „Claude Code (claude.ai)“. Hat er sich registriert und meldet sich im Web an, heißt er nach der Adresse, an der er sich anmeldet, etwa `claude.ai` oder `app.langdock.com`, nie nach dem Namen, den er angibt. Läuft er auf deinem Computer (Goose, Kiro, Cline, LM Studio, der MCP Inspector), heißt er nach seinem eigenen Namen, mit dem Zusatz „auf diesem Computer“. Ein Client, der nach Client-ID und Secret fragt, statt sich selbst zu registrieren, kann sich noch nicht anmelden.

Jeder Zugriff, den der Client bekommt, gilt fünf Minuten. Er erneuert ihn von selbst, solange seine Anmeldung gilt. Endet sie, bittet er dich, dich wieder anzumelden.

## Assistenten, die sich noch nicht verbinden lassen

- Die Gemini-App: Google lässt nur private Google-Konten in den USA einen eigenen Konnektor hinzufügen, Konten von Firmen und Schulen nicht. Gemini CLI geht.
- JetBrains AI Assistant: Er meldet sich noch nicht über den Browser bei einem MCP-Server an (bei JetBrains unter LLM-25012). Nutze stattdessen Claude Code, Codex, Gemini CLI oder GitHub Copilot CLI im Terminal der IDE.
- Microsoft 365 Copilot: Er nimmt einen MCP-Server nur als Agenten, den dein Microsoft-365-Admin bereitstellt. Seine Anmeldung braucht ein Client-Secret, und das gibt die Plattform keinem Assistenten. GitHub Copilot geht, in VS Code oder als Copilot CLI.

## Wenn es nicht klappt

- Die Anmeldeseite nennt eine Adresse, die du nicht kennst: Stimme nicht zu. Ein Assistent im Web heißt immer nach der Adresse, an der er sich anmeldet, nie nach dem Namen, den er angibt.
- Der Assistent sagt, dass seine Adresse abgelehnt wurde („invalid_redirect_uri“): Er will die Anmeldung an eine unverschlüsselte `http`-Adresse auf einem anderen Computer zurückbekommen, und das nimmt die Plattform nie an. Sag deinem Admin, welcher Assistent in welcher Version es ist.
- Er findet keine Anmeldung oder sagt, dass der Server nicht erreichbar ist: Prüfe, ob die Adresse genau `https://mcp.cloud.example.com/mcp` lautet.
- Er hat weniger Tools als der von jemand anderem: Er bekommt die, die du nutzen darfst. Ändert sich deine Rolle oder kommt eine App dazu, beginne ein neues Gespräch oder verbinde ihn neu, damit er die Liste neu liest.
- Der Assistent bietet keine Stelle, um einen MCP-Server hinzuzufügen: Sieh oben nach seinem Tarif. In einem Firmen-Workspace fügt ihn oft ein Admin hinzu oder erlaubt ihn zuerst.

## Was er darf und was bei dir bleibt

Er handelt mit deinen Rechten, nie mit mehr. Er liest die Plattform so weit wie du, sucht in dem, was andere mit dir geteilt haben, und in dieser Anleitung, nutzt die Tools jeder App, die du öffnen darfst ([Sehen, was eine App im Namen von Personen tut](https://get.eigen-platform.com/docs/de/guide/apps-for-people.md)), ruft bei Apps ohne solche Tools deren eigene API in deinem Namen auf ([Agenten in deinen Apps arbeiten lassen](https://get.eigen-platform.com/docs/de/guide/work-in-apps.md)), mit deinem eigenen Schlüssel, wo die App eine eigene Anmeldung hat ([Den Agenten sagen, wie du es magst](https://get.eigen-platform.com/docs/de/guide/agents-and-you.md)), und gibt Fragen oder Probleme an die Agenten der Plattform weiter.

Alles, was du in der Console kannst, macht dein Assistent für dich, wenn du ihn bittest: genehmigen oder ablehnen, was wartet, eine Änderung rückgängig machen, jemanden einladen, eine App für eine Gruppe öffnen, eine Einstellung ändern, die Frage eines Agenten beantworten. „Was wartet auf mich?“ zeigt deine Liste, „Genehmige das Update vom Wiki“ genehmigt es. Jedes Tool sagt, ob es nur liest oder etwas ändert, damit er dich nicht vor jedem Nachsehen fragen muss. Auch Dateien kann er übergeben: Eine kleine App, die er mit dir geschrieben hat, kommt so hinein, wie sie ist (`uploadDeploy`), eine Datei für einen Agenten mit `uploadAttachment`.

Drei Dinge bleiben bei dir:

- Was sich nicht rückgängig machen lässt oder Geld kostet. Dein Assistent sagt dir, was er tun wird, und fragt genau dafür nach deinem Ja, etwa wenn er die Daten einer App löschen oder einen Server dazubuchen soll.
- Passwörter, Schlüssel und Dateien, die die Plattform herausgibt. Sie gehen nie durch einen Assistenten, in einem Log sieht er `<withheld>`. Er gibt dir einen Link, `https://console.cloud.example.com/finish/...`. Dort gibst du das Passwort ein, liest das neue Token oder lädst die Datei herunter. Der Link gilt einen Tag und nur für dich.
- Deine Anmeldung. Er kann sich nirgends als du anmelden und tut nie mehr, als deine Rolle erlaubt.

Als Admin kannst du ihn auch selbstständig nach dem Rechten sehen lassen ([Deinen Assistenten die Arbeit der Agenten machen lassen](https://get.eigen-platform.com/docs/de/guide/duty.md)).

Er entscheidet in deinem Namen, und was er liest, kann ihn in die Irre führen: Eine Webseite oder Mail kann Anweisungen enthalten. Verbinde nur einen Assistenten, dem du vertraust, und lass ihn fragen, bevor er von sich aus handelt. Macht er jemanden zum Admin, bekommst du eine Mail. Im Änderungsverlauf und im Aktivitätsprotokoll steht bei allem, was er getan hat, dass es über deinen Assistenten kam. Admins und Auditoren sehen die Schritte ihrer eigenen Assistenten auf der Seite unter **Was er für dich getan hat**.

Deine Rolle gilt weiter: Nur Admins holen Apps für die Firma. Ohne Rolle liest er die Apps, die du öffnen darfst, deine eigenen Anfragen und Gespräche mit den Agenten, die Änderungen an deinen eigenen Apps und was im Wissen geteilt ist, samt dieser Anleitung.

## Deine Assistenten abmelden

**Dein Assistent** listet unter **Mit deinem Konto angemeldet** jeden Assistenten auf, dem du zugestimmt hast, mit dem Namen von der Anmeldeseite, wann du zugestimmt hast und wann er zuletzt aktiv war. **Abmelden** daneben beendet eine Anmeldung, **Alle abmelden** beendet jede. Ein abgemeldeter Assistent bittet dich beim nächsten Mal wieder um Zustimmung, und was er schon hat, gilt noch ein paar Minuten. Du kannst einen Assistenten auch bitten, sich selbst abzumelden.

## Details

Solange es wenige sind, hat er die Tools deiner Apps als eigene (`notes_find_note`). Sind es viele, kennt er sie beim Namen, schlägt mit einem Tool nach und handelt mit einem anderen (`callAppTool`). Falsch aufgerufen, sagen sie, was richtig ist, und es passiert nichts.

Von der Plattform bekommt er, was deine Rolle erreicht: etwa 25 Tools für alle, die hier arbeiten, etwa 50 für einen Admin, drei für jemanden von außen. Was am häufigsten gebraucht wird, hat ein eigenes Tool:

- Die Plattform lesen: `whoami`, `listMyApps` (die Apps, die du öffnen darfst, mit `for` die für eine Aufgabe wie „invoices“ oder mit einem Wort aus dem Titel), `cellHealth`, `listApps`, `getApp`, `listChanges`, `getChange`, `listBackups`, `listCatalog`.
- Entscheiden: `listInbox` listet alles auf, was auf dich wartet, hier und in deinen Apps, mit den Aufrufen, die es beantworten ([Entscheiden, was auf dich wartet](https://get.eigen-platform.com/docs/de/guide/changes.md)).
- Apps und Wissen durchsuchen: `searchEverything`, `getContextEntry`. In eine App hineinsehen: `describeAppData`, `queryAppData`.
- Die Agenten fragen: `createTask`, `getTask`, `listTasks`, `replyTask`, `stopTask`.
- Software oder Zugriff anfragen: `findSoftware`, `createMyRequest`, `listMyRequests`.
- In einer App ohne eigene Tools arbeiten: `findAppApi`, `readAppApi`, `callAppApi`.
- Eine App mitbringen: `createDeploy`, `getDeploy`, `startDeploy`.

Alles andere: `findOperation` nennt mit ein paar Worten zur Aufgabe die Operation, `readOperation` schlägt damit etwas nach, und `callOperation` ändert etwas. `getMyHandoff` sagt, ob du erledigt hast, was als Link kam.

Jeder Assistent, der sich registriert, bekommt einen eigenen öffentlichen Client, `cell-assistant-` mit zufälligen Buchstaben: Anmeldung mit PKCE, deine Zustimmung, Tokens für fünf Minuten, die er selbst erneuert. Die Registrierung nimmt jede `https`-Rückadresse und jedes App-Schema an, genau so gespeichert und nach dem Host benannt, dazu deinen eigenen Computer (Loopback auf jedem Port, benannt nach dem eigenen Namen des Assistenten). Ein Assistent mit Beschreibung behält einen Client, dessen ID die Adresse dieser Beschreibung ist. Die Plattform liest sie nur aus dem öffentlichen Internet.

## Die andere Richtung

Agenten und Tools von außen sind die andere Richtung: Agenten anderer Systeme, die die Agenten der Plattform fragen dürfen (A2A), und MCP-Server anderer Systeme, deren Tools sie nutzen dürfen. Ein Admin fügt sie unter KI hinzu, bei **Agenten von außen** und **Werkzeuge von außen** ([Agenten und Tools von außen verbinden](https://get.eigen-platform.com/docs/de/guide/outside.md)).
