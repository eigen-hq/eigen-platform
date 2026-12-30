> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Server vorbereiten

Größe wählen, Ubuntu installieren, einmal anmelden und die Ports öffnen.

## Größe wählen

| | Empfohlen | Mindestens |
|---|---|---|
| Arbeitsspeicher | 16 GB | 8 GB |
| Prozessor | 4 Kerne, x86 | 2 Kerne, x86 |
| Festplatte | 80 GB | 40 GB |
| System | Ubuntu 26.04 LTS | Ubuntu 24.04 LTS |

Mit 8 GB bleibt neben der Plattform wenig Platz für Apps. ARM wird noch nicht unterstützt. Der Server muss leer sein, Eigen braucht ihn für sich.

Weitere Server kannst du später hinzufügen.

## Fenster für Befehle öffnen

Manche Schritte sind Befehle: Eine Zeile, die du kopierst, in ein Fenster einfügst und mit Enter bestätigst.

- **Windows**: Öffne das Startmenü, tippe `PowerShell` und drücke Enter. Die rechte Maustaste fügt ein.
- **Mac**: Öffne das Programm Terminal.
- **Linux**: Öffne das Terminal.

Willst du etwas herauskopieren, markiere es mit der Maus und drücke unter Windows Enter, auf dem Mac Cmd+C.

## Server erstellen

Du hast den Server schon, und eine Mail mit seinem Passwort? Dann geh gleich zu Schritt 3.

1. Erstelle beim Anbieter einen Server mit **Ubuntu 26.04** oder **24.04** und öffentlicher IPv4-Adresse.
2. Hinterlege dabei deinen SSH-Schlüssel. Das ist eine Datei auf deinem Computer, die den Server statt eines Passworts öffnet. Noch keiner da? Führe das auf deinem Computer aus, drücke bei jeder Frage Enter und kopiere die Zeile, die der zweite Befehl zeigt:

   ```bash
   ssh-keygen -t ed25519
   cat ~/.ssh/id_ed25519.pub
   ```

3. Notiere die IPv4-Adresse. Sie sieht aus wie `203.0.113.10`.
4. Melde dich an:

   ```bash
   ssh root@203.0.113.10
   ```

   Beim ersten Mal fragt dein Computer auf Englisch, ob er dem Server vertrauen soll: Tippe `yes` und drücke Enter. Fragt er nach einem Passwort, nimm das aus der Mail deines Anbieters. Beim Tippen oder Einfügen siehst du nichts. Das ist normal, drücke einfach Enter.

Du siehst eine Zeile wie `root@server:~#`. Was du ab jetzt tippst, läuft auf dem Server. Mit `exit` gehst du wieder hinaus.

`root` ist das Hauptkonto des Servers. Nennt die Mail deines Anbieters ein anderes, etwa `ubuntu`? Nimm diesen Namen und tippe nach dem Anmelden `sudo -i`.

> [!NOTE]
> Im Kundenkonto deines Anbieters fehlen Firewall und Netzwerk? Manche haben dafür eine eigene Verwaltung nur für den Server. Ihre Adresse steht in der Mail, die mit dem Server kam.

## Ports öffnen

Eine Firewall vor dem Server entscheidet, wer durchkommt. Du findest sie beim Anbieter auf der Seite des Servers, als **Firewall**, **Sicherheitsgruppe** oder **Richtlinien**. Gibt es dort keine? Dann ist schon alles offen, und du kannst weitermachen.

Eingehend, von überall (IPv4 und IPv6):

| Protokoll | Port | Wofür |
|---|---|---|
| TCP | 80, 443 | Alle Seiten und die Zertifikate |
| TCP und UDP | 3478 | Anrufe |
| UDP | 49152-49407 | Anrufe |
| UDP | 41478 | Eure Geräte im Firmennetz |
| TCP | 25, 465, 993 | Mail, nur mit eigenen Postfächern |

Eingehend, für dich selbst:

| Protokoll | Port | Wofür |
|---|---|---|
| TCP | 22 | SSH, dein Weg auf den Server |

Ausgehend bleibt alles offen. Öffne 6443 und 51820 nie zum Internet.

Lass Port 22 für alle offen, wenn du unsicher bist, und nimm einen Schlüssel oder ein langes Passwort. Hat dein Internetanschluss eine feste Adresse, kannst du ihn nur für diese öffnen. Bei einer wechselnden sperrst du dich damit aus. Auch ein eigener Server mit fester Adresse kann der Weg hinein sein: `ssh -J root@198.51.100.7 root@203.0.113.10`.

> [!NOTE]
> Manche Firewalls verwerfen die Antworten auf UDP-Anfragen (oft „stateless“ genannt). Du merkst es, wenn `getent hosts ubuntu.com` auf dem Server nichts anzeigt. Lege dort zwei weitere Regeln für eingehendes UDP an: eine mit **Quellport** 53 (DNS), eine mit **Quellport** 123 (Uhrzeit), beide zu jedem Zielport. Ohne sie findet der Server keinen anderen Server beim Namen, und die Installation bleibt stehen.

Apps mit eigenen Ports, etwa große Videokonferenzen oder ein Spieleserver, zeigen sie nach der Installation auf ihrer Seite.

## Weiter

[Domain verbinden](https://get.eigen-platform.com/docs/de/setup/domain.md).
