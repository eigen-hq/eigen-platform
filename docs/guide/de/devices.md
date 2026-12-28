---
title: "Die Computer im Team verwalten"
summary: "Alle fügen ihren Computer mit einer einzigen Datei hinzu. Geräte zeigt dann, ob jeder sicher ist, installiert die Apps und Einstellungen der Firma und sperrt einen, der verloren ist oder dessen Person gegangen ist."
english: 6d847cd8d562
---

Geräte kümmert sich um die Computer, an denen gearbeitet wird. Die Seite zeigt, wem jeder gehört und ob er sicher ist, installiert die Apps der Firma, hält ihn aktuell und sperrt ihn, wenn er verloren ist oder die Person geht.

Heute können Computer mit Linux dazukommen: Ubuntu, Debian, Fedora und Verwandte. Macs, Windows-Computer, iPhones und Android-Handys noch nicht.

Die Funktion ist aus, bis ein Admin sie einschaltet. Bis dahin kommt kein Computer dazu, und was einer sendet, wird verworfen.

## Jemand hat den Computer verloren

Tu das zuerst, alles andere kann warten. Für deinen eigenen geht es von jedem anderen Computer aus, für alle anderen kann es ein Admin.

1. Öffne Geräte, `https://console.{{domain}}/devices`. Klicke bei deinem eigenen Computer auf **Verloren?**, bei einem anderen auf den Computer und dann auf **Als verloren melden**.
2. Klicke auf **Jetzt sperren**.

Ergebnis: Die Person ist sofort überall abgemeldet, auch am Handy, denn niemand kann sagen, welche Anmeldung auf diesem Computer liegt. Auf ihren anderen Geräten meldet sie sich neu an, Mailprogramme brauchen ein neues Passwort. Eine Mail sagt ihr, warum und was zu tun ist. Der Computer sperrt sich, sobald er an und online ist: Wer angemeldet ist, fliegt raus, niemand kommt mehr hinein, und auf dem Bildschirm steht, dass er als verloren gemeldet ist.

- Ist er aufgetaucht, klicke auf den Computer und dann auf **Er ist wieder da**. Er entsperrt sich innerhalb einer Minute, sobald er an ist.
- Wer keine Rolle hat, macht beides auf der Startseite, `https://start.{{domain}}/computer`: Ein Schieber auf der Rückseite des Computers sperrt ihn, Zurückschieben entsperrt ihn. Die Mail führt dorthin. Ein neues Passwort für ein Mailprogramm gibt es von einem Admin.
- Kommt er nicht zurück, klickt ein Admin auf ihn und auf **Alles darauf löschen**, tippt den Namen ein und klickt auf **Endgültig löschen**. Alles darauf ist weg, sobald er an und online ist, auch die eigenen Dateien der Person. Nichts holt sie zurück. Ist die Festplatte verschlüsselt, eilt es nicht: Ohne Passwort kann sie niemand lesen. Ist sie es nicht, lösche ihn sofort und ändere die Passwörter, die darauf gespeichert waren, auch das vom WLAN im Büro.

Ein Computer, der nie wieder online geht, kann sich weder sperren noch löschen. Die Anmeldungen darauf sind trotzdem wertlos.

## Jemand ist gegangen: den Computer zurückbekommen

Verabschiedest du jemanden, sperrt sich der Computer zusammen mit dem Zugriff: sofort, wenn er an und online ist, sonst beim nächsten Mal (Anleitung: Eine Person entfernen oder wiederherstellen). Niemand kommt hinein, und der Bildschirm bittet darum, ihn zurückzubringen. Er bleibt auf der Seite Geräte, bis er da ist, so wird nichts vergessen.

1. Hast du ihn, öffne Geräte, `https://console.{{domain}}/devices`, und klicke oben auf der Seite oder auf dem Blatt des Computers auf **Wir haben ihn zurück**.
2. Schalte den Computer ein. Innerhalb einer Minute entsperrt er sich und verschwindet von selbst von der Liste.
3. Für die Dateien darauf brauchst du das Passwort, das die Person am Computer hatte. Für die nächste Person installiere das System neu, sie fügt ihn dann als ihren eigenen hinzu.

- Kommt er nicht zurück, klicke auf ihn und auf **Alles darauf löschen**, tippe den Namen ein und klicke auf **Endgültig löschen**. Alles darauf ist weg, sobald er an und online ist. Nichts holt es zurück.
- Hast du ihn neu installiert, bevor er wieder an war, klicke auf ihn und auf **Computer entfernen**: Er kann nicht mehr selbst sagen, dass er zurück ist.
- Kommt die Person zurück, stelle ihr Konto wieder her. Ihr Computer entsperrt sich damit.
- Ein Computer, der der Person selbst gehört, bleibt offen, wenn du das beim Abschied mit dem Knopf dafür sagst. Er verschwindet dann von der Liste der Firma.

## Die Funktion einschalten

Du brauchst die Rolle Admin.

1. Öffne Geräte, einen Reiter von Team und Zugriff.
2. Klicke auf **Einschalten**. Das Bild zeigt, was ein Computer dann meldet und was auf ihm bleibt.

Ergebnis: Alle, die sich hier anmelden, können ihre Computer hinzufügen. Auf keinem Computer passiert etwas, bis die Person es selbst tut.

## Deinen Computer hinzufügen

Mach das am Computer selbst, dort in der Console angemeldet. Du brauchst sein eigenes Passwort, das, mit dem du Programme installierst.

1. Öffne die Einstellungen und klicke auf **Deine Computer**, oder öffne `https://console.{{domain}}/devices`.
2. Klicke auf **Deinen Computer hinzufügen**. Lies, was das für dich tut, was die Firma darf und was niemand sieht.
3. Prüfe, ob das richtige System gewählt ist, und klicke auf **Herunterladen**.
4. Öffne die Datei aus den Downloads und klicke auf „Installieren“. Der Computer fragt nach seinem Passwort.

Ergebnis: Die Seite sagt, dass dein Computer da ist. Die Apps der Firma kommen innerhalb von Minuten von selbst. Er gehört dir, weil du angemeldet warst.

Die Datei gilt für einen Computer und eine Stunde. Gib sie nicht weiter: Ein Computer, der sie nutzt, steht als deiner auf der Liste. Magst du das Terminal lieber, klicke auf **Lieber im Terminal** für eine Zeile, die dasselbe tut.

## Eine App auf alle Computer bringen

Du brauchst die Rolle Admin.

1. Klicke unter Geräte auf **App hinzufügen**.
2. Wähle eine aus denen, die die meisten Büros nutzen, oder tippe, wie sie heißt oder was sie können soll.
3. Lass **Alle** stehen oder tippe auf die Gruppen, die sie bekommen. Klicke auf **Überall installieren**.

Ergebnis: Computer, die an sind, installieren sie innerhalb von Minuten, die anderen, sobald sie an sind. Die Kachel sagt, auf wie vielen sie ist. Klicke darauf, um zu ändern, wer sie bekommt, oder auf **Wieder entfernen**: Dann verschwindet sie von den Computern, auf die die Firma sie gebracht hat. Dateien, die damit entstanden sind, bleiben, und eine selbst installierte App bleibt auch.

Die Apps kommen von Flathub, dem App-Store für Linux. Die Console fragt ihn bei der Suche, die Computer laden die Apps direkt von dort.

## Was sich von selbst einrichtet

Unter **Richtet sich selbst ein** ändert ein Admin für alle Computer zugleich:

- **Updates**: Das System und die Apps der Firma aktualisieren sich jeden Tag, während man weiterarbeitet. Ab Werk an. Manche Updates brauchen einen Neustart, der Computer sagt es dann.
- **Der Bildschirm sperrt sich** nach einigen Minuten ohne Eingabe, ab Werk nach 10. Das funktioniert auf den Oberflächen GNOME und KDE.
- **WLAN im Büro**: Klicke auf **Hinzufügen** und gib Namen und Passwort einmal ein. Jeder Computer kennt es dann, und niemand tippt es noch einmal. Das Passwort bleibt auf der Plattform und den Computern. Ein WLAN, in dem sich jede Person mit eigenem Namen anmeldet, geht nicht. Hast du das Passwort am Router geändert, klicke dort auf **Ändern** und gib das neue ein: Jeder Computer bekommt es, außer einem verlorenen oder einem, dessen Person kein Konto mehr hat.

Computer übernehmen das innerhalb einer Minute, sobald sie an sind.

## Wenn ein Computer nicht sicher ist

Ein Computer ist nicht sicher, wenn

- seine Festplatte nicht verschlüsselt ist: Wer ihn findet, kann die Dateien lesen. Die Person hat 30 Tage, um das zu beheben.
- er seit 45 Tagen kein Update hatte: Bekannte Lücken sind offen. Die Person hat 14 Tage.
- er verloren ist: Er wird sofort ausgesperrt.

Die Person sieht einen Hinweis auf dem Bildschirm und bekommt eine Mail, die sagt, was bis wann zu tun ist, und drei Tage vorher noch eine. Danach öffnen sich die Apps und Mails der Firma auf diesem Computer nicht mehr. Alles andere darauf geht weiter, auch die Anmeldung und die Console. Ist es behoben, öffnen sich die Apps innerhalb einer Minute von selbst wieder.

- Braucht jemand mehr Zeit oder lässt sich ein Computer nicht verschlüsseln, klickt ein Admin auf ihn und auf **Trotzdem zulassen**. **Regel wieder anwenden** beendet das.
- Will deine Firma das nicht, schaltet ein Admin es neben **Wenn ein Computer nicht sicher ist** aus. Ein verlorener wird trotzdem gesperrt.

Das hält einen Computer auf, nicht eine Person: Am Handy oder an einem anderen Computer meldet sie sich weiter an.

Linux verschlüsselt die Festplatte nur bei der Installation. Um es später zu tun, sichere die Dateien, installiere Linux mit eingeschalteter Verschlüsselung neu und kopiere die Dateien zurück. Von selbst tut die Plattform das nie.

## Sehen, wie es den Computern geht

1. Öffne Geräte. Die Zeile oben sagt, ob etwas zu tun ist. Alle in der Firma stehen mit ihrem Computer da, zuerst die, die Hilfe brauchen. Ein Umriss ist jemand ohne Computer, und **Einladen** öffnet eine fertige Mail an die Person.
2. Klicke auf **Verschlüsselt**, **Aktuell** oder **Freier Platz**, um zu sehen, wessen Computer es nicht ist oder keinen mehr hat.
3. Klicke auf einen Computer. Das Blatt sagt, was nicht stimmt und was zu tun ist, welche Apps der Firma er hat und was nicht geklappt hat. **Technische Details** zeigt Modell, Seriennummer und die genaue Version.
4. Klicke auf den Knopf, mit dem du der Person schreibst: **An** und ihr Name. Eine Mail mit dem, was an ihrem Computer zu tun ist, öffnet sich fertig zum Senden.

Ein Computer, von dem die Plattform 14 Tage nichts gehört hat, gilt als still. Das ist kein Fehler, vielleicht liegt er in einer Schublade. Frag die Person und entferne ihn, wenn es ihn nicht mehr gibt. Ein graues Zeichen heißt, dass der Computer es nicht sagen konnte, auch das ist kein Fehler.

## Einen Computer entfernen

Deine eigenen kannst du selbst entfernen, ein Admin alle. Einer, der als verloren gemeldet ist oder dessen Person gegangen ist, bleibt, bis er zurück oder gelöscht ist.

1. Klicke auf den Computer, dann auf **Computer entfernen** und auf **Entfernen**.
2. Hast du ihn noch, entferne darauf auch das Programm cell-device, wie jedes andere Programm.

Ergebnis: Er verschwindet von der Liste, und was er gemeldet hat, wird gelöscht. Die Einstellungen der Firma verschwinden von ihm, die Apps bleiben. Um das zurückzunehmen, füge ihn wieder hinzu.

## Die Funktion ausschalten

1. Klicke auf **Was ein Computer meldet und tut**, dann auf **Funktion ausschalten** und auf **Ausschalten**. Solange noch kein Computer dabei ist, steht **Funktion ausschalten** direkt unter dem Bild.

Ergebnis: Was Computer senden, wird verworfen, keiner kann dazukommen, und die Einstellungen der Firma verschwinden von allen. Die Apps bleiben, und ein gesperrter Computer bleibt gesperrt. Schaltest du sie wieder ein, ist alles wie zuvor.

## Was ein Computer meldet und was die Firma darauf tun kann

Einmal pro Minute meldet ein Computer genau das:

- seinen Namen, Hersteller, Modell und Seriennummer
- sein System und dessen Version
- ob die Festplatte verschlüsselt ist
- wann das System zuletzt aktualisiert wurde und ob ein Neustart wartet
- wie viel Platz auf der Festplatte frei ist
- ob geklappt hat, was die Firma eingerichtet hat, etwa ihre Apps

Er meldet nichts über Dateien, Websites, Nachrichten, eigene Programme, Tastatureingaben oder seinen Standort, und niemand sieht den Bildschirm. Die Plattform bewahrt nur die letzte Meldung auf, keinen Verlauf.

Die Firma kann genau das: ihre eigenen Apps installieren und entfernen, Updates installieren, festlegen, wann sich der Bildschirm sperrt, das WLAN im Büro hinzufügen, Firmen-Apps darauf schließen, einen Hinweis dazu zeigen, ihn sperren, wenn er verloren ist oder die Person geht, und ihn löschen, wenn er nicht zurückkommt. Dafür läuft das Programm mit vollen Rechten auf dem Computer. Es ist Open Source wie der Rest der Plattform. Wer die Plattform betreibt, entscheidet auch, welche Version des Programms die Computer bekommen, und verdient deshalb dasselbe Vertrauen wie eine IT-Abteilung.

Admins, Auditoren und die Agenten der Plattform sehen jeden Computer. Alle anderen sehen auf derselben Seite nur ihren eigenen, mit derselben Aufstellung.

## Wenn es nicht klappt

- Der Download führt zurück zu Geräte: Die Datei ist älter als eine Stunde oder wurde schon benutzt. Klicke noch einmal auf **Deinen Computer hinzufügen**.
- „Diese Art Computer kann noch nicht dazukommen“: Es ist kein Linux mit Debian, Ubuntu, Fedora oder einem Verwandten davon.
- Bei einer App steht **Hat noch nicht geklappt**: Klicke darauf, um zu sehen, auf welchem Computer und was er gesagt hat. Er versucht es von selbst erneut. Oft ist die Festplatte voll.
- Bei einem verlorenen Computer steht immer noch, dass er sich sperrt, sobald er an ist: Er war seitdem nicht online. Er sperrt sich in dem Moment, in dem er es ist.

## Gut zu wissen

- Dein Assistent und die Agenten der Plattform können all das für dich tun, mit deinen Rechten: „Mein Laptop wurde gestohlen“, „Bring LibreOffice auf alle Computer“, „Wessen Laptop ist nicht verschlüsselt?“ (`loseMyDevice`, `setDeviceApp`, `listDevices`) oder „Jonas hat seinen Laptop zurückgebracht“ (`findDevice`). Bevor sie einen Computer löschen, fragen sie dich.
