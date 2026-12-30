> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Eine App unter deiner eigenen Domain

Öffne eine App unter Adressen deiner Firma, etwa wiki.example.com und shop.example.org, so vielen du willst, und zieh sie später um, ohne dass Links kaputtgehen.

Jede App hat eine Adresse unter der Domain der Plattform, `<name>.cloud.example.com`. Gib ihr eigene, etwa `wiki.example.com`, wenn sie unter dem Namen deiner Firma erreichbar sein soll. Es können beliebig viele sein: Eine ist die Hauptadresse, die anderen leiten dorthin weiter. Die Adresse der Plattform funktioniert weiter.

Bevor du anfängst: Du brauchst die Rolle Admin, eine App der Firma (keine persönliche und keine Kopie) und Domains, deren DNS-Einträge du bei deinem Domain-Anbieter ändern kannst.

## Der App ihre Domains geben

1. Öffne unter Apps, `https://console.cloud.example.com/apps`, die Seite der App, klicke unter **So kommt man hinein** auf **Adresse** und unter **Adressen der App** auf **Eigene Domain verwenden** (oder auf **Domain hinzufügen**, wenn sie schon eine hat).
2. Tippe den Namen ein, etwa `wiki.example.com`. Mehrere trennst du mit Leerzeichen oder Kommas. Aus einem eingefügten Link wird der Name übernommen. Klicke auf **Hinzufügen**.
3. Jeder Name zeigt jetzt den nötigen DNS-Eintrag: Typ, Name und Wert, jeweils mit Knopf zum Kopieren, und was DNS gerade antwortet. Trage ihn bei deinem Domain-Anbieter ein. Hat die Plattform eine IPv6-Adresse, steht auch ein AAAA-Eintrag da, für Geräte mit IPv6: Trage beide ein. Hat die Plattform einen Schlüssel für das DNS dieser Domain, bitte Ops darum: Du genehmigst es einmal, und die Plattform setzt die Einträge und hält sie richtig ([DNS-Einträge von der Plattform setzen lassen](https://get.eigen-platform.com/docs/de/guide/dns-records.md)).
4. Warte. Die Plattform prüft DNS jede halbe Minute und geht von selbst durch drei Schritte: DNS-Eintrag, Zertifikat, erreichbar.

Ergebnis: Der Name gilt als erreichbar. Der erste ist die Hauptadresse: Links, Anmeldungen und die Einstellungen der App nutzen ihn, und die App startet einmal neu. Jeder weitere leitet dorthin weiter, Pfad und Parameter bleiben erhalten.

Hinweis: Lass die DNS-Einträge stehen. Ohne sie erreicht niemand die App unter diesen Namen.

## Schritt für Schritt geführt

Für einen einzelnen Namen führt dich Adressen (`https://console.cloud.example.com/addresses`) hindurch: Klicke auf **Eigener Name**, wähle die App, tippe den Namen ein und klicke auf den Knopf, der ihn **auf** die App leitet. Das Blatt zeigt dann den einen Eintrag für deinen Anbieter, oder setzt ihn mit **Eintrag setzen** selbst, wenn die Plattform den Schlüssel für dein DNS hat ([DNS-Einträge von der Plattform setzen lassen](https://get.eigen-platform.com/docs/de/guide/dns-records.md)), und verfolgt den Namen, bis er erreichbar ist.

## Die Übersicht

Das Blatt zeigt, wie viele Namen die App hat und wie viele erreichbar sind, auf DNS warten oder kein Zertifikat haben. Jeder ist eine Zeile: zuerst die Hauptadresse, dann die Namen, die weiterleiten, dann die Adresse der Plattform. Klicke in einer Zeile auf **Mehr**, um Eintrag und Schritte zu sehen. Ein Name, der dich braucht, weil DNS noch nicht hierher zeigt oder das Zertifikat nicht kam, öffnet sich von selbst.

## Die Hauptadresse ändern oder einen Namen entfernen

- Um einen anderen Namen zur Hauptadresse zu machen, öffne ihn und klicke auf **Zur Hauptadresse machen**. Das geht nur mit einem erreichbaren, damit die App beim Wechsel nie weg ist. Die alte leitet dann auf die neue weiter.
- Um zur Adresse der Plattform zurückzukehren, klicke in deren Zeile auf **Zur Hauptadresse machen**. Deine Namen leiten weiter dorthin.
- Um einen Namen zu entfernen, öffne ihn, klicke auf **Entfernen** und bestätige. Links auf diesen Namen gehen dann nicht mehr. Entferne den DNS-Eintrag erst danach. Entfernst du die Hauptadresse, wird die der Plattform zur Adresse der App, und die anderen leiten dorthin.

Eine Änderung beginnt direkt nach dem Speichern. Bis sie durch ist, sagt das Blatt „Eine Änderung der Adressen ist unterwegs.“

## Einer weiteren Adresse der App einen eigenen Namen geben

Manche Apps haben neben ihrer Webadresse noch andere, aufgeführt unter **Adressen**: einen zweiten Namen im Web oder einen TLS-Stream auf Port 443, etwa ein Relay für Anrufe. Jede kann einen eigenen Namen bekommen, etwa `turn.example.com`.

1. Klicke unter **Adressen der App** auf **Domain hinzufügen** und tippe den Namen ein.
2. Wähle unter **Führt zu** die Adresse statt der App. Klicke auf **Hinzufügen**.
3. Trage den DNS-Eintrag ein, den die Zeile zeigt, wie bei jedem Namen.

Ergebnis: Der Name ist erreichbar, und die Zeile sagt, wohin er führt. Unter **Adressen** zeigt die App deinen Namen, und ihre Einstellungen nutzen ihn. Der Name der Plattform für diese Adresse funktioniert weiter. So ein Name kann nicht Hauptadresse werden. Entfernen kannst du ihn wie jeden anderen.

## Wenn es nicht klappt

- „Wartet auf DNS“, und DNS antwortet noch nichts: Der Eintrag fehlt oder ist noch nicht überall angekommen. Warte ein paar Minuten, bei manchen Anbietern dauert es länger.
- „Wartet auf DNS“, und DNS antwortet mit einer Adresse: Der Eintrag zeigt woandershin, etwa auf deinen alten Hoster oder einen Proxy vor deiner Domain. Setz ihn auf den Wert auf der Seite.
- Der AAAA-Eintrag zeigt woandershin: Setz ihn auf die IPv6-Adresse auf der Seite oder entferne ihn.
- Minutenlang „Zertifikat kommt“, dann „Kein Zertifikat“ mit einem Grund: Die Plattform prüft selbst, bevor sie Let's Encrypt fragt, und das klappt nicht, oft weil ein Proxy oder ein CDN vor dem Namen steht oder Port 80 zu ist, während 443 offen ist. Die Seite nennt den Grund nach 3 Minuten.
- Die Plattform hat die App vom Netz getrennt: Am Namen oder an einem Port liegt es nicht. Entscheide auf der Seite der App, wie sie zurückkommt ([Wenn eine App etwas Verdächtiges getan hat](https://get.eigen-platform.com/docs/de/guide/sensor.md)), das Zertifikat folgt dann von selbst.
- „Kein Zertifikat“: Let's Encrypt konnte keines ausstellen. Die Seite sagt in einfachen Worten, warum, etwa weil Port 80 nicht erreichbar war, und was zu tun ist. Die Meldung im Original steht unter „Technische Details“. Die Plattform versucht es von selbst wieder, anfangs jede Viertelstunde, und die Seite sagt, wann. Hast du den Port geöffnet oder den Eintrag gesetzt, musst du nichts anklicken. Mit **Den Agenten fragen** sieht Ops nach.
- „Bei Let's Encrypt, wo die Zertifikate herkommen, gibt es gerade ein Problem.“: An dir liegt es nicht. Die Plattform fragt nach einer Minute wieder, dann nach 5 und 15 Minuten, dann seltener, und die Seite sagt, wann.
- „Geht hier nicht“: Diese Plattform kann keine eigene Domain bedienen. Die Meldung sagt, warum, etwa weil sie aus dem Internet nicht erreichbar ist.
- Der Name wird abgelehnt: Eine andere App nutzt ihn, er liegt unter der Domain der Plattform, oder sie bekommt dafür kein Zertifikat.

## Details

- Bis zu 100 Namen pro App. Jeder Name außerhalb der Domain der Plattform geht, auch deren Domain selbst ohne Zusatz. Ein Name unter `cloud.example.com` wird abgelehnt, weil die App dort schon einen hat.
- Der Eintrag ist ein `A`-Eintrag oder `AAAA` vom Namen auf die öffentliche Adresse der Plattform. Ein CNAME auf die Adresse der App hier geht auch. Zeigt ein AAAA-Eintrag woandershin, wartet der Name, denn Let's Encrypt prüft zuerst über IPv6.
- Die Plattform fragt Let's Encrypt für jeden Namen erst, wenn DNS mit ihrer öffentlichen Adresse antwortet, denn jeder gescheiterte Versuch zählt gegen das Limit. Pro registrierter Domain gibt es höchstens 50 neue Zertifikate in der Woche, viele Namen unter einer Domain können also Tage dauern.
- Bis die Hauptadresse erreichbar ist, läuft die App unter der Adresse der Plattform, und die anderen Namen leiten dorthin. Anmeldungen kehren nur zur Hauptadresse und zur Adresse der Plattform zurück.
- Die anderen Namen leiten vorübergehend weiter, nicht dauerhaft: Eine dauerhafte Weiterleitung merken sich Browser für immer, und du kannst später jeden Namen zur Hauptadresse machen.
- Auch eine Plattform, deren Adresse aus ihrem eigenen Namensdienst kommt, bedient eigene Domains: Let's Encrypt prüft den Namen auf Port 80, sie muss also aus dem Internet erreichbar sein.
- Eine App, die ihre eigenen Ports verschlüsselt, bekommt ein Zertifikat für ihre Hauptadresse und jeden erreichbaren Namen ([Einen Port für eine App öffnen](https://get.eigen-platform.com/docs/de/guide/ports.md)).
- Nur Admins ändern die Domains. Ein Agent tut es mit `updateApp` und `access.domain`, `access.aliases` und `access.hosts[].domain`: sofort, wenn ein Admin darum bittet und App und Adresse nennt, sonst wartet es auf eine Genehmigung.
