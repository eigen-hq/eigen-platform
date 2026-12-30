---
title: "Server vorbereiten"
summary: "Leer, mit Ubuntu, und offen für die richtigen Besucher."
---

## Server erstellen

Bei einem Anbieter deiner Wahl, dort heißt er Cloud-Server, VPS oder Root-Server, oder auf einem eigenen Rechner. Er muss leer sein.

| | Empfohlen | Mindestens |
|---|---|---|
| System | Ubuntu 26.04 LTS | Ubuntu 24.04 LTS |
| Arbeitsspeicher | 16 GB | 8 GB |
| Prozessor | 4 Kerne, x86 | 2 Kerne, x86 |
| Festplatte | 80 GB | 40 GB |

Er braucht eine öffentliche IPv4-Adresse. Hast du einen SSH-Schlüssel, hinterlege ihn beim Erstellen.

<details>
<summary>Was ist ein SSH-Schlüssel, und wie mache ich einen?</summary>

Eine Datei auf deinem Computer, die den Server statt eines Passworts öffnet. Führe das im [Fenster für Befehle](#anmelden) aus, drücke bei jeder Frage Enter, und gib deinem Anbieter die Zeile, die der zweite Befehl zeigt:

```bash
ssh-keygen -t ed25519
cat ~/.ssh/id_ed25519.pub
```

</details>

<details>
<summary>Kann er später wachsen?</summary>

Ja. Die meisten Anbieter vergrößern einen Server an Ort und Stelle: Backup machen, herunterfahren, nächste Größe wählen, starten. Adresse und Daten bleiben. Oder du [nimmst einen zweiten Server dazu](../../guide/de/machines.md). Ein [Umzug](../../guide/de/move-or-leave.md) ist nur für einen anderen Anbieter nötig.

</details>

## Anmelden

Auf deinem Computer:

```bash
ssh root@203.0.113.10
```

Du bist drin, wenn du eine Zeile wie `root@server:~#` siehst. Was du ab jetzt tippst, läuft auf dem Server. Mit `exit` gehst du wieder hinaus.

<details>
<summary>Wo tippe ich das?</summary>

- **Windows**: Öffne das Startmenü, tippe `PowerShell` und drücke Enter. Die rechte Maustaste fügt ein.
- **Mac**: Öffne das Programm Terminal.
- **Linux**: Öffne das Terminal.

Zum Herauskopieren markierst du den Text und drückst unter Windows Enter, auf dem Mac Cmd+C.

</details>

<details>
<summary>Es fragt etwas</summary>

- Ob du dem Server vertraust (auf Englisch): Tippe `yes` und drücke Enter. Das fragt es nur beim ersten Mal.
- Nach einem Passwort: Es steht in der Mail deines Anbieters. Beim Tippen oder Einfügen siehst du nichts. Drücke einfach Enter.

</details>

<details>
<summary>Mein Anbieter nennt ein anderes Konto als root</summary>

Nimm diesen Namen, etwa `ubuntu@203.0.113.10`, und tippe nach dem Anmelden `sudo -i`.

</details>

## Ports öffnen

<!-- picture: ports -->

Öffne dort, wo du den Server mietest, den Server und dann seine Firewall (auch **Sicherheitsgruppe** oder **Eingehende Regeln** genannt). Im Büro leitest du die Ports im Router weiter. Es gibt keine Firewall? Dann ist alles offen, und du bist fertig.

Lass das herein, von überall, IPv4 und IPv6:

| Wofür | Protokoll | Port |
|---|---|---|
| Seiten und Apps | TCP | 80, 443 |
| Auf dem Server anmelden | TCP | 22 |
| Anrufe | TCP und UDP | 3478 |
| Anrufe | UDP | 49152 bis 49407 |
| Geräte, nur mit dem Firmennetz | UDP | 41478 |
| Mail, nur mit eigenen Postfächern | TCP | 25, 465, 993 |

Ausgehend bleibt alles offen. Öffne 6443 und 51820 nie zum Internet: Darüber verwaltet sich die Plattform selbst.

<details>
<summary>Ich finde die Firewall nicht</summary>

Manche Anbieter haben für Firewall und Netzwerk eine eigene Verwaltung nur für den Server, getrennt vom Kundenkonto. Ihre Adresse steht in der Mail, die mit dem Server kam.

</details>

<details>
<summary>Darf ich Port 22 für andere schließen?</summary>

Nur wenn dein Internetanschluss eine feste Adresse hat: Dann öffne ihn nur für diese. Bei einer wechselnden sperrst du dich aus. Unsicher? Lass ihn offen und nimm einen Schlüssel oder ein langes Passwort.

Auch ein eigener Server mit fester Adresse kann der Weg hinein sein: `ssh -J root@198.51.100.7 root@203.0.113.10`.

</details>

<details>
<summary>Der Server findet keinen anderen Server beim Namen</summary>

`getent hosts ubuntu.com` zeigt auf dem Server nichts an? Dann verwirft die Firewall die Antworten auf UDP-Anfragen (sie ist „stateless“). Lege zwei Regeln für eingehendes UDP an, beide zu jedem Zielport: eine mit **Quellport** 53 (DNS), eine mit **Quellport** 123 (Uhrzeit).

</details>
