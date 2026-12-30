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

For example cell.example.com. To restore a lost cell, paste the code from its emergency sheet.
Zum Beispiel cloud.example.com. Um eine verlorene Plattform wiederherzustellen, füge den Code vom Notfallblatt ein.

A domain you own, or a part of it, such as cell.example.com.
Eine Domain, die dir gehört, oder ein Teil davon, zum Beispiel cloud.example.com.

This is not a domain. It looks like cell.example.com.
Das ist keine Domain. Sie sieht aus wie cloud.example.com.

This is not the whole code. Copy it again with the button on the sheet.
Der Code ist nicht vollständig. Kopiere ihn noch einmal über den Button auf dem Notfallblatt.

Domain
Domain

Server
Server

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

Add this at your domain provider:
Trage das bei deinem Domain-Anbieter ein:

Your domain still leads to the lost server ({}). Change this at your domain provider:
Deine Domain führt noch zum verlorenen Server ({}). Ändere das bei deinem Domain-Anbieter:

Your domain leads to another server ({}). Change this at your domain provider:
Deine Domain führt zu einem anderen Server ({}). Ändere das bei deinem Domain-Anbieter:

The AAAA record leads to another server ({}). Change this at your domain provider:
Der AAAA-Eintrag führt zu einem anderen Server ({}). Ändere das bei deinem Domain-Anbieter:

The AAAA record leads to another server ({}). Delete it at your domain provider.
Der AAAA-Eintrag führt zu einem anderen Server ({}). Lösche ihn bei deinem Domain-Anbieter.

{} is managed at {}
{} verwaltest du bei {}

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

This server only knows its private address ({}). Your hoster shows the public one. Behind a router, take the router's and forward ports 80 and 443 to this server.
Dieser Server kennt nur seine private Adresse ({}). Die öffentliche zeigt dir dein Hoster. Hinter einem Router nimmst du dessen Adresse und leitest die Ports 80 und 443 an diesen Server weiter.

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

*.{} leads to {}, which has to forward ports 80 and 443 here. A router that forwards the apps' ports too? Run this again with CELL_PUBLIC_IP={}
*.{} führt zu {}. Von dort müssen die Ports 80 und 443 hierher weitergeleitet werden. Leitet ein Router auch die Ports der Apps weiter? Dann führe den Befehl noch einmal mit CELL_PUBLIC_IP={} aus.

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

Last lines of {}:
Letzte Zeilen von {}:

This command failed (exit {}):
Dieser Befehl ist fehlgeschlagen (Code {}):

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

A browser only knows the name. The internet has to tell it which server that is, like a phone book tells a number. One entry with a star does it for every app at once.
Der Browser kennt nur den Namen. Welcher Server dazugehört, schlägt er im Internet nach, wie eine Nummer im Telefonbuch. Ein Eintrag mit Stern reicht für alle Apps auf einmal.

Where you manage your domain. That is mostly where you bought it; the yearly bill for the domain names the company.
Dort, wo du deine Domain verwaltest. Meist ist das die Firma, bei der du sie gekauft hast. Ihr Name steht auf der jährlichen Rechnung für die Domain.

Open your domain there, then its DNS settings. You see a list of entries with a type, a name and a value. Add one, and leave the others as they are.
Öffne dort deine Domain und dann ihre DNS-Einstellungen. Du siehst eine Liste von Einträgen mit Typ, Name und Wert. Füge einen hinzu und lass die anderen, wie sie sind.

If the form does not add {} by itself, enter the whole name: {}
Hängt das Formular {} nicht selbst an, trage den ganzen Namen ein: {}

The name servers of {} belong to {}.
Die Nameserver von {} gehören zu {}.

I am installing my company's software on a server of my own and have never changed a DNS entry. My domain is {}.
Ich installiere die Software meiner Firma auf einem eigenen Server und habe noch nie einen DNS-Eintrag geändert. Meine Domain ist {}.

It needs this entry: type A, name {}, value {}.
Sie braucht diesen Eintrag: Typ A, Name {}, Wert {}.

First ask me at which company I manage the domain. Then lead me there one click at a time and wait for my answer each time. If something looks different, ask me what I see. Never ask me for a password.
Frag mich zuerst, bei welcher Firma ich die Domain verwalte. Führe mich dann dort Klick für Klick und warte jedes Mal auf meine Antwort. Sieht etwas anders aus, frag mich, was ich sehe. Frag mich nie nach einem Passwort.
WORDS
}
