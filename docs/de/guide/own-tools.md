> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Gmail, Notion und deine anderen Tools verbinden

Dein Assistent arbeitet auch in den Tools, die du außerhalb der Plattform nutzt: Gmail, Google Calendar, Slack, Notion, Jira, Todoist und rund fünfzig weitere.

Verbinde ein Tool einmal, mit deinem eigenen Konto dort. Ab dann arbeiten alle deine Assistenten darin: der, den du hier eingeschaltet hast, und auch ChatGPT, Claude oder ein anderer, den du verbunden hast. „Was hat Weber zum Angebot geschrieben?“ sucht dann auch in Gmail, und der Überblick am Morgen liest deinen Google Calendar.

## Ein Tool verbinden

1. Öffne **Dein Assistent**, `https://console.cloud.example.com/assistant`. Such unter **Verbundene Tools** das Tool und klicke darauf.
2. Melde dich dort an und stimme zu. Du kommst zur Seite zurück, und das Tool steht in der Liste.

Die meisten sind sofort bereit, zum Beispiel Notion, Jira, Todoist, Miro, Airtable, Calendly, Mailchimp oder Fireflies. Gmail, Google Calendar, Google Drive und Slack muss ein Admin einmal einrichten (siehe unten).

Ein Tool, das nicht in der Liste steht: Dein Assistent auf der Plattform kann auf dessen Website arbeiten, anmelden musst du dich dort selbst. Unter der Suche fragst du ihn mit einem Klick danach. Oder klicke auf **Anderes Tool über seine MCP-Adresse ›** und trage die Adresse aus der Hilfe des Tools ein. Es klappt, wenn das Tool MCP spricht. Figma, Canva und Dropbox gehen noch nicht: Sie lassen nur Programme zu, die auf ihrer eigenen Liste stehen. Eines, das dich zur Anmeldung eines Tools aus der Liste schickt, aber nicht von dessen Hersteller ist, wird abgelehnt: Es käme damit in dein Konto dort.

Manche Tools wie GitHub haben keine Anmeldung für Assistenten und nehmen stattdessen einen Schlüssel. Die Seite fragt dann danach: Erstelle einen in deinem Konto dort, meist unter API-Schlüssel oder Zugriffstoken, und trage ihn ein. Dein Assistent darf, was der Schlüssel erlaubt, also gib ihm nur diese Rechte.

Du kannst auch deinen Assistenten bitten: „Verbinde mein Notion.“ Er gibt dir den Link.

## Was dein Assistent dort darf

- Er hat im Tool deine Rechte, nie mehr. In Gmail liest er und schreibt Entwürfe, senden kann er nicht. In Google Drive liest er nur. In Google Calendar trägt er auch Termine ein und ändert sie. In Slack liest er, was du lesen kannst, und schreibt in deinem Namen.
- Nur du und deine Assistenten kommen hinein. Admins, die Agenten der Plattform und die Apps nicht.
- Was er dort liest, geht an das KI-Modell deines Assistenten.
- Die Anmeldung oder der Schlüssel bleibt auf der Plattform. Kein Assistent und kein Modell sieht beides.

## Trennen

Klicke neben dem Tool auf **Trennen**. Deine Assistenten kommen nicht mehr hinein, und im Tool ändert sich nichts. Verlässt du die Firma, werden alle deine Tools getrennt.

Steht bei einem Tool **Abgemeldet**, hat es die Anmeldung beendet, zum Beispiel weil du dort ein neues Passwort hast. Klicke auf **Neu anmelden**. Eins mit Schlüssel zeigt **Der Schlüssel gilt nicht mehr**: Klicke auf **Neuer Schlüssel**.

## Google oder Slack einrichten (Admins)

Beide lassen nur Programme hinein, die eine Firma registriert hat. Das machst du einmal, danach verbinden sich alle mit ihrem eigenen Konto. Klicke unter **Dein Assistent** auf das Tool. Dort stehen die Schritte, mit einem Knopf zur richtigen Seite und der Adresse zum Eintragen.

- Google: Wähle oder erstelle ein Projekt, gib dem Client einen Namen wie „Assistenten“ und trage die Weiterleitungsadresse ein. Google schaltet ein, was nötig ist, und zeigt eine Client-ID und einen Clientschlüssel. Stell bei Google Workspace unter „Google Auth Platform“, „Zielgruppe“ auf „Intern“. Dann kommt niemand von außen hinein, und die Anmeldungen bleiben bestehen. Bei privaten Gmail-Konten wähle „Extern“ und klicke dort auf „App veröffentlichen“, denn im Testmodus beendet Google jede Anmeldung nach sieben Tagen. Google warnt danach, dass die App nicht überprüft ist. Es ist deine eigene.
- Slack: Der Knopf öffnet eine neue App, in der alles ausgefüllt ist. Wähle deinen Workspace und klicke auf „Create“. Client ID und Client Secret stehen unter „Basic Information“. Vielleicht muss ein Admin eures Workspace die App genehmigen.

Trage beide Werte unter **Dein Assistent** ein.

## Details

Assistenten finden die Tools mit `findOperation` und nutzen sie wie die einer App (`callAppTool`), unter dem Namen, den `getMyTools` zeigt. Die Plattform meldet sich mit OAuth an (PKCE, mit einer eigenen Registrierung bei jedem Tool) und erneuert den Zugang von selbst. Sie erreicht ein Tool nur unter einer öffentlichen `https`-Adresse. Eine Person kann bis zu 20 verbinden.
