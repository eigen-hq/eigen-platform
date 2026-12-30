> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Sehen, ob du geschützt bist

Eine Seite beantwortet, ob die Plattform geschützt ist: ihre Schutzschichten, was auf eine Entscheidung wartet, die Anmeldungen des Monats und wer alles ändern kann.

Die Seite Sicherheit beantwortet eine Frage: Sind wir geschützt? Öffne sie unter `https://console.cloud.example.com/security`. Admins und Auditoren sehen sie. Auditoren lesen alles und ändern nichts.

## Die Antwort lesen

Die Überschrift zählt die Schutzschichten, die vollständig sind, etwa vier von sieben, und nennt, was offen ist. Das Bild darunter zeichnet sie als Schalen um dein Haus, die äußerste zuerst. Eine Schale mit Lücke ist nicht vollständig. Jede Schicht zeigt, was die Plattform misst, nie nur eine Einstellung:

- **Zwei-Faktor-Anmeldung**: wie viele Personen mit Konto nach dem Passwort einen Code vom Handy eingeben und wer sich nur mit Passwort anmeldet.
- **Angriffe**: ob jeder Schutz an ist und was am letzten Tag abgefangen wurde ([Wie sich die Plattform schützt](https://get.eigen-platform.com/docs/de/guide/protection.md)).
- **Laufende Apps**: ob der Sensor jeden Server überwacht und ob ein Alarm auf dich wartet ([Wenn eine App etwas Verdächtiges getan hat](https://get.eigen-platform.com/docs/de/guide/sensor.md)).
- **Dateien und Mails**: ob der Scanner Uploads und Mails prüft und was er festhält.
- **Pakete**: ob in einer App ein als schädlich bekanntes Paket gefunden wurde.
- **Bekannte Lücken**: ob eine App eine ernste bekannte Sicherheitslücke hat, die ein wartendes Update schließen würde ([Bekannte Sicherheitslücken in deinen Apps schließen](https://get.eigen-platform.com/docs/de/guide/holes.md)).
- **Updates**: ob eine App älter ist als die Version im Katalog ([Apps aktuell halten](https://get.eigen-platform.com/docs/de/guide/updates.md)).

Klicke auf eine Schicht, um zu sehen, was dahintersteht: die Personen, Adressen, Alarme oder Apps, jedes führt zu seiner Seite. Konnte die Plattform eine Schicht gerade nicht lesen, steht es dort, und die Überschrift behauptet dann nie, dass du geschützt bist.

## Entscheiden, was auf dich wartet

**Wartet auf dich** ganz oben enthält, was nur eine Person entscheidet:

- Eine App, die der Sensor vom Netz getrennt hat: Klicke auf **Entscheiden, wie sie zurückkommt**, oder lies zuerst unter **Was die App getan hat** den Alarm.
- Ein Alarm, den Ops nicht beurteilen konnte: Klicke auf **Vom Netz trennen** und dann auf **Ja, vom Netz trennen**, oder auf **Das ist harmlos**.
- Eine App mit einem als schädlich bekannten Paket: **Entscheiden ›** öffnet die App.

Auditoren sehen dasselbe ohne die Knöpfe.

## Eine Schicht verbessern

- Unter **Zwei-Faktor-Anmeldung** macht **Von allen verlangen** sie ab der nächsten Anmeldung zur Pflicht, wenn sie es noch nicht ist ([Regeln für die Anmeldung festlegen](https://get.eigen-platform.com/docs/de/guide/sign-in-rules.md)).
- **Blockiert** zeigt, was in den letzten 14 Tagen abgefangen wurde, als Hügel, und warum. Eine junge Plattform zeigt weniger Tage, denn aufbewahrt werden 30. Öffne, wer gerade blockiert ist, und klicke neben einer Adresse, die hinein soll, auf **Zugriff erlauben**. Gezählt wird erst ab dem Tag, an dem die Erkennung läuft.
- **Schutzfunktionen** zeichnet jeden Schutz als Durchgang in einer Mauer um deine Server: Was er aufhält, steht davor, oder geht hindurch, wenn er offen ist. Einer, der geschlossen sein sollte, ist gelb. Ein Admin legt den Schalter darin um und ändert die Zahlen daneben ([Wie sich die Plattform schützt](https://get.eigen-platform.com/docs/de/guide/protection.md)).

Zwischen den Karten schlägt der Agent vor, was er selbst schließen kann: einen offenen Durchgang, die Pflicht zum Code vom Handy oder ein Konto, das lange niemand genutzt hat. Klicke auf seinen Knopf, dann ist es erledigt, mit **Rückgängig** daneben.

## Anmeldungen und Konten

**Anmeldungen** zeichnet die letzten 30 Tage: die Anmeldungen bei der Console und den Apps und daneben die gescheiterten Versuche. „Nichts Ungewöhnliches“ steht dort, solange heute nicht weit mehr Versuche scheitern als an einem normalen Tag. Darunter stehen die Apps, bei denen sich heute jemand angemeldet hat. Gezählt werden Anmeldungen, nicht die Nutzung: Wer angemeldet bleibt, meldet sich nicht neu an.

**Konten** zeigt, wer alles ändern kann: die Admins und getrennt davon die Skripte mit vollen Rechten. Nimm einem Skript diese Rechte, wenn es sie nicht braucht: Wer seinen Schlüssel findet, kann dasselbe. Darunter stehen die Konten, die eine Weile niemand genutzt hat. Jedes führt zur Person auf der Seite Team, wo du ein überflüssiges Konto sperrst.

## Gut zu wissen

- Die Seite liest alle 30 Sekunden neu.
- Die letzte Zeile nennt die letzte Aktion, die die Sicherheit berührte. Der Link daneben öffnet das Aktivitätsprotokoll ([Das Aktivitätsprotokoll lesen](https://get.eigen-platform.com/docs/de/guide/audit.md)).
- Noch nicht zu sehen: ob Daten und Verbindungen verschlüsselt sind. Bekannte Lücken stammen aus öffentlichen Listen. Eine, die noch niemand gemeldet hat, steht nicht darin.
