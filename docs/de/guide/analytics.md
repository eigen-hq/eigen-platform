> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Sehen, wer deine Website besucht

Zähle, wie viele deine Website oder dein Produkt besuchen, woher sie kommen und was sie tun, mit Umami auf deiner Plattform.

Umami zählt, wer deine Website besucht oder dein Produkt nutzt: wie viele, aus welchem Land, über welche Seite oder Kampagne, mit welchem Gerät, und was sie dort tun. Es setzt keine Cookies und behält alles auf deiner Plattform. An Google oder andere geht nichts.

Bevor du anfängst: Du brauchst die Rolle Admin. Die Website darf überall laufen, auf der Plattform oder woanders.

## Ops fragen

1. Schreib auf der Seite Agenten, `https://console.cloud.example.com/agents`, was du willst, etwa „Zeig mir, wer shop.example.com besucht“.
2. Ops installiert Umami aus dem Katalog, falls es noch fehlt, und trägt deine Website ein. Dafür bekommst du eine Karte: Klicke auf **Ja, mach das**.
3. Ops antwortet mit einer Zeile Code für deine Website und sagt, wohin sie gehört: in den `<head>` jeder Seite oder in das Feld, das ein Website-Baukasten dafür hat (bei WordPress, Ghost und ähnlichen heißt es Header-Code oder Code Injection). Wer die Website betreut, fügt sie einmal ein.

Ergebnis: Ab dem nächsten Besuch kommen die Zahlen. Frag Ops „Wie viele waren letzte Woche da, und woher?“, dann antwortet es mit den Zahlen von Umami.

## Umami selbst öffnen

1. Öffne Umami unter `https://insights.cloud.example.com`, oder klicke in der Console auf der Seite der App auf ihre Adresse.
2. Melde dich mit deinem Firmenkonto an, falls die Plattform danach fragt. Bist du schon angemeldet, kommst du direkt hinein.

Ergebnis: Du bist als Admin in Umami, mit jeder Website, die Ops eingetragen hat, und ihren Besuchen, Seiten, Quellen, Ländern und Geräten. Die Admins der Plattform teilen sich dieses Konto mit Ops.

Sollen andere im Team die Zahlen sehen, gib Umami auf seiner Seite für ihre Gruppe frei ([Festlegen, wer eine App öffnen darf](https://get.eigen-platform.com/docs/de/guide/access.md)). Sie melden sich mit dem Firmenkonto an und bekommen ein eigenes Konto, das nur ansehen darf. Nimm sie in Umami unter Einstellungen, Teams in ein Team mit den Websites auf, die sie sehen sollen.

## Zählen, was Personen in deinem Produkt tun

Umami zählt mehr als Seitenaufrufe: eine Registrierung, einen Kauf, einen Klick auf einen Knopf. Wer dein Produkt entwickelt, ergänzt dort einen Aufruf, etwa `umami.track('signup')`. Trichter, Wege und Wiederkehr in Umami zeigen dann, wo es weitergeht und wo jemand abspringt. Lass Ops zuerst die Website einrichten. Dieselbe Zeile Code gilt auch für das Produkt.

## Wenn es nicht klappt

- Es erscheint kein Besuch: Die Zeile steht noch nicht auf den Seiten, oder ein Werbeblocker hat sie aufgehalten. Öffne deine Website und dann in Umami die Echtzeit-Ansicht: Dein eigener Besuch erscheint nach Sekunden.
- Dein eigener Assistent sagt, er braucht einen Schlüssel von dir: Der Schlüssel der Plattform gilt nur für ihre Admins. Erstelle in Umami unter Einstellungen, API-Schlüssel einen und hinterlege ihn in der Console auf deiner eigenen Seite unter **Apps, die Agenten für dich nutzen**, **Schlüssel hinzufügen** ([Agenten in deinen Apps arbeiten lassen](https://get.eigen-platform.com/docs/de/guide/work-in-apps.md)).
- Umami konnte dich mit deinem Firmenkonto nicht anmelden: Die Seite sagt, warum. Wurde das Passwort des Admins in Umami selbst geändert oder dort eine Bestätigung in zwei Schritten eingeschaltet, nimm den Link auf dieser Seite zur eigenen Anmeldung von Umami.
- Umami startet nicht, und im Log steht „no country data yet“: Die Plattform konnte github.com nicht erreichen, um die Länderliste zu holen. Sie versucht es alle 30 Sekunden. Sobald sie das Internet erreicht, startet Umami.

## Details

- Das Land ist das, in dem die Adresse registriert ist, laut offenen öffentlichen Daten, nicht das, in dem jemand sitzt: Ein Besuch über ein VPN zählt für das Land des VPN. Region und Stadt zeigt Umami nicht, weil es dafür keine offene Quelle gibt, die auf der Plattform laufen darf.
- Ops arbeitet in Umami mit einem Schlüssel, den die Plattform für den Admin dort erstellt hat, nur für ihre eigenen Admins. Es liest mit den Tools von Umami und dessen API (`findAppApi`, `callAppApi`). Alle anderen hinterlegen einen eigenen Schlüssel (`setMyAppKey`).
- Umami kennt keine Anmeldung mit fremden Konten. Deshalb steht ein kleiner Teil der Plattform davor und führt zu ihrer Anmeldung, das Skript zum Zählen bleibt für alle offen, die deine Website besuchen. Wer sich in Umami abmeldet, meldet sich von der Plattform ab.
