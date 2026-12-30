> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Wartung an einem Server planen

Sag der Plattform Bescheid, bevor du einen Server aktualisierst oder dein Hoster daran arbeitet, damit sie es nicht für einen Ausfall hält.

Bevor du das System eines Servers aktualisierst (etwa von Ubuntu 24.04 auf 26.04), dein Hoster ihn wartet oder eine Festplatte tauscht, sag es der Plattform, damit sie deine Arbeit nicht für einen Ausfall hält.

Bevor du anfängst: Du brauchst die Rolle Admin.

## Die Wartung planen

1. Öffne Server, `https://console.cloud.example.com/machines`, und klicke auf den Server.
2. Klicke auf **Geplante Arbeiten** und wähle, wie lange: 1, 2, 4 oder 8 Stunden.
3. Klicke auf **Starten**.

Ergebnis: Beim Server steht, bis wann, und dein Name, und das Bild markiert ihn mit **geplante Arbeiten**. Die Seite Start nennt sie in der Überschrift und führt auf, was darauf wartet.

Mit **Eine Stunde länger** verlängerst du sie, mit **Jetzt beenden** endet sie.

## Ein System-Upgrade sicher ausprobieren

1. Plane für den Server 2 Stunden ein.
2. Starte dort das Upgrade, bei Ubuntu etwa mit `do-release-upgrade`, und lass ihn neu starten.
3. Sieh nach dem Server: Die Markierung verschwindet von selbst, oder klicke auf **Jetzt beenden**, wenn du fertig bist.

## Das System eines Servers aktuell halten

Die Plattform aktualisiert sich selbst und die Apps. Das System eines Servers, etwa Ubuntu, aktualisiert sich selbst, und die Plattform sagt es dir, wenn das nicht klappt:

- Er „aktualisiert sein System nicht von selbst“: Führe auf dem Server `sudo apt-get install -y unattended-upgrades && sudo dpkg-reconfigure -plow unattended-upgrades` aus und antworte mit Ja. Ist die Warnung eine Stunde später noch da, führe `sudo systemctl enable --now apt-daily.timer apt-daily-upgrade.timer` aus. `apt-config dump APT::Periodic` zeigt, was die Updates sonst noch aufhält.
- Ein Update, das erst nach einem Neustart wirkt, bekommt ihn von selbst im Zeitfenster für Updates ([Apps aktuell halten](https://get.eigen-platform.com/docs/de/guide/updates.md)). Es startet immer nur ein Server neu, und nur wenn alles gesund ist und kein Backup, keine Änderung und keine Wiederherstellung läuft. Seine Apps sind ein paar Minuten weg. Willst du es selbst tun, öffne Updates, klicke auf **Zeitfenster für Updates** und wähle unter **Neustarts deiner Server** **Von Hand**.
- Er „wartet auf einen Neustart“: Ein Update wartet seit mehr als 14 Tagen auf seinen Neustart, weil du es von Hand machst oder keine Nacht ruhig genug war. Bis dahin läuft die alte Version, mit Lücken, die inzwischen bekannt sind. Starte den Server zu einer ruhigen Zeit neu, mit dem Knopf bei deinem Hoster oder mit `sudo reboot` auf dem Server. Die Apps darauf sind ein paar Minuten weg, und die Plattform erkennt, dass es geplant ist.
- „Niemand stellt die Uhr“ des Servers: Seine Zeit läuft davon, und ab einer halben Minute Abweichung passen bei der Anmeldung die Codes vom Handy nicht mehr. Führe auf dem Server `sudo apt-get install -y systemd-timesyncd && sudo timedatectl set-ntp true` aus. Ist die Warnung eine Stunde später noch da, bekommt sein Zeitdienst keine Antwort: Lass in der Firewall deines Hosters oder Büros UDP-Port 123 hinaus.

## Gut zu wissen

- Bis zum Ende startet die Plattform den Server nicht neu. Was dort ausfällt, zählt als geplant: kein Problem auf der Seite Start, keine Aufgabe für Ops, keine Mail.
- Sie endet von selbst, spätestens nach 24 Stunden, eine vergessene schaltet die Fürsorge der Plattform also nicht dauerhaft aus.
- Lief ein Server fast ein Jahr ohne Neustart, erneuert er die Zertifikate, mit denen sich sein Kubernetes anmeldet, an einem Morgen zwischen 5 und 6 Uhr nach seiner eigenen Uhr. Die Apps laufen weiter, die Console ist vielleicht eine Minute weg.
- Zwei Arten geplanter Arbeiten erkennt die Plattform selbst. **Update läuft**: Auf dem Server läuft eine Paketaktualisierung, etwa ein automatisches Sicherheitsupdate oder ein Upgrade von dir. **startet neu**: Er fährt herunter oder startet neu.

## Wenn es nicht klappt

- Die Admins bekommen eine Mail, dass die geplante Zeit um ist: Dem Server ging es am Ende noch nicht gut. Die Plattform zählt den Fehler nach der üblichen Frist wieder und behebt ihn wie sonst.

## Details

- Was die Wartung abdeckt: den Server, der nicht bereit ist, seine Container und, solange er weg ist, die Dienste und den Speicher der Plattform, die auf ihn warten. Auch über eine App darauf, die nicht antwortet, kommt keine Mail, und Wiederherstellungstests laufen nicht. Das kleine Programm auf dem Server, das die Software der Plattform und bei einem Hänger den Server neu startet, tut inzwischen nichts.
- Antwortet ein Server nicht, wartet die Plattform sonst 2 Minuten, bevor es zählt.
- **Update läuft** erkennt sie an der Sperre der Paketverwaltung. Sie startet den Server dabei nie neu, weil das die Aktualisierung zerstören könnte. Nach 2 Stunden zählen Fehler wieder, und die Admins erfahren davon. **startet neu** ist ein Herunterfahren oder Neustart, den du eingegeben hast oder den ein Update für die nächsten 30 Minuten geplant hat. Die Plattform wartet bis zu 10 Minuten, bis der Server zurück ist.
- Die öffentliche Prüfung von außen antwortet mit `planned`, solange eine geplante Wartung einen Fehler erklärt ([Warnungen per Mail oder Chat bekommen](https://get.eigen-platform.com/docs/de/guide/warnings.md)).
- Skripte nutzen `planMachine` und `endPlanned`, auf dem Server tun `cellctl planned <machine> 2h` und `cellctl planned <machine> end` dasselbe. Agenten sehen die Wartung in `listNodes` und `cellHealth` und setzen sie nur, wenn ein Admin genau darum bittet, weil sie die Fürsorge der Plattform aussetzt.
