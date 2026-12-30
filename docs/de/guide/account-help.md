> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Helfen, wenn die Anmeldung nicht klappt

Bei einem vergessenen Passwort hilft man sich selbst. Was du bei einem verlorenen Handy, einem gestohlenen Passwort oder einem gesperrten Konto tust.

Die meisten kommen allein wieder hinein: Die Anmeldeseite schickt ihnen einen Link für ein neues Passwort. Du hilfst, wenn das Handy weg ist, das Konto gesperrt ist oder keine Mail ankommt. Alles beginnt auf dem Blatt der Person: Öffne **Team und Zugriff**, `https://console.cloud.example.com/team`, und klicke im Organigramm auf sie. Wer Hilfe braucht, bei dem steht es oft schon auf der Kachel.

Bevor du anfängst: Du brauchst die Rolle Admin. Bei deinem eigenen Konto hilft ein anderer Admin. Du bist der einzige? Siehe „Du bist der einzige Admin“.

## Jemand hat das Passwort vergessen

Die Person klickt auf der Anmeldeseite auf „Passwort vergessen?“ und gibt Anmeldenamen oder Mailadresse ein. Innerhalb einer Minute kommt eine Mail mit einem Link, sie wählt ein neues Passwort und meldet sich damit an. Der Link gilt einmal, eine Stunde lang, und nach dem Code vom Handy wird weiter gefragt. Auch jeder Schritt danach wartet eine Stunde, niemand muss sich beeilen.

Schick selbst einen Link, wenn das nicht ankommt: Die Plattform verschickt noch keine Mails, oder ihre Mails gehen in ein Postfach hier, das sich erst nach der Anmeldung öffnet. Klicke auf dem Blatt unter **Passwort** auf **Link senden**.

Damit wählt sie ein neues Passwort, per Mail oder mit einem Einmalpasswort, das du weitergibst ([Eine Person hinzufügen](https://get.eigen-platform.com/docs/de/guide/people.md)).

Oder sag einem Agenten: „Paul hat sein Passwort vergessen.“ Verschickt die Plattform Mails, hat Paul den Link kurz darauf.

## Jemand anderes kennt vielleicht das Passwort

Es wurde auf einer falschen Seite eingegeben, stand auf einem Zettel, oder im Konto passiert etwas, das die Person nicht war. Warte nicht auf ein neues, und sperre sie nicht aus.

1. Klicke auf dem Blatt unter **Passwort** auf **Jemand kennt es**.
2. Bestätige mit **Jetzt beenden**.

Oder sag einem Agenten, was passiert ist: „Lena hat ihr Passwort auf einer falschen Seite eingegeben. Mach es unbrauchbar.“

Ergebnis: Das alte Passwort öffnet ab sofort nichts mehr. Alle, die damit angemeldet waren, sind auf jedem Gerät draußen, und App-Passwörter, Mail-Passwörter und verbundene Assistenten enden ebenfalls. Lena bekommt eine Mail mit einem Link für ein neues, ohne Mailversand bekommst du ein Einmalpasswort zum Weitergeben. Ihr zweiter Faktor bleibt.

Hinweis: Ein neuer Link allein genügt dafür nicht, „Passwort vergessen?“ auch nicht. Nach **Link senden** gilt das alte Passwort, bis die Person ein neues gewählt hat.

## Jemand hat ein neues Handy

Ist das alte noch da, braucht die Person niemanden: In den Einstellungen klickt sie unter **Passwort und Handy** auf **Neues Handy**, scannt den Code mit dem neuen und entfernt das alte ([Wie die Anmeldung funktioniert](https://get.eigen-platform.com/docs/de/guide/sign-in.md)). Nur wenn ein Handy weg ist, musst du es zurücksetzen.

## Das Handy ist verloren

Das beendet auch Passwort, App-Passwörter, Sitzungen und Mail-Passwörter, denn ohne Handy würde die Anmeldung den Code überspringen. Sag es der Person vorher: Sie richtet Mail auf jedem Gerät neu ein.

1. Klicke auf dem Blatt unter **Zwei-Faktor-Anmeldung** auf **Ging verloren**.
2. Bestätige mit **Sperren und Link schicken**.
3. Sorge dafür, dass die neue Einladung ankommt: per Mail, oder gib das Einmalpasswort weiter, das das Blatt zeigt.

Ergebnis: Mit der Einladung wählt die Person ein neues Passwort. Verlangt die Plattform einen Code vom Handy (zweiter Faktor), verbindet sie das neue bei der nächsten Anmeldung.

Hinweis: Die Einladung ist der einzige Weg zurück.

## Du bist der einzige Admin

Du kommst selbst nicht mehr hinein, und niemand sonst hat die Rolle Admin? Über das eingebaute Konto `admin` geht es.

1. Melde dich auf dem ersten Server der Plattform an und führe das aus: `sudo k3s kubectl -n cell-system get secret identity-admin -o jsonpath='{.data.password}' | base64 -d`. Es zeigt das Passwort von `admin`.
2. Öffne die Console und melde dich damit als `admin` an.
3. Öffne **Team und Zugriff**, klicke auf dich und tu, was passt: **Link senden** bei vergessenem Passwort, **Ging verloren** bei verlorenem Handy.
4. Melde dich ab und mit deinem eigenen Konto wieder an.
5. Gib noch jemandem die Rolle Admin, damit dir beim nächsten Mal jemand helfen kann ([Wer was darf](https://get.eigen-platform.com/docs/de/guide/roles.md)).

## Ein Konto entsperren

Klicke auf dem Blatt einer gesperrten Person auf **Entsperren**.

Bis dahin sagt ihre offene Seite, dass das Konto vorerst gesperrt ist und welche Admins es entsperren, die Anmeldeseite sagt, dass es geschlossen ist. Danach meldet sie sich mit dem bisherigen Passwort und zweiten Faktor an. App-Passwörter und Mail-Passwörter, die durch die Sperre endeten, bleiben beendet. Schick einen Link, und erstelle für Mails ein neues Mail-Passwort.

## Gut zu wissen

- Eine Einladung per Mail braucht eine Mailadresse. Fehlt sie, klicke auf dem Blatt neben **Mail geht an** auf **Hinzufügen**, trage sie ein und schick dann den Link. Dasselbe Formular ändert den Namen, der Anmeldename bleibt. Gehen die Mails in ein Postfach hier, gibt es statt eines Links ein Einmalpasswort, denn das Postfach öffnet sich erst nach der Anmeldung.
- Die eigene Mailadresse ändert jede Person selbst in den Einstellungen ([Den Agenten sagen, wie du es magst](https://get.eigen-platform.com/docs/de/guide/agents-and-you.md)).
- Nach zehn falschen Passwörtern hintereinander pausiert die Anmeldung eine Weile. Das ist keine Sperre und endet von selbst.

## Wenn es nicht klappt

- **Link senden** fehlt: Die Person ist gesperrt. Entsperre sie zuerst.
- Die Einladung für ein gesperrtes Konto wird abgelehnt: Entsperre es und schick sie dann.
- Der Link in der Einladung funktioniert nicht: Er ist nach 7 Tagen abgelaufen, eine neuere Einladung hat ihn beendet, das Passwort ist damit schon gewählt, oder die Mailadresse hat sich seitdem geändert. Die Seite hinter dem Link sagt, was davon. Steht dort, dass jemand anderes angemeldet ist, klickt die Person dort auf **Abmelden** und macht weiter, der Link öffnet sich von selbst wieder. Auf dem Blatt steht **Einladung abgelaufen** mit dem Tag. Klicke auf **Link erneut senden**. Wer sie wann geschickt hat, steht unter **Technische Details**. Eine offene Einladung zeigt genauso **Einladung offen**, und auf der Seite Team gilt die Person als eingeladen, bis sie sich anmeldet. Um eine Einladung zurückzunehmen, klicke dort auf **Zurückziehen**. Wer sich nie angemeldet hat, hat nichts zu verlieren, deshalb geht das Konto mit, und du kannst die Person jederzeit neu einladen.
- Ein richtiges Passwort wird abgelehnt: Zehn falsche Versuche haben die Anmeldung vielleicht für eine Weile gesperrt. Warte.
- Der Code aus der Authenticator-App wird abgelehnt: Vielleicht geht die Uhr des Handys falsch. Sonst trenne das Handy wie oben.
- Das neue Passwort wird abgelehnt: Es ist kürzer, als die Plattform verlangt, oder gleich dem Anmeldenamen ([Regeln für die Anmeldung festlegen](https://get.eigen-platform.com/docs/de/guide/sign-in-rules.md)).
- Nach der Anmeldung kommt wieder die Anmeldeseite: Die Person hat kein Konto, oder es ist gesperrt oder entfernt. Sieh auf der Seite Team nach.
- Die Console sagt, dass etwas nicht geklappt hat: Klicke auf **Neu anmelden**.

## Details

- Dich selbst, das Konto eines Skripts oder Agenten und einen Superuser kannst du nicht entsperren, abmelden oder vom Handy trennen. Das macht ein anderer Admin.
- Hat eine Person keine Authenticator-App verbunden, steht unter **Zwei-Faktor-Anmeldung**, dass sie fehlt oder bei der nächsten Anmeldung kommt, wenn die Plattform sie verlangt. **Ging verloren** gibt es dann nicht, weil nichts zurückzusetzen ist.
- **Name oder Mailadresse ändern** speichert nur, was du geändert hast. Bearbeiten zwei Admins dieselbe Person, überschreiben sie einander nicht. Ein leeres Feld entfernt die Mailadresse. Mit einem Postfach auf der Plattform gehen die Mails ab dann dorthin. Ohne eins kennen Apps die Person unter einer Adresse von der Plattform, `firstname.lastname@cloud.example.com`, und niemand schreibt ihr. In beiden Fällen zeigen Einladungen ein Einmalpasswort.
- Antwortet der Mailserver gerade nicht, enden die Mail-Passwörter, sobald er es tut. Bis dahin steht auf der Seite Team auf der Kachel der Person, dass ihre Mail noch offen ist.
- Jeder dieser Schritte steht im Aktivitätsprotokoll ([Das Aktivitätsprotokoll lesen](https://get.eigen-platform.com/docs/de/guide/audit.md)). Wird ein Handy so getrennt, bekommen auch die anderen Admins eine Mail, und die Person selbst: dass ihr Handy für die Anmeldung getrennt wurde und dass du es warst.
