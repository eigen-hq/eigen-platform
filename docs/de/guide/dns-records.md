> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# DNS-Einträge von der Plattform setzen lassen

Gib der Plattform einmal einen Schlüssel für das DNS deiner Domain, dann setzt und pflegt sie die nötigen Einträge: ihre Adresse, die Domains deiner Apps und ihre Mail.

Die Plattform braucht Einträge im DNS deiner Domain: ihre Adresse, die eigene Domain jeder App und was ihr Mailserver braucht, sobald du ihn nutzt. Solange welche fehlen, zeigt die Seite Adressen oben eine Karte. **Zeig mir, wie** neben einem Eintrag sagt, wo er hingehört, gibt dir die Werte zum Kopieren und merkt von selbst, wenn er da ist. Betreut jemand anderes deine Domain, öffne dort **Mehr Hilfe** und kopiere die Nachricht für diese Person. Oder klicke auf **Überlass es mir**. Hat die Plattform den Schlüssel, setzt **Eintragen** alle Einträge für Mail auf einmal. Die Plattform setzt sie über den offenen Standard zum Ändern von DNS-Einträgen (dynamische Updates, RFC 2136, mit einem TSIG-Schlüssel), den dein eigener DNS-Server und manche DNS-Anbieter anbieten. Ein Konto oder Token bei einem Anbieter braucht sie nie.

Bevor du anfängst: Du brauchst die Rolle Admin und von deinem DNS den Server, der Änderungen für die Zone annimmt (den primären, etwa ns1.example.com), und einen Schlüssel für diese Zone: seinen Namen, seinen Algorithmus (meist hmac-sha256) und sein Geheimnis. Das bekommst du auf der Seite deines DNS oder von seinem Admin. BIND, Knot, PowerDNS und Technitium können solche Schlüssel erstellen.

## Die Plattform machen lassen

1. Öffne Adressen, `https://console.cloud.example.com/addresses`. Klicke unter **Domain** auf **Verbinden**.
2. Fülle **Domain**, **DNS-Server der Domain**, **Name des Schlüssels**, **Algorithmus** und **Schlüssel (Secret)** aus und klicke auf **Verbinden**.
3. Die Plattform fügt einen Testeintrag hinzu und entfernt ihn wieder. Nur wenn beides klappt, behält sie den Schlüssel.

Oder bitte Ops im Fragefeld, etwa „Setz unsere DNS-Einträge selbst, unser DNS-Server ist ns1.example.com, und der Schlüssel heißt cell“. Ops schlägt vor, deine Zone zu verbinden. Genehmige es und gib das Geheimnis des Schlüssels selbst ein: Agenten sehen es nie.

Ergebnis: Die Plattform ergänzt sofort jeden fehlenden Eintrag und hält ihre Einträge ab dann alle 10 Minuten richtig, auch wenn sich ihre Adresse ändert.

## Den Schlüssel zurücknehmen

Klicke unter **Domain** neben der Domain auf **Schlüssel löschen** und bestätige mit **Ja, löschen**. Die Einträge bleiben, wie sie sind, es geht also nichts kaputt. Neue setzt du ab dann von Hand. Soll es wieder die Plattform tun, verbinde die Domain noch einmal mit ihrem Schlüssel.

## Was auf dich wartet

Was jemand anderes gesetzt hat, überschreibt die Plattform nie ohne dich. Hat ein Name schon andere Werte, wartet die Änderung:

- MX: Mail für deine Domain geht noch woandershin, etwa zu Google Workspace oder Microsoft 365. Setzt ihn die Plattform, zieht die Mail der Domain zu ihr um.
- SPF: Deine Domain nennt schon andere Absender. Die Plattform ergänzt ihre eigene Adresse im Eintrag und behält die anderen.
- Die Domain einer App, die noch woandershin zeigt, und die neue Domain einer App: Ein neuer Name in deinem DNS braucht einmal deine Genehmigung.

Die Seite Adressen zeigt sie oben unter **Wartet auf dich**. **Technische Details** sagt, was jeder jetzt enthält und was die Plattform schreiben würde. Klicke auf **Ändern** oder auf **Fragen**. Schlägt Ops sie vor, kommen sie als eine Änderung zum Genehmigen. **Alle Einträge** unter **Domain** zeigt jeden Eintrag mit seinem Zustand.

## Zertifikate

Jede Adresse ist mit einem Zertifikat verschlüsselt, das die Plattform von selbst erneuert, wenn noch ein Drittel seiner Laufzeit bleibt (90 Tage bei Let's Encrypt, also etwa einen Monat vorher). Auf der Seite Adressen steht bei jeder, bis wann ihr Zertifikat gilt, und unter **Zertifikate** zeigt ein Balken, wie viel von der Laufzeit desjenigen um ist, das als Erstes endet. Öffne eine Adresse, um den Tag der Erneuerung zu sehen.

Eine Plattform mit einem Namen vom Namensdienst hat ein Zertifikat für alle ihre Adressen, auch für Console, Anmeldung und Mailserver: Unter **Zertifikate** steht „Ein Zertifikat“ und „für alle Adressen“, und bei einer Adresse steht, dass alle es sich teilen. Ein eigener Name für eine App hat sein eigenes. Eine Plattform mit eigener Domain hat eines je Adresse.

Ein Zertifikat, das nicht rechtzeitig erneuert wurde und weniger als ein Fünftel seiner Laufzeit übrig hat, wartet oben unter **Wartet auf dich**. **Technische Details** sagt in den Worten der Zertifizierungsstelle, was es aufhält. Meist ist es ein DNS-Eintrag, der nicht mehr auf die Plattform zeigt. Klicke auf **Mit dem Agenten beheben**, dann sieht er es sich mit dir an. Die Admins bekommen auch eine Warnung.

## Wenn es nicht klappt

- Der Server „hat über TCP nicht geantwortet“: Prüfe seinen Namen und Port (ab Werk 53), und ob er die Adresse der Plattform hereinlässt.
- Er „nimmt den Schlüssel nicht an“: Kopiere Name, Algorithmus und Geheimnis des Schlüssels noch einmal.
- Er lässt mit diesem Schlüssel keine Änderungen zu: Erlaube es ihm in deinem DNS (BIND: update-policy; Knot: eine ACL mit der Aktion update).
- Die Uhr der Plattform geht falsch: Bitte Ops, die Zeit auf den Servern zu prüfen.
- Dein DNS-Anbieter bietet keine dynamischen Updates: Für Mail gibt es unter **Zeig mir, wie** die neuen Einträge als Datei, die viele Anbieter importieren. Sonst klicke oben auf der Seite Adressen auf **Zeig mir, wie** und trag die Werte selbst ein, oder kopiere unter **Mehr Hilfe** die Nachricht für die Person, die deine Domain betreut.
- Ein Eintrag ließ sich später nicht setzen: Du bekommst eine Warnung mit dem Eintrag und dem Grund.

## Details

- Die Plattform ändert einzelne Einträge, nie einen ganzen Satz: Andere TXT-Einträge an einem Namen, etwa die Bestätigung einer Website, bleiben. Ein vorhandener DMARC-Eintrag gilt als gesetzt, auch ein strengerer.
- Von selbst ergänzt sie einen Eintrag, dessen Name nichts anderes enthält (außer der neuen Domain einer App), einen, den sie früher gesetzt hat, und Namen, die ihr gehören: ihren Wildcard-Eintrag `*.cloud.example.com` bei eigener Domain, ihren DKIM-Schlüssel und den Namen ihres Mailservers.
- Den PTR-Eintrag des Mailservers setzt du immer beim Hoster ([Den Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md)).
- Die Plattform merkt sich, was jeder Name enthielt, bevor sie ihn zum ersten Mal änderte, die alten Werte lassen sich also zurücksetzen.
- Den Schlüssel zu löschen, lässt die Einträge, wie sie sind.
- Agenten lesen die Einträge und ihren Zustand mit `getDNS`, schlagen den Schlüssel mit `setDNSZone` vor und wartende Änderungen mit `setDNSRecords`.
- `listCertificates` nennt jedes Zertifikat mit den Namen, die es abdeckt, wann es begann, endet und erneuert wird, und ob es zu spät dran ist und warum. Ein Name mit `*.` deckt eine Ebene darunter ab: `files.cloud.example.com` nutzt den Wildcard-Eintrag. Admins, Agenten und Auditoren lesen es.
