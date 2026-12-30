> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Von Microsoft 365 oder Google Workspace umziehen

Alle kommen mit, samt Mails, Kalendern, Kontakten und Dateien. Die Plattform kopiert, während alle weiterarbeiten, und du sagst, wann gewechselt wird.

Dein Team kommt mit seinen Konten herüber und bringt Mails, Kalender, Kontakte und Dateien mit, dazu geteilte Postfächer, Verteiler und die Dateien der Teams. Am alten Ort liest die Plattform nur und ändert nichts. Niemand merkt etwas, bis du es sagst, und wenn du es dir anders überlegst, ist alles wie vorher.

Bevor du anfängst: Du brauchst am alten Ort die Rechte zum Verwalten (bei Microsoft globaler Administrator, bei Google Super Admin) und musst die Einträge deiner Domain ändern können. Mails kommen mit, wenn die Plattform einen eigenen Mailserver hat ([Den Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md)), Dateien, wenn es eine App dafür gibt, zum Beispiel Nextcloud.

## Der Plattform Zugang geben

1. Klicke auf der Startseite auf **Von Microsoft oder Google umziehen**. Das steht dort in den ersten Monaten und solange eure Mails noch bei einem der beiden liegen. Jederzeit kommst du über `https://console.cloud.example.com/move` dorthin. Wähle, wo ihr heute seid.
2. Bei Microsoft: Klicke auf **Kopieren und Microsoft öffnen**, füge den Code ein und melde dich an. Bei Google: Klicke auf **Befehl kopieren und Google öffnen**, füge ihn in das schwarze Fenster ein, drücke Enter und klicke danach auf der Seite, die dir die Plattform zeigt, auf „Autorisieren“.

Dann sieht die Plattform nach, wer dort arbeitet und was alle haben. Das dauert ein bis zwei Minuten.

## Kopieren

1. Geh die Liste durch. Vorgeschlagen sind alle, die dort noch arbeiten. Schalte aus, wer nicht mitkommen soll.
2. Klicke auf **Kopieren starten**. Alle arbeiten weiter wie bisher. Wie lange es dauert, hängt von der Menge ab: Stunden bei ein paar Personen, Tage bei einer großen Firma. Die Seite sagt zuerst, was sie vorbereitet, dann, wessen Mails und Dateien unterwegs sind, und wie lange es ungefähr noch dauert, sobald sich das abschätzen lässt. Was dort neu dazukommt, kommt laufend nach. Müssen die Dateien noch auf ihre App warten, sagt es die Seite, und gezählt wird nur, was wirklich hier ist. Gibt es gar keine solche App, bleiben sie am alten Ort. Richte die empfohlene ein, jetzt oder nach dem Wechsel, dann kommen sie von selbst nach.
3. Vor dem Wechsel braucht deine Domain einen neuen Eintrag, dort, wo deine Firma sie bezahlt. Er zeigt, dass die Domain euch gehört, und ändert sonst nichts. Es eilt nicht: Die Seite fragt danach, sobald alles hier ist. Willst du es früher erledigen, klicke unten auf der Seite auf **Jetzt schon vorbereiten**. Mit **Eintrag zeigen** kopierst du ihn selbst dorthin, und **Das macht jemand anderes für uns** gibt dir eine Nachricht für die Person, die sich um die Domain kümmert.

## Wechseln

1. Ist alles hier, sagt es die Seite. Such dir einen ruhigen Moment aus, etwa abends oder am Freitag, und klicke auf **Jetzt wechseln**, dann auf **Ja, jetzt wechseln**.
2. Die Plattform holt den letzten Rest. Danach finden alle eine Einladung in ihrem gewohnten Postfach, wählen ein Passwort und arbeiten ab dann hier.
3. Ändere die Einträge deiner Domain, die die Seite jetzt zeigt. Bis sie gelten, holt die Plattform neue Mails weiter vom alten Ort ab, damit keine verloren geht.

Ergebnis: Deine Firma arbeitet hier. Kommen neue Mails seit einer Woche von selbst hier an, gibt die Plattform ihren Zugang am alten Ort auf, und der Umzug ist fertig. Fehlen noch Dateien, wartet sie darauf, höchstens 60 Tage nach dem Wechsel. Sieh dir danach den alten Vertrag an. Liegt dort noch etwas, nennt es die Seite und sagt, wie es hierher kommt. Hol das zuerst.

## Was nicht mitkommt

Passwörter, Nachrichten in Teams oder Google Chat, Formulare und Websites, buchbare Räume und Links zu einzelnen Dateien, die jemand geteilt hat. Bevor du anfängst, nennt die Seite, was davon dich betrifft.

## Wenn es nicht klappt

- Microsoft nimmt den Code nicht: Öffne **Microsoft nimmt den Code nicht?** und melde dich stattdessen über den Link an. Erlaubt deine Firma beides nicht, hilft [Den Zugang für den Umzug von Hand erstellen](https://get.eigen-platform.com/docs/de/guide/move-access-by-hand.md).
- „Dieses Konto darf der Plattform keinen Zugriff geben“: Melde dich als globaler Administrator an.
- Bei einer Person steht, dass etwas noch nicht herüberkommt: Die Plattform versucht es alle paar Minuten erneut. Öffne die Zeile, um zu sehen, was es ist. Du kannst die Person auch weglassen und ohne sie wechseln.
- Nicht alles passt auf den Server: Klicke auf **Mehr Platz schaffen** oder lass weg, wer am meisten hat.
- Du willst doch nicht: **Umzug stoppen**. Am alten Ort hat sich nichts geändert. Wer und was schon hier ist, bleibt hier.

## Details

- Dateien landen bei jeder Person in einem neuen Ordner namens OneDrive oder Google Drive. Die Dateien eines Teams liegen in einem Ordner, der mit seinen Personen geteilt ist. Googles eigene Dokumente kommen als Word-, Excel- und PowerPoint-Dateien.
- Wer hier schon ein Konto hat, behält es samt Postfach und Passwort. Wer den gleichen Namen trägt wie jemand anderes, bekommt einen anderen Anmeldenamen. Die alte Adresse funktioniert weiter.
- Termine kommen ohne Mail an die Gäste. Was jemand hier während des Kopierens ändert oder löscht, bleibt so.
- Ein Assistent kann das alles mit dir machen: Er liest den Stand mit `getSwitchover`, beginnt mit `startSwitchover`, wählt mit `chooseSwitchover`, wer mitkommt, und kopiert mit `copySwitchover`. Der Wechsel selbst (`switchOver`) wartet immer auf deine Genehmigung.
- Bei Microsoft erstellt die Plattform eine eigene Registrierung, die nur lesen darf, und löscht sie am Ende. Bei Google ist es ein Schlüssel, der nur lesen darf. Auch ihn löscht sie am Ende, das leere Projekt bleibt und kostet nichts.
- Mit dem Wechsel ändert sich die Mail-Domain der Plattform ([Deine eigene Mail-Domain nutzen](https://get.eigen-platform.com/docs/de/guide/mail-domain.md)).
