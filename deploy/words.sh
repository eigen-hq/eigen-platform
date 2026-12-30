# What the installer says at a terminal, in German (E-1640), sourced by lib.sh and node.sh.
# The scripts are written in English, and so are the log and the result. One
# pair is two lines, English and German, with {} for what changes; what is not
# here stays English. lib_test.sh finds pairs nobody says any more.
# shellcheck shell=bash

# german prints a text of the installer's in German.
german() {
  # In a subshell of its own: whoever calls may have traps.
  german_words | TEXT=$1 perl -CS -e '
    my $text = $ENV{TEXT}; utf8::decode($text); local $/ = ""; my %plain; my @open;
    while (<STDIN>) {
      chomp; my ($en, $de) = split /\n/, $_, 2; next unless defined $de;
      $en eq $text and do { print $de; exit };
      push @open, [$en, $de] if $en =~ /\{\}/;
    }
    for (@open) {
      my ($en, $de) = @$_; my $re = join "(.+?)", map quotemeta, split /\{\}/, $en, -1;
      next unless my @is = $text =~ /\A$re\z/s;
      $de =~ s/\{\}/shift @is/ge; print $de; exit;
    }
    print $text'
}

german_words() {
  cat <<'WORDS'
Installing the cell
Deine Plattform wird eingerichtet

Updating the cell
Deine Plattform wird aktualisiert

Bringing back the cell
Deine Plattform wird wieder eingerichtet

Nothing is lost: the apps, accounts and data that stayed here on {} come back, and everyone signs in as before. For an empty cell instead, stop here and run sudo cell-remove --purge first.
Es ist nichts verloren: Apps, Konten und Daten vom {} sind noch hier und kommen zurück. Alle melden sich an wie vorher. Willst du leer beginnen, brich hier ab und führe zuerst sudo cell-remove --purge aus.

Restoring {} from its backups.
{} wird aus den Backups wiederhergestellt.

Which domain should your cell have?
Unter welcher Domain soll deine Plattform laufen?

Best a part of a domain you own, such as cell.example.com. Your website and mail stay as they are.
Am besten ein Teil deiner Domain, zum Beispiel cloud.example.com. Website und E-Mail bleiben, wie sie sind.

A domain you own, or a part of it, such as cell.example.com.
Eine Domain, die dir gehört, oder ein Teil davon, zum Beispiel cloud.example.com.

This is not a domain. It looks like cell.example.com.
Das ist keine Domain. Sie sieht aus wie cloud.example.com.

This is not the whole code. Copy it again with the button on the sheet.
Der Code ist nicht vollständig. Kopiere ihn noch einmal über den Button auf dem Notfallblatt.

Domain
Domain

System
System

Storage and databases
Speicher und Datenbanken

Security and sign-in
Sicherheit und Anmeldung

Apps and agents
Apps und Agenten

Starting everything
Alles startet

Finishing up
Abschluss

Restore
Wiederherstellung

Invite
Einladung

Check
Prüfung

DNS record
DNS-Eintrag

Add this DNS record at your domain provider:
Trage diesen DNS-Eintrag bei deinem Domain-Anbieter ein:

Your domain still leads to the lost server ({}). Change this at your domain provider:
Deine Domain führt noch zum verlorenen Server ({}). Ändere das bei deinem Domain-Anbieter:

Your domain leads to another server ({}). Change this at your domain provider:
Deine Domain führt zu einem anderen Server ({}). Ändere das bei deinem Domain-Anbieter:

The AAAA record leads to another server ({}). Change this at your domain provider:
Der AAAA-Eintrag führt zu einem anderen Server ({}). Ändere das bei deinem Domain-Anbieter:

The AAAA record leads to another server ({}). Delete it at your domain provider.
Der AAAA-Eintrag führt zu einem anderen Server ({}). Lösche ihn bei deinem Domain-Anbieter.

Its name servers belong to {}.
Ihre Nameserver gehören zu {}.

A proxy or a router with this address in front of the server? Press Enter to go on.
Steht ein Proxy oder Router mit dieser Adresse vor dem Server? Dann drücke Enter.

Type
Typ

Value
Wert

waiting for the record
wartet auf den Eintrag

the public address
die öffentliche Adresse

Your hoster shows the public address. This server only knows its private one ({}).
Die öffentliche Adresse zeigt dir dein Hoster. Dieser Server kennt nur seine private ({}).

*.{} leads nowhere yet. Add the record *.{} A with the public address of this server at your domain provider and run this again.
*.{} führt noch nirgendwohin. Trage *.{} als A mit der öffentlichen Adresse dieses Servers bei deinem Domain-Anbieter ein und führe den Befehl noch einmal aus.

*.{} leads nowhere yet. Add the record *.{} A {} at your domain provider and run this again.
*.{} führt noch nirgendwohin. Trage *.{} A {} bei deinem Domain-Anbieter ein und führe den Befehl noch einmal aus.

*.{} still leads to the lost server ({}). Change the record to {} at your domain provider and run this again: it remembers your code.
*.{} führt noch zum verlorenen Server ({}). Ändere den Eintrag bei deinem Domain-Anbieter auf {} und führe den Befehl noch einmal aus. Den Code brauchst du nicht noch einmal.

*.{} AAAA leads to {}, not to this server. Change it to {}, or delete it, at your domain provider and run this again.
*.{} AAAA führt zu {}, nicht zu diesem Server. Ändere den Eintrag bei deinem Domain-Anbieter auf {} oder lösche ihn, und führe den Befehl noch einmal aus.

*.{} AAAA leads to {}, not to this server. Delete it at your domain provider and run this again.
*.{} AAAA führt zu {}, nicht zu diesem Server. Lösche den Eintrag bei deinem Domain-Anbieter und führe den Befehl noch einmal aus.

Ports 80 and 443 have to lead from {} to this server.
Die Ports 80 und 443 müssen von {} zu diesem Server führen.

Its AAAA record leads to {}, which has to do the same.
Der AAAA-Eintrag führt zu {}. Dort gilt dasselbe.

The lost cell
Verlorene Plattform

Installer tools
Werkzeuge

Checking the machine
Server wird geprüft

System packages
Systempakete

Kubernetes (k3s {})
Kubernetes (k3s {})

Machine watchdog
Überwachung des Servers

Platform image in the cluster
Programme der Plattform

Certificates and databases
Zertifikate und Datenbanken

Storage ({})
Speicher ({})

App delivery ({})
Installation von Apps ({})

Certificates (self-signed)
Zertifikate (selbst signiert)

Certificates from Let's Encrypt
Zertifikate von Let's Encrypt

Certificates through the naming service
Zertifikate

Operator
Automatik

Identity ({})
Anmeldung ({})

Metrics ({})
Messwerte ({})

Logs ({})
Protokolle ({})

Protection
Schutz

Platform database
Datenbank der Plattform

Login page
Anmeldeseite

Mail server ({})
Mailserver ({})

Platform API
Schnittstelle

Mesh ({})
Firmennetz ({})

Model gateway and ops agent
KI-Zugang und Agenten

MCP gateway
Zugang für Assistenten

Everything comes up
Alles startet

First invite
Erste Einladung

Move in
Daten kommen zurück

Apps and sign-in
Apps und Anmeldung

Machines
Weitere Server

installing {}
{} wird installiert

downloading components
Bausteine werden geladen

downloading and starting k3s
k3s wird geladen und gestartet

downloading the sandbox for own apps
Schutz für eigene Apps wird geladen

waiting for the machine
wartet auf den Server

database backup plugin
Backup der Datenbanken

snapshot controller
Momentaufnahmen

the cell's data
Daten der Plattform

pulling {}
{} wird geladen

starting its database
Datenbank der Anmeldung startet

waiting for the login page
wartet auf die Anmeldeseite

certificate, then login page
Zertifikat, dann Anmeldeseite

the platform's client
Zugang der Plattform

waiting for the console, the sign-in and the apps that ran before
wartet auf Console, Anmeldung und Apps

{}: {} of {} ready
{}: {} von {} bereit

this machine is installing its own updates: waiting for them, 10 minutes at most
Der Server installiert gerade seine eigenen Updates. Das dauert höchstens 10 Minuten.

Your cell is ready
Deine Plattform ist bereit

Your cell is up to date
Deine Plattform ist aktuell

Open this link and create your account:
Öffne diesen Link und erstelle dein Konto:

It works for 7 days. Whoever opens it first runs the cell.
Er gilt 7 Tage. Wer ihn zuerst öffnet, verwaltet die Plattform.

Your browser warns the first time: no public authority vouches for {}.
Dein Browser warnt beim ersten Mal, weil es für {} keine öffentlichen Zertifikate gibt.

The link to your account could not be made. Run the same command again.
Der Link zu deinem Konto ließ sich nicht erstellen. Führe denselben Befehl noch einmal aus.

The password could not be read. Run the same command again.
Das Passwort ließ sich nicht lesen. Führe denselben Befehl noch einmal aus.

The backup key could not be read. Run the same command again.
Der Backup-Schlüssel ließ sich nicht lesen. Führe denselben Befehl noch einmal aus.

Start page
Startseite

sent to {}
gesendet an {}

come back one after the other with their data. The console shows them under Backups.
kommen nacheinander mit ihren Daten zurück. Die Console zeigt sie unter Backups.

start one after the other, with the data from before
starten nacheinander mit den Daten von vorher

move in with their data. The console shows them under Backups.
ziehen mit ihren Daten um. Die Console zeigt sie unter Backups.

Handed over
Übergeben

the host's plan and support account are gone. Still here, and only you know whose:
Tarif und Support-Konto des Hosters sind entfernt. Diese Schlüssel sind noch hier, nur du weißt, wem sie gehören:

Sign in
Anmeldung

as before, with the same password and second factor
wie vorher, mit demselben Passwort und zweiten Faktor

User
Benutzer

Password
Passwort

Shown only now. The first sign-in replaces it.
Steht nur jetzt hier. Bei der ersten Anmeldung legst du ein eigenes fest.

on, to {}
an, nach {}

Backup key
Backup-Schlüssel

Shown only now. Nobody can restore a lost cell without it. The emergency sheet holds it too: the console has it under Backups.
Steht nur jetzt hier. Ohne ihn lässt sich eine verlorene Plattform nicht wiederherstellen. Er steht auch auf dem Notfallblatt in der Console unter Backups.

Run the same command again: it goes on where it stopped.
Führe denselben Befehl noch einmal aus. Er macht dort weiter, wo er aufgehört hat.

Stopped. Run the same command again to go on from here.
Abgebrochen. Führe denselben Befehl noch einmal aus, um weiterzumachen.

another installation is running: follow it with sudo tail -f /var/log/cell-install.log, or stop it with sudo pkill -f 'deploy/(install|bootstrap).sh' and run again
Hier läuft schon eine Installation. Zusehen: sudo tail -f /var/log/cell-install.log. Beenden: sudo pkill -f 'deploy/(install|bootstrap).sh', danach führe den Befehl noch einmal aus.

CELL_DOMAIN={} is not a domain (lowercase, e.g. cell.example.com)
CELL_DOMAIN={} ist keine Domain. Sie sieht aus wie cloud.example.com, in Kleinbuchstaben.

the cell {} still runs, on the server with the address {}. Two cells on the same backups would ruin them. If it works again, you do not need a new one: open https://console.{}. If you want this server to take its place, switch the old one off first and run this again.
Die Plattform {} läuft noch auf dem Server {}. Zwei Plattformen mit denselben Backups würden sie zerstören. Geht die alte wieder, öffne https://console.{}. Soll dieser Server sie ersetzen, schalte den alten zuerst aus und führe den Befehl noch einmal aus.

{} is not tested: Ubuntu 24.04 LTS and 26.04 are. It should work on Ubuntu 22.04 and Debian 12 or 13; if the install fails, create the machine with Ubuntu 24.04
{} ist nicht getestet. Klappt es nicht, erstelle den Server mit Ubuntu 24.04 neu.

this machine has {} of memory, the cell needs at least {}. Choose a bigger one at your hoster, or add memory
Dieser Server hat {} Arbeitsspeicher. Die Plattform braucht mindestens {}. Wähle bei deinem Hoster einen größeren.

this machine has {} free on its disk, the cell needs at least {} GB. Choose one with a bigger disk at your hoster, or free space
Auf diesem Server sind {} frei. Die Plattform braucht mindestens {} GB. Schaffe Platz oder wähle bei deinem Hoster einen mit größerer Festplatte.

this machine has no {}: the cell runs on Ubuntu 24.04 LTS (also tested: 26.04) or Debian. Create the machine again with Ubuntu 24.04
Dieses Betriebssystem passt nicht, {} fehlt. Erstelle den Server mit Ubuntu 24.04 neu.

ports 80/443 (tcp), 3478 (tcp, udp) or 41478 (udp) on {} are taken by another program ({}). Stop it, or give the cell an address of its own: CELL_INGRESS_IP=<address> (IPv6: CELL_INGRESS_IP6=<address>)
Ein anderes Programm belegt auf {} Ports, die die Plattform braucht ({}). Beende es, oder gib der Plattform eine eigene Adresse: CELL_INGRESS_IP=<Adresse> (IPv6: CELL_INGRESS_IP6=<Adresse>)

Moving or restoring? Paste your code. ? for help
Umzug oder Wiederherstellung? Füge deinen Code ein. ? für Hilfe

It is on your emergency sheet.
Er steht auf deinem Notfallblatt.

No code
Kein Code

Type backup. The storage's login and the backup key are enough.
Tippe backup. Zugang zum Speicher und Backup-Schlüssel genügen.

Where are the backups?
Wo liegen die Backups?

Storage box or another SFTP server
Storage Box oder anderer SFTP-Server

Nextcloud or another WebDAV storage
Nextcloud oder anderer WebDAV-Speicher

Network drive (SMB)
Netzlaufwerk (SMB)

Number
Nummer

User name
Benutzername

SSH key (file)
SSH-Key (Datei)

Address
Adresse

Access key
Access Key

Secret key
Secret Key

Share
Freigabe

Looking for backups in the storage.
Backups werden im Speicher gesucht.

A network drive has an address in your own network, such as 192.168.1.20.
Ein Netzlaufwerk hat eine Adresse in deinem eigenen Netz, zum Beispiel 192.168.1.20.

This is no address of a storage. Copy it again.
Das ist keine Adresse eines Speichers. Kopiere sie noch einmal.

This is no user name. Copy it again.
Das ist kein Benutzername. Kopiere ihn noch einmal.

There is no such bucket or share. Copy its name again.
Diesen Bucket oder diese Freigabe gibt es nicht. Kopiere den Namen noch einmal.

The access key, the secret key or the region is not whole. Copy them again.
Access Key, Secret Key oder Region sind nicht vollständig. Kopiere sie noch einmal.

The storage does not let this login in. Copy the user name and the password or key again.
Der Speicher lehnt diese Anmeldung ab. Kopiere Benutzername und Passwort oder Key noch einmal.

There is no server with this name. Copy the address of the storage again.
Einen Server mit diesem Namen gibt es nicht. Kopiere die Adresse des Speichers noch einmal.

The storage does not answer. Check its address and port.
Der Speicher antwortet nicht. Prüfe Adresse und Port.

The storage has no such bucket, share or folder. Copy its name again.
Diesen Bucket, diese Freigabe oder diesen Ordner gibt es dort nicht. Kopiere den Namen noch einmal.

The storage could not be read: {}
Der Speicher ließ sich nicht lesen: {}

No SFTP server answers at {}, port {}. Check the address and the port: some providers have it on 23.
Unter {}, Port {}, antwortet kein SFTP-Server. Prüfe Adresse und Port: Bei manchen Anbietern ist es 23.

There is no file {} on this server.
Die Datei {} gibt es auf diesem Server nicht.

This is no SSH key the cell can use alone. It needs the private key, and one without a password of its own.
Mit diesem SSH-Key kann sich die Plattform nicht allein anmelden. Nimm den privaten Key, und einen ohne eigenes Passwort.

The program that reaches the storage could not be downloaded. Run the same command again.
Das Programm für den Zugriff auf den Speicher ließ sich nicht laden. Führe denselben Befehl noch einmal aus.

There are backups, but this key does not open them. Copy the backup key again.
Dort liegen Backups, aber dieser Schlüssel öffnet sie nicht. Kopiere den Backup-Schlüssel noch einmal.

There are no backups of a cell. Check the address and the user name, or look in another storage.
Dort liegen keine Backups einer Plattform. Prüfe Adresse und Benutzername, oder sieh in einem anderen Speicher nach.

There are backups another key locks. This cell gets a folder of its own beside them.
Dort liegen Backups mit einem anderen Schlüssel. Diese Plattform bekommt daneben einen eigenen Ordner.

This cell has its storage for backups already. Another one is set in the console, under Backups.
Die Plattform hat schon einen Speicher für Backups. Einen anderen stellst du in der Console unter Backups ein.

This server
Dieser Server

{}, {} GB RAM, {} GB free
{}, {} GB RAM, {} GB frei

It tells the internet which server your cell runs on. The star stands for all apps.
Er sagt dem Internet, auf welchem Server deine Plattform läuft. Der Stern steht für alle Apps.

Read more
Mehr dazu

Help
Hilfe

Starts your apps, and starts them again when one fails.
Startet deine Apps und startet sie neu, wenn eine ausfällt.

Your data lives here, on your own server.
Hier liegen deine Daten, auf deinem eigenen Server.

One account for all apps, with a second factor.
Ein Konto für alle Apps, mit zweitem Faktor.

Agents look after updates, backups and repairs.
Agenten kümmern sich um Updates, Backups und Reparaturen.

about {} min left
noch etwa {} Min.

almost done
gleich fertig

You can close this window, it goes on. The same command brings you back.
Du kannst das Fenster schließen. Derselbe Befehl bringt dich zurück.

Your cell is back
Deine Plattform ist wieder da

Watching the installation
Die Installation läuft

The platform is at work
Die Plattform arbeitet

What for
Wofür

Where
Wo

Router
Router

Ask an AI
KI fragen

? for help
? für Hilfe

Where you bought the domain, under DNS or DNS settings.
Dort, wo du die Domain gekauft hast, unter DNS oder DNS-Einstellungen.

If the form wants the whole name: *.{}
Will das Formular den ganzen Namen: *.{}

At home or in an office, take the router's address and forward ports 80 and 443 to this server.
Zu Hause oder im Büro nimmst du die Adresse des Routers und leitest die Ports 80 und 443 an diesen Server weiter.

How do I add a DNS record at my domain provider? Type A, name *.{}, value {}, name servers of {}
Wie lege ich bei meinem Domain-Anbieter einen DNS-Eintrag an? Typ A, Name *.{}, Wert {}, Nameserver von {}

How do I add a DNS record at my domain provider? Type A, name *.{}, value {}
Wie lege ich bei meinem Domain-Anbieter einen DNS-Eintrag an? Typ A, Name *.{}, Wert {}
WORDS
}
