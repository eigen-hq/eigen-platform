> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Wie sich die Plattform schützt

Was die Plattform von selbst gegen Angriffe aus dem Internet und gegen Spam oder Überlastung von innen tut, und was du entscheidest.

Jede Plattform, die aus dem Internet erreichbar ist, wird binnen Stunden von Bots abgesucht. Deine hält sie von selbst fern. Und sie sorgt dafür, dass ihre eigenen Apps und Postfächer niemandem schaden, falls jemand eines übernimmt. Alles davon ist von Anfang an eingeschaltet, einstellen musst du nichts. Entscheiden musst du nur, wenn die Plattform etwas zurückhält, das gewollt sein könnte, etwa einen Newsletter.

## Was hereinkommt

- Sperren: Die Plattform achtet auf jede Anfrage an ihre Adressen. Eine Adresse, die nach Schwachstellen sucht (`/wp-login.php`, `.env`, bekannte Angriffe), Passwörter rät oder viel schneller blättert, als jemand liest, wird von selbst 4 Stunden abgewiesen. Der Besucher sieht eine Seite, die sagt, warum.
- Mail: Der Mailserver weist eine Adresse nach 100 falschen Passwörtern am Tag eine Stunde lang ab, und einen Tag lang, wenn sie den Server abtastet oder Postfächer errät. Die eigenen Apps und die Adressen deines Büros weist er nie ab.
- Web-Firewall: Anfragen, die bekannte Schwächen von Web-Apps angreifen, werden gestoppt, bevor sie die App erreichen. Abgewiesen wird nur diese eine Anfrage, nicht der Besucher. Er liest, dass sie nicht durchging und was er tun kann. Trifft es jemanden aus dem Team mit einem harmlosen Text, hilft es, sich neu anzumelden, eine Minute zu warten und ihn noch einmal zu senden. Was ein Programm an die Modelle, Tools oder Agenten der Plattform schreibt, geht in jeder Länge durch.
- Limits pro Besucher: Kostet eine Seite Geld oder Rechenleistung, etwa Sprache zu Text auf deiner Website, sagst du oder ein Agent in Worten, wie viel ein Besucher darf („höchstens 10 pro Minute und 100 am Tag, Aufnahmen bis 60 Sekunden“). Danach liest er, dass er warten soll. Die Seite der App zeigt das unter **Von wo**, **Wie viel**.
- Bei einem Angriff: Trifft ein Ansturm von Crawlern oder eine Flut eine App, schaltet ein Agent, die Plattform selbst oder du (**Von wo** auf der Seite der App) eine Besucherprüfung ein. Jeder Browser, und jeder Crawler, der sich als einer ausgibt, löst dann einmal unsichtbar eine kleine Rechenaufgabe, bevor er hineinkommt. Die meisten Anstürme enden dort. Du erfährst davon, und sie endet von selbst.
- KI-Funktionen: Jede App darf am Tag eine festgelegte Menge Modell-Tokens verbrauchen. Ein Skript, das die KI-Funktion einer App missbraucht, kommt dort nicht weiter, und ein Agent sieht nach, welche Seite es anzieht.

Nie gesperrt werden die eigenen Server, die Adressen deines Büros und eine Adresse, von der sich am letzten Tag jemand angemeldet hat. Eine neue Adresse zählt innerhalb einer Minute nach der Anmeldung dazu. Arbeit in der Console gilt nie als Crawlen, egal wie schnell jemand durch die Seiten geht. Ein ganzes Büro hinter einer Adresse merkt von alldem nichts.

## Listen für den Ruf von Absendern

Eingehende Mails werden nach Inhalt, SPF, DKIM, DMARC und auf Schadsoftware geprüft. Eine Reputationsliste ergänzt, was andere wissen: Adressen und Domains, die Spam verschicken. Die Plattform fragt keine, bis du eine einschaltest, denn die meisten Listen erlauben nur bestimmte Zwecke, und jede Frage geht nach außen. Lies die Bedingungen unten und schalte nur ein, was für deine Firma erlaubt ist. Dein Konto bei einer Liste kann mehr erlauben als die kostenlose Nutzung. Klicke unter Sicherheit bei **Schutzfunktionen** neben **Auskunft über Spam** auf **Liste**, wähle die Liste, lies ihre Bedingungen, trage ihren Schlüssel ein, falls sie einen braucht, und klicke auf **Einschalten**. Oder bitte einen Agenten: „Schalte Spamhaus mit unserem Schlüssel für den Data Query Service ein.“ Du genehmigst es und gibst den Schlüssel selbst ein.

- Spamhaus ZEN (`zen.spamhaus.org`, Adressen) und Spamhaus DBL (`dbl.spamhaus.org`, Domains): kostenlos nur für nicht kommerzielle Nutzung in kleinem Umfang und nie über einen öffentlichen DNS-Resolver, den Spamhaus abweist. Die Mails einer Firma sind kommerzielle Nutzung.
- Data Query Service von Spamhaus (`zen.dq.spamhaus.net`, `dbl.dq.spamhaus.net`): braucht den Schlüssel deines Spamhaus-Kontos. Das kostenlose Konto ist für nicht kommerzielle Nutzung in kleinem Umfang, für die Mails einer Firma braucht es ein bezahltes.
- SpamCop (`bl.spamcop.net`, Adressen): veröffentlicht keine Nutzungsbedingungen für die Liste. Lies die Seite, bevor du sie einschaltest.
- SURBL (`multi.surbl.org`, Domains): kostenlos für eine Organisation mit weniger als 1.000 Personen oder 250.000 Mails am Tag, nie für einen Anbieter, der Mails für andere filtert.
- URIBL (`multi.uribl.com`, Domains): kostenlos nur für nicht kommerzielle Nutzung mit weniger als 100.000 Abfragen am Tag.
- Jede andere Liste, die auf dem üblichen Weg antwortet (RFC 5782), geht auch: Nenne ihre Adresse. Ihre Bedingungen kennt die Plattform nicht, lies sie also vorher.

Steht die Adresse eines Absenders auf einer Liste, erhöht das den Spam-Wert einer Mail um 4, eine gelistete Domain darin um 4,5. Als Spam gilt eine Mail ab 5, ein Eintrag allein entscheidet also selten. Dieselben Listen werden bei der täglichen Mail-Prüfung auch nach der eigenen Adresse der Plattform gefragt.

## Was hinausgeht

- Limits für Mails: Jeder Absender verschickt höchstens 100 Mails pro Stunde und 500 am Tag. Der Rest wartet in der Warteschlange und geht später raus. Verloren geht nichts.
- Absender anhalten: Verschickt ein Postfach plötzlich viel mehr als sonst, kommen viele seiner Mails zurück, oder sendet es mehr, während die Plattform auf einer Sperrliste steht, wird es angehalten. Seine ausgehenden Mails warten, eingehende kommen weiter an. Du bekommst dazu eine einzige Nachfrage: Gib es frei, wenn es gewollt war (ein Newsletter), oder sperre das Postfach, wenn es jemand übernommen hat.
- Bandbreite: Jede App schickt höchstens 50 Mbit/s hinaus. So kann eine übernommene App andere nicht überfluten. Braucht eine App mehr, bekommt sie es unter **Von wo**, **Wie viel**. Für einen neuen Wert starten Apps neu, laufende übernehmen ihn deshalb im nächsten Zeitfenster für Updates, meist nachts. Eine einzelne App, die du unter **Von wo** änderst, übernimmt ihn sofort.
- Streuung: Eine App, die in einer Minute mehr als 1.000 Server im Internet anspricht, wird sofort vom Netz getrennt. Das tut nur, wer absucht oder überflutet, keine App bei ihrer Arbeit.

## Was du entscheidest

- Eine Adresse entsperren, die hinein soll: Klicke unter Sicherheit auf **Blockiert**, öffne, wer gerade blockiert ist, und klicke daneben auf **Zugriff erlauben** ([Sehen, ob du geschützt bist](https://get.eigen-platform.com/docs/de/guide/security.md)). Oder klicke neben **Wird nie blockiert** auf **Dein Büro** und füge dessen Adresse hinzu, dann wird sie nie abgewiesen.
- Einen angehaltenen Absender freigeben oder sperren, oder selbst einen anhalten: unter Mail ([Den Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md)).
- Einem Absender ein eigenes Limit geben, etwa einem Newsletter an 3.000 Personen im Monat: Klicke unter Mail auf den Absender.
- Einen Schutz lockern oder ausschalten: Klicke unter Sicherheit auf **Schutzfunktionen**. Dort siehst du eine Mauer um deine Server, mit einem Durchgang für jeden Schutz und dem Schalter darin. Was er aufhält, steht vor dem geschlossenen Durchgang und kommt durch den offenen. Ein Limit steht als Zahl daneben. Klicke auf den Namen, um zu lesen, was der Schutz tut. Bevor sich einer öffnet, sagt die Plattform in einfachen Worten, was schiefgehen könnte. **Rückgängig** schließt ihn wieder. Solange einer offen ist, ist er gelb, im Bild der Schichten klafft eine Lücke, und der Agent schlägt vor, ihn zu schließen. Betreibt ein Hosting-Anbieter deine Plattform, haben manche Schutzfunktionen eine Obergrenze von ihm und bleiben an.

Frag einen Agenten in deinen Worten, zum Beispiel „Warum sperrt die Plattform 203.0.113.7?“ oder „Unser Newsletter geht an jedem Ersten an 3.000 Leute“.

## Details

- Die Übersicht: `getProtection`, die Einstellungen: `setProtection` (der Aufruf eines Agenten ist ein Vorschlag, den ein Admin genehmigt). Die Felder: bans, appSec, communityBlocklist (die Liste der Angreifer aus der CrowdSec-Community, ab Werk aus), office, mailHour, mailDay, mailHold, bandwidth (Mbit/s), fanOut (Server pro Minute), aiDay (Tokens pro App und Tag), reputation (die Reputationslisten nach ihrer Zone, ab Werk keine) und reputationKey (der Schlüssel einer Liste, den nur eine Person einträgt; die Antwort sagt nur, ob einer gesetzt ist). 0 oder false schaltet eins aus, ein leeres reputation schaltet alle Listen aus.
- Reputationslisten: Der Mailserver übernimmt sie innerhalb von 10 Minuten, die tägliche Prüfung innerhalb einer Stunde. Eine Liste mit Schlüssel wird als `<address>.<key>.<zone>` gefragt. Ein Schlüssel gilt für alle Listen mit Schlüssel. Kommt eine dazu, muss er neu eingetragen werden, damit er nie an eine Liste geht, für die er nicht gedacht war. Eine Liste, die die Plattform abweist (öffentlicher Resolver, Limit überschritten, falscher Schlüssel), gilt als „antwortet nicht“, nie als unbedenklich.
- Sperren: `listBans` (Grund, Beleg, bis wann), `liftBan` (Admin). Erkannt werden Angriffe von CrowdSec auf der Plattform, eine Sperre dauert 4 Stunden. Die des Mailservers stehen nicht in dieser Liste. Sie enden von selbst, und die Adressen deines Büros (**Dein Büro** neben **Wird nie blockiert**) übernimmt er innerhalb von 10 Minuten.
- Web-Firewall: Sie liest das erste MiB einer Anfrage und bis zu 10.000 Werte darin. Eine mit mehr Werten weist sie mit `403` ab. Was an `models.<domain>`, `mcp.<domain>` und die A2A-Adressen der Agenten geht, liest sie nicht, dort wird der Schlüssel jedes Aufrufs geprüft. Eine Adresse, von der sich am letzten Tag jemand angemeldet hat, wird nicht geprüft.
- Limits für einzelne Pfade einer App: `setRouteLimits` (pro Minute, pro Tag, größter Upload). Ein engeres Limit eines Agenten gilt von selbst, ein lockereres wartet auf einen Admin, außer jemand hat in Worten darum gebeten („Nimm das Limit vom Wiki weg“). Ein Besucher, der länger pausiert als der Abstand zwischen zwei erlaubten Anfragen (bei 100 am Tag rund 15 Minuten), fängt wieder bei null an. Ein Skript, das weiter aufruft, bleibt gebremst.
- Besucherprüfung: `setUnderAttack` (ein oder aus, Pfade, Minuten; endet von selbst). Die eigene Regel der Plattform schaltet sie für eine Stunde ein, wenn eine App über fünf Minuten mehr als 50 Anfragen pro Sekunde und das Zehnfache des Üblichen bekommt.
- Mail: `listMailSenders`, `holdMailSender` (auch Agenten), `releaseMailSender`, `lockMailSender`, `setSenderLimit`.
- Bandbreite einer App: `setAppBandwidth`, 0 übernimmt den Wert der Plattform.
- Fluten, die schon die Leitung zur Plattform füllen, filtert der Hosting-Anbieter, bevor sie ankommen.
