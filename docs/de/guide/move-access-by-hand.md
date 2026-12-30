> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Den Zugang für den Umzug von Hand erstellen

Wenn eure Regeln weder den Code noch den Befehl erlauben: eine Registrierung bei Microsoft oder ein Schlüssel bei Google, erstellt von eurer IT.

Das brauchst du nur, wenn der einfache Weg in deiner Firma nicht erlaubt ist ([Von Microsoft 365 oder Google Workspace umziehen](https://get.eigen-platform.com/docs/de/guide/move-your-company.md)). Wer sich dort um Microsoft oder Google kümmert, braucht rund zehn Minuten. Der Zugang kann nur lesen.

## Bei Microsoft

Melde dich als globaler Administrator auf entra.microsoft.com an.

1. Klicke unter „App-Registrierungen“ auf „Neue Registrierung“. Nenne sie „Move“, wähle „Nur Konten in diesem Organisationsverzeichnis“, lass die Umleitungsadresse leer und klicke auf „Registrieren“.
2. Kopiere unter „Übersicht“ die „Anwendungs-ID (Client)“ und die „Verzeichnis-ID (Mandant)“.
3. Klicke unter „API-Berechtigungen“ auf „Berechtigung hinzufügen“, dann auf „Microsoft Graph“ und „Anwendungsberechtigungen“. Hake diese neun an und klicke auf „Berechtigungen hinzufügen“:
   - `User.Read.All`, `Domain.Read.All`, `GroupMember.Read.All`
   - `Mail.Read`, `MailboxSettings.Read`, `Calendars.Read`, `Contacts.Read`
   - `Files.Read.All`, `Sites.Read.All`
4. Klicke auf „Administratorzustimmung erteilen“ und bestätige.
5. Klicke unter „Zertifikate & Geheimnisse“ auf „Neuer geheimer Clientschlüssel“, wähle drei Monate und kopiere sofort den „Wert“. Er wird nur jetzt angezeigt.
6. Öffne in der Console `https://console.cloud.example.com/move`, wähle Microsoft 365 und öffne nacheinander **Microsoft nimmt den Code nicht?**, **Per Link anmelden**, **Das geht auch nicht?** und **Registrierung eintragen**. Trage die drei Werte ein und klicke auf **Weiter**.

## Bei Google

Melde dich als Super Admin auf console.cloud.google.com an.

1. Erstelle ein neues Projekt mit dem Namen „Move“.
2. Schalte unter „APIs & Dienste“ diese fünf ein: Admin SDK, Gmail, Google Calendar, People und Google Drive.
3. Klicke unter „IAM & Verwaltung“, „Dienstkonten“ auf „Dienstkonto erstellen“, nenne es „move“ und klicke auf „Fertig“. Rollen braucht es keine.
4. Öffne es, dann „Schlüssel“, „Schlüssel hinzufügen“, „Neuen Schlüssel erstellen“, „JSON“ und „Erstellen“. Die Schlüsseldatei wird heruntergeladen.
5. Öffne in der Console `https://console.cloud.example.com/move`, wähle Google Workspace, klicke auf **Ich habe schon eine Schlüsseldatei**, wähle die Datei, trage die Adresse ein, mit der du Google verwaltest, und klicke auf **Weiter**.
6. Die Console zeigt jetzt eine Seite bei Google, auf der alles ausgefüllt ist. Klicke dort auf „Autorisieren“.

Ergebnis: Die Plattform sieht nach, was ihr dort habt, und in der Console geht es weiter wie auf dem einfachen Weg.

## Wenn der Umzug vorbei ist

Eine Registrierung, die jemand anderes erstellt hat, kann die Plattform nicht löschen. Die Seite sagt es am Ende und verlinkt die Stelle bei Microsoft. Lösche „Move“ dort. Bei Google löschst du das Projekt.

## Wenn es nicht klappt

- Google sagt, dass Schlüssel nicht erlaubt sind: Eine Regel deiner Firma verbietet sie („Disable service account key creation“). Wer Google Cloud verwaltet, kann sie für dieses eine Projekt aufheben.
- „Ein Teil von Google ist für den Schlüssel noch ausgeschaltet“: Einer der fünf Dienste fehlt oder wurde gerade erst eingeschaltet. Die Plattform versucht es von selbst noch einmal.
- „Der Schlüssel gilt nicht mehr“: Er ist abgelaufen oder wurde aus der falschen Spalte kopiert. Erstelle einen neuen und nimm seinen Wert, nicht seine ID.
