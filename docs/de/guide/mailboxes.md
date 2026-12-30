> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Postfächer einrichten

Gib einer Person ihr eigenes Postfach, teile eine Adresse wie contact@ mit mehreren, verbinde Mailprogramme mit einem Passwort je Gerät, und erfahre, was beim Ausscheiden passiert.

Ein Postfach ist der eigene Posteingang einer Person auf der Plattform, unter `username@cloud.example.com`, oder auf der Domain deiner Firma, sobald ihr damit umgezogen seid ([Deine eigene Mail-Domain nutzen](https://get.eigen-platform.com/docs/de/guide/mail-domain.md)). Gelesen wird es in jedem Mailprogramm: Apple Mail, Outlook, Thunderbird oder dem auf dem Handy.

Bevor du anfängst: Du brauchst die Rolle Admin und den eigenen Mailserver der Plattform ([Den Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md)). Öffne außerdem einmal die eingehenden TCP-Ports 25, 465 und 993 in der Firewall deines Hosters und des Servers selbst und setze für Adressen auf `@cloud.example.com` den MX-Eintrag `cloud.example.com MX 10 mail.cloud.example.com`. Die eigene Domain der Firma kommt später ([Deine eigene Mail-Domain nutzen](https://get.eigen-platform.com/docs/de/guide/mail-domain.md)). Hostet jemand die Plattform für dich, sind die Ports schon offen. Eine Plattform hinter NAT, ohne eigene öffentliche Adresse, hat keine Postfächer.

## Ein Postfach erstellen

1. Öffne Mail, `https://console.cloud.example.com/mail`. Unter **Postfächer** steht bei jeder Person ohne Postfach **Erstellen**.
2. Klicke bei der Person auf **Erstellen**. Ihr Postfach öffnet sich. Das allererste startet den Mailserver der Plattform, das dauert bis zu zwei Minuten. Ein Hinweis auf der Seite sagt es, und das Postfach entsteht dann von selbst.
3. Gib an, wo das Passwort genutzt wird, etwa `Phone`, und klicke auf **Eins erstellen**.
4. Klicke auf **Kopieren** und trag das Passwort gleich im Gerät ein: Die Console zeigt es nur dieses eine Mal.
5. Füge im Mailprogramm von Hand ein Konto hinzu (IMAP):
   - Mailadresse und Anmeldename: die vollständige Adresse der Person. Passwort: das Mail-Passwort.
   - Eingang (IMAP): `mail.cloud.example.com`, Port 993, SSL/TLS.
   - Ausgang (SMTP): `mail.cloud.example.com`, Port 465, SSL/TLS, Anmeldung mit Passwort.

Ergebnis: Unter **Postfächer** zeigt ein Balken, wie viel Mail jedes enthält. Klicke auf eines, um es mit der Person, den Apps, die es öffnen, und seinen Mail-Passwörtern zu sehen. Mails kommen an, sobald der MX-Eintrag auf den Server zeigt.

Tipp: Erstelle je Gerät ein eigenes Mail-Passwort, dann genügt bei einem verlorenen Handy ein Klick. Unter **Mail-Passwörter** beendet **Löschen** eines, und dieses Gerät ist sofort draußen.

Auch die Mails der Plattform selbst, etwa Warnungen, gehen in das Postfach, wenn die Person keine andere Adresse hat. Wer eine andere angegeben hat, wechselt in den Einstellungen mit **Mein Postfach nehmen** ([Den Agenten sagen, wie du es magst](https://get.eigen-platform.com/docs/de/guide/agents-and-you.md)).

## Mail in den Apps der Plattform

Eine App auf der Plattform mit einem Mailprogramm darin, etwa ein Office-Paket, kann das Postfach jeder Person von selbst öffnen: Die Person meldet sich in der App mit ihrem Firmenkonto an, und ihr Postfach ist da. Ein Mail-Passwort muss dafür niemand erstellen oder einfügen.

- Installierst du so eine App, steht dort **Liest und verschickt Mails für alle, die sie nutzen, in deren eigenen Postfächern hier**. Das wartet auf die Genehmigung eines Admins, auch wenn ein Agent sie installiert.
- Die App öffnet nur das Postfach der angemeldeten Person und die geteilten, die sie mitliest, und nur, solange sie hier eines hat und ihr Konto aktiv ist. Wer keines hat, sieht in der App auch keines. Manche dieser Apps laufen auch auf einer Plattform ohne eigenen Mailserver. Dort verbindet jede Person in der App ein Mailkonto, das sie woanders hat.
- Öffne ein Postfach, um unter **Apps, die es öffnen** zu sehen, welche Apps es erreichen. Dasselbe zeigt die Seite der App: Klicke unter **So ist sie eingerichtet** auf **Mail** und sieh unter **Persönliche Postfächer** nach.
- Sperrst oder entfernst du eine Person oder ihr Postfach, verliert die App es innerhalb von etwa 6 Minuten, wenn das Token ihrer Anmeldung abläuft. Fragt eine App in diesen Minuten, kann ein entferntes Postfach leer wieder entstehen. Die Plattform nimmt es innerhalb einer Viertelstunde wieder weg.

## Eine Adresse mit mehreren teilen

Ein geteiltes Postfach ist eine Adresse wie `contact@cloud.example.com`, die mehrere lesen und beantworten. Alle melden sich mit dem eigenen Konto an, im eigenen Mailprogramm und in den Apps der Plattform: Niemand teilt ein Passwort, und nimmst du eine Person heraus, bleibt für die anderen alles gleich.

1. Klicke unter **Geteilte Postfächer** auf **Neu ›** (oder **Eins erstellen**), gib die Adresse ein, etwa `contact`, und wie alle sie nennen, etwa `Contact`, und klicke auf **Erstellen**. Hat ein Konto wie `contact` schon ein Postfach, öffne stattdessen dieses unter **Postfächer** und klicke auf **Teilen**, dann auf **Ja, Postfach teilen**: Jeder Ordner und jede Mail bleibt, Mails kommen weiter unter allen seinen Adressen an, und seine Mail-Passwörter enden. Ein großes Postfach braucht eine Weile, die Person nutzt es weiter, bis die Adresse übergeht.
2. Wähle unter **Wer mitliest** eine Person und klicke auf **Hinzufügen**. Kreuze **Antwortet auch** an, wenn sie unter der geteilten Adresse antwortet. Hinzufügen kannst du nur, wer hier ein eigenes Postfach hat.
3. Mit dem Schalter neben einer Person legst du fest, ob sie unter der geteilten Adresse antwortet oder nur liest. **Entziehen** beendet den Zugriff sofort.

Ergebnis: Innerhalb von Sekunden erscheint das geteilte Postfach im Mailprogramm der Person unter **Shared Folders** und dann der Adresse, mit eigenem Posteingang, Gesendet und den anderen Ordnern. Um als `contact@cloud.example.com` zu antworten, fügt die Person diese Adresse ihrem eigenen Konto als Absender hinzu (als Identität oder Alias in Apple Mail, Outlook oder Thunderbird), sonst ändert sich im Programm nichts. In den Apps der Plattform mit einem Mailprogramm steht es neben dem eigenen Postfach.

Achtung: **Postfach entfernen** löscht jede Mail darin endgültig, und Mails dorthin kommen zurück.

- Sperrst oder entfernst du eine Person, liest und sendet sie aus keinem geteilten Postfach mehr. Entsperrst du sie, liest sie wieder mit. Setzt du ihren zweiten Faktor zurück, enden ihre Mail-Passwörter, und ihre Mailprogramme haben keinen Zugriff mehr, bis sie ein neues hat.
- Das Konto, dessen Postfach geteilt wurde, etwa `contact`, behält keines und bekommt eine eigene neue Adresse: Die geteilte gehört niemandem allein, deshalb kann sie auch keine Person bekommen. Meldet sich niemand mit dem Konto an, sperre oder entferne es.

## Eine App ein geteiltes Postfach beantworten lassen

Manche Apps lesen und beantworten Mails selbst, auch nachts: ein Helpdesk, der `contact@cloud.example.com` beantwortet, oder die Buchhaltung, die Rechnungen annimmt.

1. Öffne unter **Geteilte Postfächer** die Adresse.
2. Klicke unter **Antwortet von selbst** neben der App auf **Antworten lassen**. Dort stehen nur Apps, die dafür gemacht sind.
3. Mit dem Schalter neben der App legst du fest, ob sie unter der geteilten Adresse antwortet oder nur liest. **Entziehen** beendet es sofort.

Ergebnis: Innerhalb von Sekunden liest die App, was dort ankommt. Die Mails bleiben im Postfach, und wer es mitliest, tut es weiter im eigenen Mailprogramm.

Achtung: Alle, die die App öffnen dürfen, sehen darin diese Mails.

Tipp: Sag den Agenten „Lass den Helpdesk contact@ beantworten“. Sie tun es mit `setSharedMailboxApp`.

Noch keine App dafür? Eigen Service aus dem Katalog schreibt die Antworten und zeigt zu jeder Angabe die Quelle. Du klickst auf Senden, bis du es ein Thema allein beantworten lässt. Es fragt beim ersten Öffnen nach der Adresse und verbindet sie, die Schritte oben entfallen dann.

## Wenn jemand geht

- Die Person sperren: Alle ihre Mail-Passwörter enden sofort, und neue lassen sich nicht erstellen. Postfach und Mails bleiben, sein Balken wird grau, und dort steht, dass die Person gesperrt ist. Entsperre sie und erstelle neue Passwörter.
- Die Person entfernen: Ihre Passwörter enden, Postfach und Mails bleiben mit grauem Balken, bis du das Postfach entfernst.
- Ihre Mails für die Nachfolge behalten: Öffne das Postfach, klicke auf **Teilen** und dann auf **Ja, Postfach teilen**, und füge die neue Person unter **Wer mitliest** hinzu.
- Das Postfach entfernen: Öffne es, klicke auf **Entfernen** und noch einmal auf **Entfernen**.

Achtung: Ein Postfach zu entfernen, löscht jede Mail darin endgültig, und Mails dorthin kommen zurück. Tu es erst, wenn niemand sie mehr braucht oder die Person sie exportiert hat.

## Gut zu wissen

- Mail an `postmaster@cloud.example.com` und `abuse@cloud.example.com` erreicht die Postfächer der Admins. Die Zeile **postmaster@ und abuse@** unter **Postfächer** sagt, wie viele es sind. Hat kein Admin eines, sagt sie, dass die Mail niemanden erreicht und abgelehnt wird: Gib einem Admin ein Postfach.
- Alle Postfächer werden jede Nacht ins Backup-Ziel gesichert, ohne eines gibt es kein Backup der Mails. Wiederhergestellt werden immer alle, nie eines: Wähle unter **Backup der Mails** die Nacht und klicke auf **Wiederherstellen**. Der Klick startet es sofort, und Mails nach dieser Nacht gehen verloren.

## Wenn es nicht klappt

- Eine App zeigt kein Postfach: Die Person hat hier keines, oder **Mail** auf der Seite der App sagt unter **Persönliche Postfächer**, warum sie keines erreicht. Erstelle es, und die Person meldet sich in der App neu an.

- „Für den Mailserver ist noch kein Platz“: Der erste Server hat zu wenig Arbeitsspeicher dafür. Die Meldung sagt, wie viel fehlt und was Platz schafft.
- Mails an ein Postfach kommen nicht an: Der MX-Eintrag fehlt, der eingehende Port 25 ist geschlossen, oder das Postfach gibt es nicht. Die Rückmeldung an den Absender sagt, was davon.
- Ein Mailprogramm meldet einen falschen Zugang: Nimm die vollständige Adresse als Anmeldenamen und ein Mail-Passwort aus dem Postfach, nicht das Passwort des Firmenkontos. Wurde die Person gesperrt oder das Passwort gelöscht, erstelle ein neues.
- An einem Ort kann sich niemand verbinden, woanders schon: Ein Gerät dort hat immer wieder ein altes Mail-Passwort versucht, deshalb lehnt der Mailserver diese Adresse eine Stunde lang ab. Danach geht es von selbst wieder. Finde das Gerät und gib ihm ein neues Passwort. Ist der Ort dein Büro, trag seine Adresse einmal ein, dann passiert es nicht mehr ([Wie sich die Plattform schützt](https://get.eigen-platform.com/docs/de/guide/protection.md)).
- „In dieses Postfach passt kein weiteres Mail-Passwort“: Es hat schon fünf, mehr gehen nicht. Lösche eines, das niemand mehr nutzt.
- Ein Mailprogramm kann sich gar nicht verbinden: Port 465 (Senden) oder 993 (Lesen) ist in einer Firewall geschlossen, oder `mail.cloud.example.com` zeigt nicht auf den Server. Teste es von einem anderen Computer (Details).
- Ein Mailprogramm warnt wegen des Zertifikats: `mail.cloud.example.com` zeigt noch nicht auf den Server (die Plattform bekommt ihr Zertifikat, sobald das DNS antwortet), oder sie nutzt selbst signierte Zertifikate, die Mailprogramme ablehnen.
- Andere finden die Mails der Person im Spam: siehe [Den Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md).
- Ein Postfach lässt sich wegen eines Konflikts nicht erstellen: Die Person hat schon eines, der Benutzername ist die Adresse einer App, oder eine entfernte Person mit diesem Namen hat ein Postfach hinterlassen, das die neue nicht nutzen kann. Entferne das zuerst.
- Eine Person kann kein Postfach bekommen: Ihr Benutzername ist für den Mailserver reserviert oder als Adresse nicht möglich (Details).
- Ein geteiltes Postfach erscheint nicht im Mailprogramm: Die Person hat hier kein eigenes oder ist gesperrt, das steht in ihrer Zeile unter **Wer mitliest**. Oder das Programm zeigt nur abonnierte Ordner: Abonniere die geteilten in den Einstellungen des Kontos.
- Mail als die geteilte Adresse wird mit „Only the people allowed to send as“ abgelehnt: Der Schalter neben der Person unter **Wer mitliest** ist aus. Auch wer als die Adresse einer anderen Person sendet, wird abgelehnt.
- Ein Postfach „ließ sich nicht in ein geteiltes umwandeln“: Es funktioniert wie zuvor, keine Mail ist verloren. Klicke noch einmal auf **Ja, Postfach teilen**, schon Kopiertes wird nicht doppelt kopiert. Ist es „noch nicht ganz geteilt“, warte ein paar Minuten: Die Plattform macht es von selbst fertig.
- **Neu ›** scheitert, weil der Name jemandem gehört: Eine Person hat diesen Benutzernamen. Teile stattdessen ihr Postfach, oder nimm eine andere Adresse.

## Details

- Prüfe die Ports von einem anderen Computer aus, nicht vom Server: `nc -vz mail.cloud.example.com 25` antwortet mit succeeded oder open (genauso für 465), und `openssl s_client -connect mail.cloud.example.com:993 -quiet` zeigt die Begrüßung. Die Seite Adressen führt sie unter **Von außen** auf, **Jetzt prüfen** prüft sie neu.
- **Postfächer** nennt den genauen Server und die Ports. Der Server bleibt `mail.cloud.example.com`, auch bei eigener Mail-Domain.
- Ein Benutzername besteht aus Kleinbuchstaben, Ziffern, Punkten, Unterstrichen und Bindestrichen. Für den Mailserver reserviert: `postmaster`, `abuse`, `admin`, `administrator`, `hostmaster`, `webmaster`, `cell` und ein paar mehr.
- Mailprogramme bekommen nie das Passwort des Firmenkontos: Die Anmeldung mit zweitem Faktor würde in ihnen nicht funktionieren. Steht bei einem Postfach unter **Mail-Passwörter** **Noch keine**, ist kein Mailprogramm mit Passwort angemeldet.
- Eine App der Plattform meldet sich am Postfach mit dem Token der Person an (OAUTHBEARER), und das enthält den Zugriff auf Mail nur, wenn sie ein Postfach hat. Nach einem Neustart der Plattform funktioniert das etwa eine Minute später als die Anmeldung selbst, Mail-Passwörter funktionieren sofort.
- Den zweiten Faktor einer Person zurückzusetzen, beendet auch ihre Mail-Passwörter. Passwörter enden innerhalb von Sekunden, bei beschäftigtem Mailserver mit einem neuen Versuch alle 30 Sekunden. Solange zeigt `getMailRevoking`, wessen noch warten.
- Mail bleibt auf der Plattform, nichts wird nach außen weitergeleitet, außer dass `abuse@` auch Admins ohne Postfach an ihrer Adresse außerhalb erreicht (ein strenger Empfänger legt es vielleicht in den Spam). `postmaster@` verlässt die Plattform nie: Zertifizierungsstellen schreiben dorthin, um die Domain zu bestätigen.
- Eine App, die Mails verschickt, hat ein eigenes Konto, das nie unter den Postfächern steht und nie die Adresse einer Person hat ([Deine eigene Mail-Domain nutzen](https://get.eigen-platform.com/docs/de/guide/mail-domain.md)).
- Die Postfächer werden jede Nacht gegen 02:30 Uhr in der Zeitzone der Plattform kopiert, ab der Nacht nach dem Start des Mailservers, und eine Stunde später hochgeladen. Ändert sich die Zeitzone, folgt die Kopie innerhalb von etwa 10 Minuten. **Backup der Mails** auf der Seite Mail zeigt das letzte oder seinen Fehler, nach 26 Stunden ohne eines bekommen die Admins eine Warnung.
- Ein geteiltes Postfach ist ein Gruppenkonto auf dem Mailserver. Wer dazugehört, sieht es im geteilten IMAP-Bereich unter `Shared Folders/<address>/INBOX`, mit allen Rechten an seinen Ordnern, mit einem Mail-Passwort genauso wie mit dem Token der Apps. Gesendet wird über Port 465 mit dem eigenen Zugang und der geteilten Adresse als Absender. Bei allen anderen lehnt der Server das ab.
- Wer jedes geteilte Postfach liest und dort sendet, steht auf der Plattform und gilt auf dem Mailserver sofort und jede Minute neu. Eine Änderung von Hand auf dem Mailserver hält also nicht.
- Agenten lesen die Einstellungen und Einträge mit `getMail`, ändern aber keine Postfächer. Skripte nutzen `createMailbox`, `createMailPassword`, `removeMailPassword` und `removeMailbox`, zum Lesen `listMailboxes`. Für geteilte: `createSharedMailbox`, `shareMailbox`, `setSharedMailboxPerson`, `removeSharedMailboxPerson` und `removeSharedMailbox`. `listMailboxes` führt sie unter `shared` auf.
