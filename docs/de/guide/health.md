> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Den Zustand der Plattform verstehen

Lies die Seite Start von oben nach unten, und erfahre, was die Plattform prüft und wonach die Agenten gesehen haben.

Die Plattform überwacht sich selbst, damit du es nicht musst. Start, die erste Seite der Console, sagt dir auf einen Blick, ob alles in Ordnung ist, und was zu tun ist, wenn nicht.

## Start lesen

1. Öffne Start, `https://console.cloud.example.com/`.
2. Lies die Überschrift. Sie sagt „Alles läuft“, wie viele Dinge dich brauchen, oder was als Erstes ausgefallen ist („Wiki ist ausgefallen“). Die Zeile darunter ergänzt das eine, was du wissen solltest: was am letzten Tag ausgefallen war und wieder läuft, dass deine Daten noch keine Kopie haben, oder was dich besser schützen würde, mit einem Link dorthin.
3. Beantworte die Karten darunter: eine Änderung, die auf dein OK wartet (**Ja, mach das**, **Nein**, **Später**), ein To-do von einem Agenten, eine Frage, ein Recht, um das er bittet, oder eine Anfrage aus dem Team. Änderungen und To-dos beantwortest du in der Karte, die anderen öffnen sich dort, wo du antwortest. Sind es mehr als zwei, führt der Link darunter zu allen.
4. Du wolltest etwas Bestimmtes? Die Reihe darunter führt direkt hin: **Jemanden einladen**, **App hinzufügen**, **Etwas wiederherstellen**, **Nachweis für Prüfer** (für Admins).
5. Unter **Was passiert ist** siehst du, was ausgefallen war und was sich seit deinem letzten Besuch geändert hat, mindestens einen Tag und höchstens eine Woche zurück. Die Zeilen laufen über diese Zeit, jede mit Namen und Zahl: was ausgefallen war, die Backups, was die Agenten und was Personen geändert haben. Darunter stehen die Ausfälle in Worten. Klicke auf einen für seine Seite.
6. Sieh dir die Kacheln an: Apps, Backups, Sicherheit, Speicher und KI, jede mit einer Aussage und einem Bild. Eine rote braucht dich. Klicke auf eine Kachel für Einzelheiten und auf **Seite öffnen ›** für die Seite dazu. Alles andere findest du in der Leiste links.

Ergebnis: Du weißt, ob alles in Ordnung ist, und wenn nicht, was fehlt und wer sich darum kümmert.

Tipp: Um den Grund zu erfahren, frag im Fragefeld, etwa „Warum ist das Wiki neu gestartet?“. Ops liest Befunde, Logs und Änderungen und sagt, was es geprüft, ausgeschlossen hat und vorschlägt.

## Was die Plattform prüft

Jede Minute prüft die Plattform, was unter den Apps läuft: die Server, ihre eigenen Dienste und Datenbanken, den Speicher, die Zertifikate, und ob ihre Prüfungen noch laufen. Ein Fehler zählt erst, wenn er eine Weile anhält, ein kurzer Neustart löst also nie einen aus. Die Einzelheiten zu **Speicher** führen jeden Befund mit Grund und Beginn auf. Kümmert sich ein Agent um eine Warnung, steht seine Aufgabe unter **Agenten**: in Arbeit, gelöst oder noch da, mit dem, was er gefunden hat. Befunde gibt es in drei Arten:

- Ein Problem: ein bestätigter Fehler unter den Apps, etwa ein Server, der nicht bereit ist.
- Eine Warnung: etwas, das die Plattform noch nicht aufhält, aber bald würde, etwa eine App ohne genug Arbeitsspeicher, eine volllaufende Festplatte oder eine App ohne brauchbares Backup.
- Geplante Wartung an einem Server, mit einer Uhr: Fehler, die sie erklärt, sind kein Problem und lösen keine Mail aus, bis sie endet ([Wartung an einem Server planen](https://get.eigen-platform.com/docs/de/guide/planned-work.md)).

Jedes Problem und jede Warnung geht an Ops, als eine Aufgabe je Ursache, ohne dass jemand fragt. Es findet die Ursache, behebt, was die Plattform rückgängig machen kann, etwa zu wenig Arbeitsspeicher für eine App, und legt dir als To-do hin, was nur du tun kannst, mit dem Weg dorthin ([Die Agenten fragen](https://get.eigen-platform.com/docs/de/guide/agents.md)). Über Gelöstes bekommt niemand eine Mail. Du bekommst eine, wenn es dich braucht ([Warnungen per Mail oder Chat bekommen](https://get.eigen-platform.com/docs/de/guide/warnings.md)).

## Was sich verschoben hat

Frag den Agenten danach, etwa „Was hat sich diese Woche an der Antwortzeit vom Wiki geändert?“. Er vergleicht jede App und jeden Server über den letzten Tag oder die letzte Woche mit der Zeit davor: Erreichbarkeit, Antwortzeit, Serverfehler, Arbeitsspeicher und Prozessor, und sagt, welche Aktionen in dieser Zeit liefen, etwa ein Update. Dass beides zusammenfällt, beweist nicht, dass die Aktion schuld war.

## Wenn es nicht klappt

- Eine App ist ausgefallen oder antwortet nicht: Öffne sie unter Apps, `https://console.cloud.example.com/apps`, oder frag Ops ([Eine App mit Problemen reparieren](https://get.eigen-platform.com/docs/de/guide/app-problems.md)). Nach einer gescheiterten Änderung läuft die App weiter wie zuvor.
- Bei einem Server steht auf der Seite Server **antwortet nicht**: Sieh bei deinem Hoster nach ihm. Nach 30 Minuten kannst du ihn für verloren erklären ([Einen Server herausnehmen](https://get.eigen-platform.com/docs/de/guide/remove-machine.md)).
- Eine Warnung zur Festplatte: Mach Platz oder füge einen Server hinzu. Die Warnung nennt, was den Platz braucht: Daten, Images oder der Rest. Der Agent sagt in seiner Antwort, wie lange er noch reicht.
- Die Plattform ist zu voll: 80 Prozent ihres Arbeitsspeichers oder Prozessors sind vergeben. Der Agent sucht zuerst nach Apps, die mehr verlangen, als sie nutzen, bevor er einen weiteren Server empfiehlt.
- „Der Namensdienst übernimmt die Adresse der Plattform nicht“: Sie antwortet noch, aber nach einem Umzug könnte ihr Name zum alten Ort führen, und nach 30 Tagen nimmt der Dienst ihn weg, bis sie wieder durchkommt. Die Warnung nennt die Antwort des Dienstes. Erreicht die Plattform das Internet, sag denen Bescheid, die den Namensdienst betreiben. Sie versucht es alle 10 Minuten erneut.
- „Ein anderer Server belegt den Namen der Plattform“: Sie ist umgezogen, und das hier ist die alte. Beende sie, oder hol den Namen zurück ([Den Server wechseln oder ganz aufhören](https://get.eigen-platform.com/docs/de/guide/move-or-leave.md)).
- „Mails von außen warten beim Absender“: Der letzte Export eines Umzugs hat sie vor einem Tag oder länger angehalten. Bring den Umzug zu Ende, oder klicke auf der Seite Mail, `https://console.cloud.example.com/mail`, auf **Mails wieder annehmen**.
- Eine Warnung kommt sofort wieder: Behebe die Ursache, nicht die Zahl.
- Start sagt, dass gerade nicht alles zu laden war: Die Kacheln dafür kommen von selbst zurück. Tun sie es nicht, haben die eigenen Dienste der Plattform ein Problem.

## Details

- Ein Zeichen am Logo einer App sagt, was los ist: Sie wird aktualisiert oder eingerichtet, der Agent arbeitet daran, oder sie braucht dich. Kein Zeichen heißt, alles ist gut.
- Eine Zeile zur geplanten Wartung sagt, was getan wird und was darauf wartet. Bis sie endet, nennt die Überschrift sie statt eines Problems.
- Probleme heißen zum Beispiel Server, Container auf einem Server, eine Platte, die voll wird, Dienste für einen Teil der Plattform (die Plattform, Datenbanken, Speicher, Zertifikate), Wartet auf Platz auf einem Server, Aussteller der Zertifikate, Datenbank der Anmeldung, Datenbank der Plattform, Zertifikat der Anmeldung (bei einem Zertifikat für alle Adressen: Zertifikat für alle Adressen), Speicher, Datenträger, Messwerte und Prüfungen der Plattform (sie hat 3 Minuten lang nicht geprüft).
- Eine Datenbank bleibt auf ihrer früheren Version: Ein Update brachte eine neue Hauptversion und konnte die Daten nicht umziehen. Sie läuft wie zuvor, nichts ist verloren. Die Plattform versucht es mit ihrem nächsten Update oder nach einer Woche wieder.
- Warnungen, die du nicht einrichten musst: eine App, die in den letzten 10 Minuten am Arbeitsspeicher scheiterte; eine, die immer wieder abstürzt, mit 3 oder mehr Neustarts; eine, die 5 Minuten lang bei 90 Prozent ihres Arbeitsspeichers liegt (ein Teil der Plattform warnt nur, wenn er innerhalb eines Tages nach seinem Start daran scheiterte: Einer, der von selbst zurückkam, braucht niemanden); ein Zertifikat, dem nur noch ein Sechstel seiner Laufzeit bleibt; ein Server, der die Sicherheitsupdates seines Systems nicht selbst installiert oder seit mehr als 14 Tagen auf den nötigen Neustart wartet ([Wartung an einem Server planen](https://get.eigen-platform.com/docs/de/guide/planned-work.md)); eine Festplatte, die zu 85 Prozent voll ist oder es bei diesem Tempo in zwei Wochen ganz wäre; der Platz für Dateien zu 90 Prozent voll ([Sehen, wie voll der Speicher ist](https://get.eigen-platform.com/docs/de/guide/storage.md)); eine App, die Postfächer oder die eigenen Daten der Plattform eine halbe Stunde lang zu 90 Prozent voll, obwohl sie ihnen von selbst mehr Platz gibt ([Eine App mit Problemen reparieren](https://get.eigen-platform.com/docs/de/guide/app-problems.md)); eine App ohne brauchbares Backup, ein Backup-Ziel, dessen stündliche Prüfung scheiterte, Änderungen in einer App, die das Ziel seit einer Stunde nicht erreichen, obwohl es antwortet, Konten oder Aufzeichnungen der Plattform ohne brauchbare Kopie, ein gescheiterter Wiederherstellungstest, eine App, deren Backups sich vier Wochen lang nicht ausprobieren ließen, ein Backup der Postfächer, das seit 26 Stunden nicht hochgeladen ist, beschädigte Kopien der Postfächer im Backup-Ziel; bei einer Adresse vom Namensdienst eine, die er seit 26 Stunden nicht übernimmt; ein Admin, dessen Adresse der Mailserver ablehnt; die Messwerte, wenn ihr Speicher eine halbe Stunde nicht antwortet; Mail auf einer Sperrliste, ein fehlender DNS-Eintrag, eine MTA-STS-Richtlinie, die andere Server nennt; eine Plattform, die eine halbe Stunde lang zu 80 Prozent voll ist. Jede Warnung endet bei einem niedrigeren Wert als dem, der sie auslöst.
- Ein Vorfall öffnet keine neue Aufgabe, wenn innerhalb der letzten Stunde schon eine entstand, und eine Warnung der Plattform keine innerhalb eines Tages nach der letzten zur selben Ursache. Betrachter und ein Agent, der an einer App arbeitet, sehen einen Befund ohne die Einzelheiten, die andere Apps nennen könnten.
- Jeder Server repariert sich selbst: Ein kleines Programm startet die Software der Plattform neu, wenn sie oder die Container hängen, und danach den Server, höchstens einmal in der Stunde und dreimal am Tag. Über jeden solchen Neustart bekommen die Admins eine Mail. Ist die Festplatte voll, startet es nicht neu, weil das keinen Platz schafft, und bittet dich per Mail, welchen zu machen. Ein Server, der auch danach nicht läuft, bleibt dir, mit einer Mail je Vorfall. Während einer geplanten Wartung tut es nichts.
- Als verschoben gilt eine Erreichbarkeit ab 1 Punkt Unterschied, sonst ein Viertel und mindestens 50 ms, ein Fehler in der Stunde, 64 MiB Arbeitsspeicher oder 50 Millicores. Die Werte bleiben 30 Tage, persönliche Apps fehlen, und Warnungen verschickt das nicht. Agenten nutzen `cellHealth` und `trends`.
