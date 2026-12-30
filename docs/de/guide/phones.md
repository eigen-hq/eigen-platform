> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Apps auf Handy und Computer nutzen

Finde die Apps des Herstellers für Handy und Computer, die Adresse, die man dort einträgt, und wie die Anmeldung mit dem Firmenkonto geht.

Die meisten Apps öffnen sich im Browser. Manche haben auch Apps für Handy und Computer, etwa das Synchronisieren von Dateien oder die Handy-App eines Aufgaben-Tools. Sie kommen vom Hersteller, und die Console sagt dir, welche es sind und was man dort einträgt.

## Finden, was man braucht

1. Öffne unter Apps, `https://console.cloud.example.com/apps`, die Seite der App und klicke unter **So kommt man hinein** auf **Auf Handy und Computer**.
2. Dort stehen ein Code für das Handy und drei Schritte. Eine App ohne eigene Handy-App öffnet sich direkt: Halte die Kamera des Handys auf den Code, tippe auf den Link und leg die Seite auf den Startbildschirm.
3. Hat der Hersteller Apps für Geräte, nennt der erste Schritt sie mit Namen und Gerät, auch für Windows, macOS und Linux.
4. Kopiere die Adresse unter **Adresse eintragen**. Es ist die Adresse der App hier, `<name>.cloud.example.com`, oder ihre eigene Domain, wenn du ihr eine gegeben hast.

Ergebnis: Du weißt, welche App jede Person installiert und was sie dort einträgt.

## Ein Handy oder einen Computer einrichten

Das macht jede Person selbst:

1. Installiere die App des Herstellers über den Link unter **App laden**.
2. Öffne sie und trage, wenn sie nach der Adresse des Servers fragt, nur die der App ein, etwa `files.cloud.example.com` oder `wiki.example.com`.
3. Melde dich mit dem Firmenkonto an. Die App öffnet die Anmeldeseite der Plattform im Browser. Name, Passwort und zweiter Faktor sind dieselben wie im Web.

Ergebnis: Die App auf dem Gerät arbeitet mit der App hier.

## Gut zu wissen

- Wer sich anmelden darf, richtet sich wie im Web nach den Gruppen der App ([Festlegen, wer eine App öffnen darf](https://get.eigen-platform.com/docs/de/guide/access.md)).
- Manche Apps von Herstellern behalten nach der ersten Anmeldung ein eigenes App-Passwort (Nextcloud zum Beispiel). Man erstellt es in den Einstellungen der App selbst.
- Bei einer App hinter der Anmeldung der Plattform gibt es keine Handy-Apps: Diese Anmeldeseite ist für Browser gemacht.

## Wenn es nicht klappt

- Die App auf dem Handy erreicht den Server nicht: In der Adresse ist ein Tippfehler, `https://` fehlt, oder das Handy ist nicht online.
- Die Anmeldung wird abgewiesen: Die Person ist in keiner Gruppe, die die App öffnen darf. Ordne sie unter Zugriff einer zu, es gilt ab der nächsten Anmeldung.
- Die App ist auf eine eigene Domain umgezogen: Gib allen die neue Adresse ([Eine App unter deiner eigenen Domain](https://get.eigen-platform.com/docs/de/guide/app-domain.md)).
- Es steht kein Download da: Der Hersteller hat keine offizielle App, oder die Plattform hat keine gefunden. Frag im Fragefeld auf der Seite der App, etwa „Wie bekomme ich das auf mein Handy?“.

## Details

- Geräte sind Windows, macOS und Linux, iPhone und iPad, Android. Welche Apps haben, steht auf der Kachel im Katalog. **Auf Handy und Computer** sehen auch Betrachter und Manager, also alle, die anderen beim Einrichten helfen.
- Bei Apps aus dem Katalog stammen die Links von der Seite des Herstellers und sind von Hand geprüft. Bei anderen tragen die Agenten sie nur aus den Dateien der App oder der Seite des Herstellers ein, nie aus dem Gedächtnis eines Modells. So führt kein falscher Link zu einem fremden Download.
- Eine App mit eigenen Programmen zum Anmelden zeigt auch die Adresse der Anmeldung und die ID jedes Clients, mit Knöpfen zum Kopieren: Klicke auf **Adressen** und sieh unter **Auf Computer und Handy** nach. Fragt die App des Herstellers nur nach einer Client-ID, gib der Person die dort gezeigte.
- Jede solche App bekommt einen öffentlichen Client: Die Anmeldung läuft über den Browser, ohne Geheimnis auf dem Gerät, und ein Link führt zurück in die App. Ihre Tokens gelten nur für diese App und tragen keine Rolle der Person auf der Plattform. Mit dem Token eines gestohlenen Handys kommt also niemand an Admin-Rechte. Ein Kommandozeilenprogramm auf dem Laptop nimmt die Anmeldung über eine Loopback-Adresse an.
- Der Hersteller nennt die Clients im Manifest der App, du richtest nichts ein. Entfernst du die App, sind auch ihre Clients weg.
