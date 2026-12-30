> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Einen Server hinzufügen

Gib der Plattform mit einem weiteren Server mehr Platz, und sag, wo er steht.

Die Plattform läuft auf einem Server oder auf mehreren: deinen eigenen, bei einem Hoster gemieteten, im Büro oder virtuellen. Füge einen hinzu, wenn sie um mehr Platz bittet, oder damit deine Apps den Verlust eines Servers überstehen: Ab zwei Servern behält jede eine zweite Kopie ihrer Daten.

## Prüfen, ob du einen brauchst

1. Öffne Server, `https://console.cloud.example.com/machines`.
2. Sieh dir das Bild an: Jeder Server ist ein Kasten an seinem Standort, in den du von oben hineinsiehst: ein Block je Kern des Prozessors, sein Arbeitsspeicher und seine Festplatte. Seine Apps stehen darunter, und wo der Arbeitsspeicher fast voll ist, auch **Arbeitsspeicher freimachen**: Ein Agent zieht dann eine App auf einen Server mit Platz um. Wer doppelt so viel hat, ist doppelt so groß gezeichnet, und alles ist so voll, wie es gerade ist. Klicke auf einen Kasten für die letzten 24 Stunden und die Einzelheiten.
3. **Was, wenn einer ausfällt?** markiert jeden Server, für den die anderen einspringen könnten, mit einem Haken, und einen, für den sie es nicht könnten, mit einer Warnung. Klicke auf einen: Du siehst, welche seiner Apps auf den anderen neu starten, welche aus einem Backup zurückkommen und welche keinen Platz fänden.
4. **Auslastung** zeigt die Last aller Prozessoren in den letzten 24 Stunden, **Platz für mehr**, wie viel den Apps zugesagt ist, wie viel frei ist und wie viel höchstens gebraucht wurde. Wird der Platz knapp, sagt es der Agent oben und bietet **Server hinzufügen** an.

Von selbst zieht deswegen nichts um: Du fügst einen Server hinzu oder bittest einen Agenten, eine App auf einen mit Platz zu verschieben. Im Hosting mit einem Budget bucht die Plattform den Server von selbst ([Im Hosting einen Server buchen](https://get.eigen-platform.com/docs/de/guide/machine-booking.md)).

## Einen Server hinzufügen

Bevor du anfängst: Du brauchst die Rolle Admin und einen Server mit Ubuntu 24.04 LTS oder 26.04 LTS, x86_64 oder arm64, mindestens 2 GB Arbeitsspeicher, 15 GB freier Festplatte und Root-Zugriff. Ubuntu LTS ist das Betriebssystem: Beim Bestellen wählst du es aus einer Liste.

1. Sorge dafür, dass der neue Server den ersten Server der Plattform erreicht. Stehen beide in einem privaten Netz (dem eines Hosters, im LAN oder VPN), ist nichts weiter nötig. Sonst öffne auf jedem Server TCP 6443 und UDP 51820, nur für die Adressen der anderen Server, nie für das ganze Internet.
2. Klicke auf der Seite Server auf **Server hinzufügen**, den freien Platz neben deinen Servern, und dann auf **Ich habe einen**. Unter **Führ einen Befehl darauf aus** stehen ein Befehl und ein Beitrittsschlüssel, mit **Kopieren** und **Schlüssel kopieren**. Im Hosting buchst du ihn stattdessen ([Im Hosting einen Server buchen](https://get.eigen-platform.com/docs/de/guide/machine-booking.md)).
3. Öffne auf dem neuen Server das Fenster für Befehle, das Terminal, als root (die meisten Hoster haben dafür einen Knopf auf der Seite des Servers, oft heißt er Konsole) oder mit einem Benutzer, der `sudo` verwenden darf. Es muss ein Terminal sein, vor dem du sitzt, kein automatischer Schritt.
4. Führe `curl -fsSL https://api.cloud.example.com/v0/nodes/join.sh | bash` aus.
5. Fragt er nach dem Beitrittsschlüssel, füge ihn ein. Beim Eingeben ist nichts zu sehen.

Ergebnis: Der Server erscheint innerhalb weniger Minuten auf der Seite Server, und sie sagt es dir. Seine ersten Kurven kommen ein paar Minuten später. Neue Apps kommen eher auf ihn als auf den ersten Server.

## Sagen, wo er steht

1. Klicke auf den Server.
2. Klicke unter **Wo er steht** auf **Ändern**.
3. Trag den Standort ein: einen kurzen Namen für ein Land, eine Stadt, ein Büro oder den Hoster. Server mit demselben Namen gehören zu einem Standort.
4. Kreuze **Für sensible Daten freigegeben** an, wenn der Server dir gehört oder du dem Hoster sensible Daten anvertraust.
5. Klicke auf **Speichern**.

Ergebnis: Es zieht nichts um. Die beiden Angaben zählen, wenn du festlegst, wo eine App läuft ([Festlegen, wo eine App läuft](https://get.eigen-platform.com/docs/de/guide/placement.md)).

## Gut zu wissen

- Ein Beitrittsschlüssel ist geheim und gilt für einen Server, eine Stunde lang. Mehrere fügst du nacheinander hinzu, jeden mit einem neuen Schlüssel.
- Agenten sagen dir, welcher Server fehlt, aber hinzufügen musst du ihn, weil er Geld kostet. Mit einem Budget tut es die Plattform selbst, einen nach dem anderen.
- Passten die Apps bei einem Ausfall nicht auf die übrigen Server, empfiehlt die Plattform nur einen weiteren, auch mit Budget.
- Ab dem zweiten Server hält die Plattform dort eine Reserve ihrer eigenen Aufzeichnungen bereit. Hält die Datenbank an oder der Server, auf dem sie läuft, übernimmt die Reserve innerhalb einer Minute, und Änderungen gehen weiter. Niemand muss etwas neu starten.
- Ab dem zweiten Server läuft die API der Plattform, mit der Console und Agenten sprechen, zweimal, auf jedem Server mit Platz einmal. Hält eine an oder fällt ihr Server aus, antwortet sofort die andere, und eine Aufgabe, die du verfolgst, zeigt weiter, was ihr Agent sagt. Anmeldung und Steuerung liegen weiter auf dem ersten Server, ohne ihn geht es also nicht.

## Wenn es nicht klappt

- Der Server erscheint nicht: Der Schlüssel ist abgelaufen, er erreicht den ersten Server nicht über TCP 6443, oder die Prüfung hat ihn abgelehnt (Arbeitsspeicher, Festplatte). Der Befehl nennt den Grund. Behebe ihn und führe den Befehl mit einem neuen Schlüssel noch einmal aus.
- **antwortet nicht** bei einem Server: Apps darauf sind vielleicht ausgefallen oder warten. Sieh bei deinem Hoster nach: Läuft er, erreicht er den ersten Server? Kommt er nicht zurück, siehe [Einen Server herausnehmen](https://get.eigen-platform.com/docs/de/guide/remove-machine.md).
- **Platte wird voll** bei einem Server: Sie ist zu 85 Prozent voll oder wäre es bei diesem Tempo in zwei Wochen ganz. Alte Versionen von Apps zählen beim Tempo nicht: Die löscht der Server von selbst. **Ansehen, was hilft** öffnet die Seite Speicher, die eine Sache empfiehlt. Die Warnung zum Zustand der Plattform sagt gleichzeitig dasselbe. Schon ab 75 Prozent nimmt ein Server keine neue App und gibt keiner mehr Platz, was dort läuft, läuft weiter. Ein anhaltender Fehler auf dem Server steht in seinen Einzelheiten und in der Überschrift ([Den Zustand der Plattform verstehen](https://get.eigen-platform.com/docs/de/guide/health.md)).
- Die Systemplatte eines Servers wird voll: Er speichert die Daten der Apps auf einer eigenen Festplatte, und die andere läuft voll, mit Programmen, Logs und Dateien außerhalb der Plattform. Mach dort Platz, oder vergrößere sie bei deinem Hoster.
- „Eine Festplatte des Servers ... geht kaputt“: Sie sagt es selbst, Dateien darauf wurden beschädigt, oder eine von zwei Platten mit denselben Daten ist weg. Lass sie bald austauschen, vom Hoster oder von der Person, die den Server betreut, und sieh auf der Seite Backups nach, ob die letzten Backups geklappt haben. Hast du einen zweiten Server, nimm diesen zuerst heraus ([Einen Server herausnehmen](https://get.eigen-platform.com/docs/de/guide/remove-machine.md)). Die Warnung verschwindet von selbst: sofort, wenn eine gespiegelte Platte ersetzt und wieder gefüllt ist, nach dem nächsten Neustart, wenn das System die Dateien reparieren konnte.
- Eine Mail sagt, die Festplatte eines Servers sei voll, mit seinem Namen: Er arbeitet nicht mehr richtig und hat sich nicht wie sonst neu gestartet, weil das keinen Platz schafft und die Apps danach vielleicht nicht zurückkämen. Entferne auf der Seite Speicher, was niemand braucht ([Sehen, wie voll der Speicher ist](https://get.eigen-platform.com/docs/de/guide/storage.md)), oder vergrößere die Platte bei deinem Hoster. Sobald wieder Platz ist, geht es von selbst weiter.
- Ein Server zeigt einen Strich statt seiner Werte: Er meldet keine Last. Meist fehlt ihm Platz, oder er erreicht den ersten Server nicht.
- Ein Standort oder eine Freigabe wird abgelehnt: Eine App darauf könnte ihre eigenen Regeln nicht mehr einhalten. Ändere zuerst, wo diese App läuft.

## Details

- Auf dem ersten Server läuft die Plattform selbst (ihre Dienste, die Console, die Anmeldung), und er kann Apps ausführen. Weitere Server führen Apps und die zweite Kopie der API aus. Der erste lässt sich nie herausnehmen. Eine Plattform, die zum Testen auf einem einzelnen Computer installiert ist, nimmt keine weiteren auf.
- Ubuntu 22.04 und Debian 12 oder 13 bekommen eine Warnung und sollten funktionieren. Der Befehl prüft Arbeitsspeicher, Festplatte und System, bevor er etwas ändert. Ein Server mit einem anderen Prozessortyp führt nur Apps aus, für die es passende Images gibt.
- Öffne die Ports in der Firewall des Servers und in der deines Hosters, falls er eine hat. Ohne sie klappt der Beitritt, aber die Server können keine Images und keinen Verkehr austauschen.
- Der Schlüssel endet, sobald ein Server damit beigetreten ist. Die Seite sagt, bis wann er gilt.
- Ein gemieteter virtueller Server zeigt keine eigenen Festplatten, dort erfährt die Plattform nur von beschädigten Dateien, um die Platten kümmert sich der Hoster. Auf einem eigenen Server fragt sie jede Platte einmal in der Stunde (`smartctl -H`, mit der Einrichtung installiert) und sieht nach gespiegelten Platten von Linux (`/proc/mdstat`), nicht nach denen einer RAID-Karte.
- Die Plattform bittet oben auf der Seite Server und auf der Seite Speicher um einen Server, wenn Apps in der Spitze mehr als 80 Prozent des Arbeitsspeichers oder Prozessors brauchen (was sie reservieren, oder das meiste, was die Server in den letzten 7 Tagen gleichzeitig nutzten), wenn eine Platte zu mehr als 75 Prozent voll ist oder es innerhalb von 30 Tagen sein wird (ab dann nimmt er keine neue App und gibt keiner mehr Platz, alte Versionen von Apps, die die Server selbst löschen, zählen nicht), oder wenn die Apps eines Servers bei seinem Ausfall nicht auf die anderen passen würden.
- Ein Schloss an einem Server heißt, dass er für sensible Daten freigegeben ist, ein Standort nennt die Apps, die dort bleiben. Klickst du auf einen Server, zeigt er seine Last der letzten 24 Stunden, seine Apps und darunter Adresse, System, Kubernetes-Version und Prozessortyp. Eine Marke in einer Kurve ist eine Änderung (ein Update, ein Neustart, eine Wiederherstellung). Weitere Hinweise: **wird geleert**, solange er herausgenommen wird, **geplante Arbeiten**, **Update läuft** und **startet neu** bei geplanter Wartung ([Wartung an einem Server planen](https://get.eigen-platform.com/docs/de/guide/planned-work.md)).
- Ein Standort hat höchstens 63 Zeichen, leer heißt keiner, und schon benutzte werden beim Tippen angeboten. Ein Server kann sich Standort oder Freigabe nicht selbst geben. Die Seite Server sehen alle, die die Plattform lesen dürfen. Hinzufügen, beschreiben und herausnehmen ist Sache der Admins.
- Jeder Server behält einen Teil seines Arbeitsspeichers für sich und Kubernetes, der erste mehr, weil dort auch die Steuerung läuft: Bei 8 GB bleiben auf ihm etwa 4,5 GB für die Plattform und die Apps, auf einem weiteren etwa 5,5 GB. Davon nimmt die Plattform auf dem ersten das meiste, er braucht also mindestens 8 GB, empfohlen sind 16 GB. Wird der Arbeitsspeicher trotzdem knapp, hält die Plattform Apps an, bevor der Server stockt: zuerst Builds und Kopien, dann Apps, die mehr nutzen, als sie verlangen, ihre eigenen Dienste zuletzt, und nie die Anmeldung, die Console oder deren Datenbanken. Die Seite Start nennt den Server, der **zu wenig Arbeitsspeicher** hat, mit dem, was dort am meisten braucht, und die angehaltene App. Ops empfiehlt, was zu tun ist.
- Eine Installation, für die kein Server Platz hat, hält an, bevor sie beginnt: Sie sagt, wie viel Arbeitsspeicher oder Festplatte die App braucht und wie viel da ist, und installiert nichts. Füge einen Server hinzu oder entferne eine App, die niemand braucht, und versuche es noch einmal.
- Die zweite Kopie der API braucht auf ihrem Server etwa 160 MB Arbeitsspeicher, höchstens 256 MB. Fehlt einem Server der Platz, bleibt sie neben der ersten, statt eine App anzuhalten, und das nächste Update der Plattform verteilt sie wieder. Auf einem einzelnen Server läuft die API einmal: Eine zweite Kopie dort schützte vor nichts, was ein Neustart nicht in Sekunden behebt.
- Die Reserve der Datenbank der Plattform braucht auf ihrem Server etwa 150 MB Arbeitsspeicher, höchstens 512 MB für die Datenbank selbst, und ihre eigene Kopie der Aufzeichnungen. Solange sie läuft, wartet jeder Schreibvorgang auf sie, eine Übernahme verliert also keine Änderung. Fällt sie aus, macht der erste Server allein weiter, und der Zustand der Plattform sagt es.
- Skripte und Agenten nutzen `listBookings` (was gebucht ist, und das Budget), `bookMachine`, `askMachineBudget`, `endMachineBudget`, `createJoin`, `listNodes`, `nodeUsage` (die Auslastung eines Servers über eine Stunde, einen Tag oder eine Woche), `capacity` und `describeMachine`.
