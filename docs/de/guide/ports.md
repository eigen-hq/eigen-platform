> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Einen Port für eine App öffnen

Öffne einen Port für eine App, die mehr als das Web braucht, etwa Anrufe, einen Spieleserver oder einen Git-Client, und sieh, ob auch eine Firewall vor der Plattform angepasst werden muss.

Browser erreichen eine App unter ihrer Webadresse, `https://<name>.cloud.example.com`. Manche brauchen mehr: ein Videoanruf UDP-Ports, ein Spieleserver seinen eigenen, ein Git- oder Mailprogramm ebenfalls einen. Ein Admin öffnet jeden bewusst, denn ein Port umgeht die Anmeldung der Plattform.

## Die Ports einer App ansehen

1. Öffne Apps, `https://console.cloud.example.com/apps`, und klicke auf die App.
2. Klicke unter **So kommt man hinein** auf **Adresse** und sieh unter **Weitere Ports** nach.

Jede Zeile zeigt, wofür der Port da ist, sein Protokoll (TCP oder UDP), die Nummer und den Zustand. Bei einem offenen kopierst du die Adresse für Clients mit Namen, `<the app's address>:<port>`. **Technische Details** zeigt die IP-Adresse der Plattform. Ein Name funktioniert auch weiter, wenn die Plattform auf eine andere Adresse umzieht, und jede eigene Domain der App geht genauso.

## Einen Port öffnen

1. Klicke unter **Weitere Ports** auf **Ports ändern**.
2. Gib den **Port** ein, wähle UDP oder TCP und schreib auf, **Wofür er da ist**. Klicke auf „Zur Liste hinzufügen“.
3. Lauscht die App innen auf einem anderen, öffne „Name, Port oder Dienst innen“ und fülle **Port innen** aus.
4. Klicke auf **Speichern**. Einen Port öffnen kann nur ein Admin.
5. Betreibt deine Firma den Server selbst? Dann öffne denselben Port auch an der Firewall deines Anbieters, das kann die Plattform nicht für dich tun. Hostet jemand die Plattform für dich, tust du nichts: Sie meldet es dort, und der Port wird durchgelassen.

Ergebnis: Ist die Änderung durch, steht der Port auf offen. Bei einer gehosteten Plattform dauert es noch ein paar Minuten, bis der Anbieter ihn durchlässt. Gib den Clients Adresse und Port.

## Anrufe

Video- und Sprachanrufe brauchen Hilfe, wenn jemand hinter einem strengen Netz sitzt: einen TURN-Server. Die Plattform betreibt einen für alle ihre Apps, pro Anruf musst du nichts tun. Damit eine App Anrufe bekommt, schalte „Anrufe“ in ihren Einstellungen ein: bei der Installation oder bei einer laufenden App oben auf ihrer Seite unter **Einstellungen**. Auch ihr Manifest kann es angeben.

Ein Anruf mit mehr als etwa 8 Personen braucht einen Anrufserver, denn Browser können dann nicht mehr jedes Video an alle schicken. Bringt eine App in ihrem Manifest einen mit, bekommt sie ihren eigenen, den die Plattform betreibt, aktualisiert und repariert. Ein Admin genehmigt ihn einmal, weil er zwei Ports öffnet. Keine andere App kommt in ihre Anrufe.

1. Öffne Apps, `https://console.cloud.example.com/apps`, und klicke auf die App.
2. Klicke unter **So ist sie eingerichtet** auf **Anrufe**.
3. Das Bild zeigt die Personen, den Anrufserver und die App und ob die Verbindung zwischen Personen und Server steht.
4. Der Satz darunter sagt, wie weit Anrufe kommen, gemessen an der Adresse der Plattform, und was zu tun ist: bei einer gehosteten nichts, sonst die zwei Ports an der Firewall deines Anbieters öffnen oder am Router davor weiterleiten. Die Zeilen darunter zeigen, wohin sich Browser verbinden, und die Ports für Bild und Ton über UDP und TCP mit ihrem Zustand.

Die Übersicht zeigt den Anrufserver auf dem Server, auf dem er läuft, mit einem Punkt, der orange wird, solange er nicht antwortet.

## Verschlüsselung an den Ports

Manche Apps verschlüsseln die Verbindungen an ihren Ports selbst, etwa ein Mail-, Chat- oder Datenbankserver. Sie brauchen ein Zertifikat, dem die Geräte für den eingetippten Namen vertrauen. Schalte „Verschlüsselung an den Ports“ in den Einstellungen der App ein: bei der Installation oder bei einer laufenden oben auf ihrer Seite unter **Einstellungen**. Wo Zertifikat und Schlüssel liegen, liest die App aus `TLS_CERT_FILE` und `TLS_KEY_FILE`. Klicke dort auf **Ändern**, wenn sie andere Variablen liest.

Ergebnis: Unter **Weitere Ports** steht, für welche Namen das Zertifikat gilt: die Adresse der App hier und jede eigene Domain, die erreichbar ist. Die Plattform erneuert es von selbst und startet die App dann neu. Bis das erste da ist, wartet die App, und die Zeile sagt, warum.

## Was an der Firewall offen sein muss

Nur wenn deine Firma den Server selbst betreibt. Hostet jemand die Plattform für dich, hält der Anbieter das alles offen.

Erlaube an der Firewall deines Anbieters, für den Server mit der Adresse der Plattform, eingehend:

- TCP 80 und 443, für das Web und Zertifikate.
- UDP und TCP 3478 und UDP 49152 bis 49407, für Anrufe.
- UDP 41478, für Geräte, die dem Netz der Plattform beitreten.
- TCP 22 nur von deiner eigenen Adresse, für die Verwaltung.
- TCP 25, 465 und 993 nur, wenn die Plattform Postfächer betreibt ([Den Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md)).
- Jeden Port, den du für eine App geöffnet hast, mit demselben Protokoll.
- Die Ports für Bild und Ton jedes Anrufservers, TCP und UDP, ab 7881: **Anrufe** auf der Seite der App nennt sie.

Öffne 6443 und 51820 nicht ins Internet: Sie sind für die Server der Plattform untereinander.

## Wenn es nicht klappt

- Ein Port ist blockiert: Lies die Meldung in der Zeile. Eine andere App oder der Server selbst belegt ihn. Nimm eine andere Nummer oder beende das andere Programm.
- Ein Port auf einer gehosteten Plattform wird länger als eine halbe Stunde nicht offen: Die Zeile sagt, seit wann der Anbieter im Verzug ist. Die Plattform fragt weiter. Schreib dem Support des Anbieters.
- Ein Port ist offen, und ein Client kommt trotzdem nicht durch: Die Firewall deines Anbieters oder ein Router davor lässt ihn nicht durch.
- Anrufe verbinden sich, haben aber weder Bild noch Ton: Die Ports für Anrufe (3478, 49152 bis 49407) sind bei deinem Anbieter nicht offen.
- Große Anrufe klappen nicht, kleine schon: Die Ports des Anrufservers sind bei deinem Anbieter nicht offen oder am Router nicht weitergeleitet. **Anrufe** auf der Seite der App sagt, welche und wo. Klappt es dann nicht, frag dort den Agenten.
- Die Adresse der Plattform liegt in deinem eigenen Netz: Dort kann man an Anrufen teilnehmen, aus dem Internet niemand. Leite die zwei Ports von einer öffentlichen Adresse weiter, oder betreibe die Plattform auf einem Server mit öffentlicher Adresse.
- Ein Port steht auf „Nur intern“, oder eine App mit Anrufen wartet: Die Plattform hat keine eigene Adresse nach außen, etwa wenn sie nur lokal läuft.
- Eine persönliche App oder eine Kopie kann keine Ports öffnen. Mach eine persönliche zuerst zur App der Firma ([Eine App nur für dich nutzen](https://get.eigen-platform.com/docs/de/guide/personal-apps.md)).

## Details

- Zustände: offen; nur intern (nur von innen erreichbar, unter `port-<name>.app-<app>:<port>`); wird geöffnet; blockiert (der Server lauscht dort, eine andere App hat ihn, er würde die Anmeldung vor dem Webport der App umgehen, oder der Dienst der App nutzt den Namen schon); angefragt (wartet auf Genehmigung); wird geschlossen. Bei einer gehosteten Plattform wird ein Port geöffnet, bis der Anbieter ihn durchlässt.
- Ein Port hat einen Namen, vorgeschlagen etwa als `udp-7882`: höchstens 15 Zeichen, Kleinbuchstaben, Ziffern und Bindestriche. **Dienst** wählt bei einer Chart-App mit mehreren den richtigen. Eine Änderung, die nur einen Port schließt oder neu beschreibt, folgt der üblichen Genehmigung der App.
- Höchstens 16 Ports pro App, keine Bereiche. Die Liste ist immer die ganze, und eine Änderung ersetzt sie. Deshalb nimmt die Console keine zweite an, solange eine wartet. Einen Port gibt es pro Plattform und Protokoll nur einmal.
- Eine App kann weder die Ports der Dienste der Plattform nehmen (TCP 25, 80, 443, 465, 993 und 3478, UDP 3478, 41478 und 49152 bis 49407) noch die der Server (30000 bis 32767, SSH, der Cluster). Ports aus einem Manifest werden geprüft, bevor jemand sie genehmigt.
- Braucht eine App statt eines Ports einen weiteren Namen (einen zweiten im Web, einen TLS-Stream), bekommt sie bis zu 4 unter **Adressen**, jeden mit Zertifikat und von einem Admin genehmigt. Eine App hinter der Anmeldung der Plattform hat keine. Jeder kann einen eigenen Namen haben ([Eine App unter deiner eigenen Domain](https://get.eigen-platform.com/docs/de/guide/app-domain.md)).
- Das Zertifikat der App ist nur lesbar eingebunden unter `/etc/cell/tls` (`tls.crt` und `tls.key`). Eine persönliche App hat keines.
- Der TURN-Server antwortet unter `turn.cloud.example.com` auf 443 (TLS) und auf 3478 und leitet über UDP 49152 bis 49407 weiter. Er tut das nur zu Gegenstellen im Internet und zur eigenen Adresse der Plattform, nie zu ihren anderen Servern oder privaten Netzen, und hat kein TCP-Relay. Jede App bekommt ihren eigenen Schlüssel, der mit ihr verschwindet, und gibt den Personen kurzlebige Zugangsdaten. Betreibe an der Adresse der Plattform keinen unverschlüsselten UDP-Dienst: Vor weitergeleiteten Anrufen schützt ihn die Firewall des Anbieters nicht mehr.
- Hinter einem Router, der Ports eins zu eins weiterleitet, nennt die Plattform für Anrufe und in der Zeile eines Ports ihre öffentliche Adresse.
- Der Anrufserver einer App ist LiveKit. Browser erreichen ihn unter `wss://sfu-<app>.cloud.example.com`, Bild und Ton über die Adresse der Plattform, TCP und UDP auf einer eigenen Portnummer, der ersten freien ab 7881. Er gibt den Personen Zugangsdaten für den TURN-Server der Plattform und meldet der App, was in Räumen und mit Teilnehmenden passiert. Er speichert keine Daten, hat also kein Backup. Kommt ein Update nicht hoch, geht er auf die Version zurück, die lief.
