> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Den Mailversand einrichten

Wähle, wie die Plattform Einladungen und Warnungen verschickt, über ihren eigenen Mailserver oder einen anderen, und halte ihre Mails aus dem Spam.

Die Plattform verschickt selbst Mails: Einladungen an neue Personen und Warnungen an die Admins. Bis du festlegst, wie, geht nichts kaputt: Einladungen bekommst du als Links zum Weitergeben, und Warnungen stehen in der Console.

Bevor du anfängst: Du brauchst die Rolle Admin. Wähle einen Weg:

- Der eigene Mailserver der Plattform: kein Dienst von außen, und Postfächer für dein Team brauchen ihn. Die Einrichtung dauert beim ersten Mal ein paar Tage, weil dein Hoster etwas tun muss. Eine Plattform ohne eigene öffentliche Adresse (hinter NAT) hat keinen. Arbeitsspeicher braucht er erst, wenn er gebraucht wird: Er startet von selbst mit dem ersten Postfach, der ersten App, die Mails verschickt, oder sobald die Plattform über ihn sendet, und hält wieder an, wenn ihn nichts nutzt.
- Ein anderer Mailserver: jeder Dienst mit SMTP, etwa der Mailserver deiner Firma, Microsoft 365, Google Workspace oder ein Versanddienst.

## Den eigenen Mailserver nutzen

1. Bitte deinen Hoster, für deinen Server ausgehende Mail auf Port 25 zu erlauben. Viele sperren ihn bei neuen Servern, manche, bis das Konto ein paar Wochen alt oder die erste Rechnung bezahlt ist. Sieh dort zuerst in die Firewall des Servers: Eine Regel, die Mail sperrt, löschst du selbst.
2. Setze beim Hoster den Reverse-DNS-Eintrag (PTR) des Servers auf `mail.cloud.example.com`. Unter **Zustellung** gibt dir **Zeig mir, wie** die Werte und meldet, sobald er stimmt.
3. Öffne Mail, `https://console.cloud.example.com/mail`. Klicke auf **Adresse und Versand**. Dort steht bei **Einträge deiner Domain** jeder DNS-Eintrag, den deine Domain braucht, mit seinem genauen Wert. Läuft der Server, zeigt sie **Einträge** unter **Zustellung**.
4. Trag sie bei deinem Domain-Anbieter ein: SPF, DKIM und DMARC. Bekommt dein Team Postfächer, trag MX zuletzt ein, wenn alle eines haben: Ab dann kommt Mail an deine Domain hier an und nicht mehr beim bisherigen Anbieter. Ergänze einen vorhandenen SPF-Eintrag, erstelle nie einen zweiten. Verschickt auch deine Website oder ein Newsletter Mails mit deiner Domain, gehört deren Server ebenfalls in den SPF-Eintrag. Den Wert nennt der Anbieter. Bei jedem steht **Eingetragen**, sobald das DNS damit antwortet. Nimmt dein DNS dynamische Updates an, setzt die Plattform sie selbst ([DNS-Einträge von der Plattform setzen lassen](https://get.eigen-platform.com/docs/de/guide/dns-records.md)).
5. Klicke auf **Adresse und Versand** und dann auf **Eigenen Server nehmen**. Die Plattform prüft, ob sie die Mailserver der Adressen in deinem Team erreicht. Läuft ihr eigener noch nicht, startet er jetzt: Beim ersten Mal dauert das bis zu zwei Minuten, ein Hinweis auf der Seite sagt es, und du lässt nur die Seite offen.

Ergebnis: Unter **Adresse und Versand** steht, dass der eigene Server die Mails verschickt, von `cell@cloud.example.com`. **Zustellung** zeigt den Weg deiner Mails hinaus und herein, mit jeder Prüfung anderer Mailserver als Station.

## Einen anderen Mailserver nutzen

1. Öffne Mail. Ist noch nichts festgelegt, fragt die Seite nach einem Postfach zum Verschicken: Kennt sie deinen Anbieter, reichen Mailadresse und Passwort. Klicke auf **Prüfen und speichern**, fertig. Sonst, oder um den eigenen Server zu verlassen, klicke auf **Anderer Server** (unter **Adresse und Versand**, ohne eigenen Mailserver unter **Versand**).
2. Fülle **Server** (etwa `smtp.example.com`), **Port**, **Anmeldename**, **Passwort** und **Absender** (etwa `cell@example.com`) aus. Port 465 schaltet **TLS von Anfang an (Port 465)** von selbst ein.
3. Klicke auf **Prüfen und speichern**. Die Plattform verbindet sich, meldet sich an und prüft den Absender, ohne eine Mail zu verschicken.

Ergebnis: Die Einstellungen ändern sich nur, wenn die Prüfung geklappt hat. Später änderst du sie mit **Ändern** neben dem Server.

## Sehen, was kommt und geht

Mit dem eigenen Mailserver zeigt die Seite Mail die letzten 14 Tage als ein Bild, **Mails der letzten zwei Wochen**: für jeden Tag ein Stapel Briefe, auf dem oberen Regal, was hereinkam, auf dem unteren, was hinausging. Grau ist, was als Spam erkannt wurde oder zurückkam. Es beginnt mit heute, klicke auf einen Tag für seine Zahlen. **Spam** sagt, wie viel der Filter heute und in den letzten 14 Tagen in den Spam-Ordner gelegt hat, und **Wer sendet** vergleicht die Absender von heute mit ihrem üblichen Tag. Eine Mail dort ist nicht verloren: Die Person findet sie in ihrem Spam-Ordner. Vermisst jemand eine Mail, frag im Feld auf der Seite Mail, dann sieht der Agent nach, wo sie blieb.

Die Plattform zählt dafür nur: Sie liest nie Betreff, Absender oder ein Wort der Mail. Ist ein anderer Mailserver festgelegt und kein eigener da, hat jener diese Zahlen, nicht die Plattform.

## Gut zu wissen

- Postfächer und die Mails der Apps nutzen immer den eigenen Server. Ist ein anderer festgelegt, gehen die Mails der Apps über ihn weiter.
- Die Plattform prüft ihren eigenen Mailserver täglich und zeigt das Ergebnis unter **Zustellung**. Wird etwas schlecht, bekommen die Admins eine Mail und die Kanäle für Warnungen eine Nachricht.

Tipp: Frag die Agenten „Warum landen unsere Mails im Spam?“ Sie lesen die Einträge und die tägliche Prüfung und sagen dir, was du beim DNS-Anbieter oder Hoster änderst.

## Wenn es nicht klappt

- Einladungen und Warnungen landen im Spam, werden abgelehnt oder kommen nicht mehr an: Ein DKIM-, SPF- oder DMARC-Eintrag fehlt oder wurde entfernt, der PTR nennt nicht `mail.cloud.example.com`, die Adresse steht auf einer Sperrliste, oder das Passwort des anderen Servers hat sich geändert. Sieh unter **Zustellung** nach: Die Linie bricht an der Station ab, um die es geht. Klicke darauf, um den Grund zu lesen, und dann auf **Mit dem Agenten beheben**.
- „Dieser Server darf noch keine Mails nach außen schicken“: Der Hoster hält Port 25 für ausgehende Mail geschlossen. Bitte ihn, ihn zu öffnen, oder nutze einen anderen Mailserver.
- „Für den Mailserver ist noch kein Platz“: Er läuft nur auf dem ersten Server der Plattform, ein weiterer hilft also nicht. Pausiere eine App, die gerade niemand braucht, oder nutze einen anderen Mailserver.
- Mails von außen kommen nicht an, oder Mailprogramme außerhalb des Büros können sich nicht verbinden: Frag Ops „Warum kommen unsere Mails nicht an?“. Es prüft von außen, welche Ports erreichbar sind, und sagt bei jedem, was ihn sperrt: eine Firewall auf dem Weg (dann öffnest du ihn in deiner Firewall oder deinem Router oder bittest deinen Hoster darum), ein Router, der den Port nicht an den Server weiterleitet, oder der Mailserver selbst. Die tägliche Prüfung tut dasselbe und warnt dich.
- Es braucht eine Person mit einer echten Mailadresse außerhalb der Domain der Plattform: Gib zuerst einer Person so eine Adresse ([Eine Person hinzufügen](https://get.eigen-platform.com/docs/de/guide/people.md)).
- **Prüfen und speichern** scheitert: Die Meldung ist die Antwort des Servers. Prüfe Server, Port und TLS (587 ohne Haken, 465 mit), den Zugang, und ob der Absender zum Konto gehört.
- Die Adresse des Servers steht auf einer Sperrliste: Finde, was Spam verschickt hat (ein gehacktes Konto, eine App mit einem unsicheren Zugang, ein altes offenes Relay), und bitte die Liste dann, sie zu entfernen. Die Station **Sperrlisten** unter **Zustellung** verlinkt die Suchseite der Liste. Solange die Plattform darauf steht, hält sie jeden Absender an, der mehr als üblich verschickt.
- „Mails von außen warten beim Absender“: Der letzte Export eines Umzugs hat sie angehalten, damit keine Mail zurückbleibt ([Den Server wechseln oder ganz aufhören](https://get.eigen-platform.com/docs/de/guide/move-or-leave.md)). Bleibst du, klicke auf **Mails wieder annehmen**.
- „Mails von ... sind angehalten“ in deinem Eingang: Die Plattform hat einen Absender gestoppt, der viel mehr als üblich verschickt hat oder von dem viel zurückkam. Seine Mails warten, nichts ist verloren. Auf der Seite Mail steht er oben unter **Wartet auf dich**: Klicke auf **Senden lassen**, wenn es gewollt war, oder auf **Postfach sperren**, wenn jemand es übernommen hat ([Wie sich die Plattform schützt](https://get.eigen-platform.com/docs/de/guide/protection.md)).
- Ein Newsletter oder Shop verschickt mehr als 100 Mails in der Stunde oder 500 am Tag: Der Rest wartet und geht später. Klicke unter **Wer sendet** auf den Absender (oder auf **Anderer Absender** bei einer Adresse, die heute nichts verschickt hat), sag, wie viele seine Mails bekommen, und klicke auf **Limit setzen**. **Wie alle** nimmt es wieder weg.
- Gerade geht eine falsche Mail hinaus: Klicke unter **Wer sendet** auf den Absender und dann auf **Absender stoppen**. Seine Mails warten, bis du auf **Senden lassen** klickst. Mails an ihn kommen weiter an.
- Eine Warnung zur MTA-STS-Richtlinie: Die der Mail-Domain nennt andere Mailserver, während MX auf die Plattform zeigt. Absender, die sich daran halten, lehnen die Mail ab. Ändere ihre `mx`-Zeilen oder entferne sie.

## Details

Das sind die Einträge unter **Einträge** bei **Zustellung**, jeder mit **Eingetragen**, **Fehlt** oder **Nicht geprüft**, wenn das DNS nicht geantwortet hat (die nächste Prüfung sieht wieder nach).

- SPF, TXT bei `cloud.example.com`: `v=spf1 ip4:<the server's address> -all`. Ergänze `ip4:<address>` in einem vorhandenen: Ein zweiter SPF-Eintrag macht beide ungültig.
- DKIM, TXT bei dem Selektor aus der Liste, gefolgt von `._domainkey.cloud.example.com`: `v=DKIM1; k=rsa; p=<the key>`.
- DMARC, TXT bei `_dmarc.cloud.example.com`: `v=DMARC1; p=quarantine`.
- A bei `mail.cloud.example.com`, auf die Adresse des Servers. Meist deckt ihn der Wildcard-Eintrag aus der Installation ab. Mail läuft nur über IPv4: Andere Mailserver, die zuerst den AAAA-Eintrag des Wildcards versuchen, machen über IPv4 weiter.
- PTR, nur beim Hoster (auf der Seite des Servers, in den Netzwerkeinstellungen bei der IP-Adresse, als Reverse DNS, rDNS oder PTR). Empfänger prüfen, ob Name und Adresse zueinander führen.
- MX bei `cloud.example.com`: `10 mail.cloud.example.com`. Nur für Postfächer, nicht zum Verschicken.

- Die Prüfung von Port 25 braucht eine Person mit einer Adresse außerhalb der Domain der Plattform, bei einer Domain, die Mail annimmt. Sie verschickt keine Mail. Mit eigener Mail-Domain ist der Absender `cell@` diese Domain.
- Was eine Ablehnung heißt: „nimmt diesen Namen oder das Passwort nicht an“ ist der Zugang (manche Anbieter verlangen ein App-Passwort, das du in den Einstellungen des Postfachs erstellst); „antwortet nicht“ ist der Server oder sein Port; „darf nicht als ... senden“ ist ein Absender, der nicht zum Zugang gehört.
- Ein anderer Server: Port 587 mit STARTTLS (ab Werk) oder 465 mit TLS von Anfang an. Ein Server ohne TLS wird abgelehnt. Ein leeres Passwort beim Ändern behält das alte, wenn Server und Anmeldename gleich bleiben.
- Die tägliche Prüfung, nach einer neuen Mail-Domain oder Adresse innerhalb einer Stunde, sieht nach Einträgen, die nicht mehr antworten, der MTA-STS-Richtlinie (keine zu haben, ist in Ordnung), dem Zertifikat (die Plattform erneuert es, eine Warnung heißt, dass es nicht geklappt hat) und den Sperrlisten, die du eingeschaltet hast ([Wie sich die Plattform schützt](https://get.eigen-platform.com/docs/de/guide/protection.md)). Ist keine eingeschaltet, prüft sie keine und sagt es: Sieh den Server dann selbst bei [Spamhaus](https://check.spamhaus.org/) oder [SpamCop](https://www.spamcop.net/bl.shtml) nach. Die Station **Sperrlisten** verlinkt beide mit der Adresse des Servers. Eine Liste, die nicht geantwortet oder die Plattform abgewiesen hat, gilt nie als sauber: Sieh dort selbst nach.
- Die Prüfung von außen braucht den Namensdienst (Einstellung CELL_NAMES_URL): Er verbindet sich zurück zur Adresse der Plattform auf 25, 465 und 993 sowie 80 und 443, so wie jeder Mailserver oder Mensch im Internet, und liest die Begrüßung des Mailservers. Antwortet nichts, ist eine Firewall auf dem Weg. Lehnt eine Adresse ab, nimmt dort nichts den Port an. Agenten prüfen sofort mit `checkOutsidePorts`.
- Die Limits jedes Absenders, die angehaltenen, die größten von heute und die Mails der Plattform an jedem der letzten 14 Tage (gesendet, zurückgekommen, empfangen, Spam; Tage nach UTC, und vor dem ersten gezählten Tag fehlen empfangen und Spam): `listMailSenders`. Das eigene Limit eines Absenders: `setSenderLimit`. Über einen angehaltenen entscheiden `releaseMailSender` und `lockMailSender`.
- Agenten lesen das alles mit `getMail` und schlagen Einstellungen mit `setMail` vor. Du genehmigst sie und gibst das Passwort selbst ein: Agenten sehen es nie.
