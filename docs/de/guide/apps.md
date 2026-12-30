> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Eine App installieren

Installiere eine App aus dem Katalog mit einem Klick, oder bitte einen Agenten, eine zu finden und zu installieren.

Eine App ist ein Programm, das ihr nutzt, etwa für gemeinsame Dateien, Aufgaben oder Passwörter. Installiere sie aus dem Katalog, und die Plattform betreibt sie für dich.

Jede App bekommt ihre eigene Adresse, `<name>.cloud.example.com`, die Anmeldung der Plattform, damit niemand ein zweites Konto braucht, ein Backup jede Nacht, wenn sie Daten speichert, und was sie sonst braucht, etwa eine Datenbank. Die Plattform prüft, ob sie antwortet, und startet sie neu, wenn sie hängt.

Bevor du anfängst: Du brauchst die Rolle Admin.

## Aus dem Katalog installieren

1. Öffne den Katalog, `https://console.cloud.example.com/catalog`, oder klicke unter Apps auf **Neue App**. Dort stehen die Apps, die wir ausgewählt und getestet haben. Sag oben, was du brauchst, etwa „unsere Projekte planen“, und du bekommst die passenden. Oder sieh dich im Regal um: Bei jeder App steht, wofür sie da ist und wie viel Platz sie braucht.
2. Klicke auf eine App, um zu sehen, was dazugehört: wer sie öffnen darf, ihre Adresse, Datenbank und Dateien mit ihrer Größe und das Backup jede Nacht. Tut eine App, die ihr schon habt, dasselbe, steht sie dabei ([Sehen, was deine Apps tun](https://get.eigen-platform.com/docs/de/guide/app-map.md)). Nichts Passendes? Frag den Agenten.
3. Klicke auf **Installieren**. Das ist die Genehmigung, die Installation beginnt sofort.

Ergebnis: Auf der Karte steht „Wird eingerichtet“, danach **Öffnen**. Nach wenigen Minuten steht die App mit ihrer Adresse bei deinen Apps.

## Wenn für eine App kein Platz ist

Bevor du etwas anklickst, sagt die App, ob deine Server Platz für sie haben. Jede App kann hier laufen, auch eine große, vielleicht braucht sie einen weiteren Server. Fehlt der Platz, sagt das Blatt, wie viel Arbeitsspeicher oder Speicherplatz sie braucht und wie viel frei ist. Dann wählst du:

- **Server hinzufügen** empfehle ich. Verkauft dein Hosting-Anbieter Server, siehst du zuerst Größe und Preis, und es kostet nichts, bevor du dort bestätigst. Sonst kann jeder eigene Server dazukommen ([Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md)).
- **Installieren, sobald Platz ist** merkt die App vor. Sie startet von selbst, sobald ein Server Platz für sie hat, auch wenn du ihn erst später hinzufügst oder eine andere App entfernst. Bis dahin steht im Katalog „Wartet auf Platz“. **Ohne weitermachen** nimmt das zurück.
- Würde es reichen, eine vorhandene App zu pausieren, nennt das Blatt auch die. Eine pausierte App behält ihre Daten.
- Eine App, die Mails verschickt, bringt den Mailserver der Plattform mit, und der läuft nur auf dem ersten Server. Ist der voll, hilft ein weiterer nicht. Das Blatt empfiehlt dann, was dort Arbeitsspeicher freimacht. Eine App, die auch ohne Mail funktioniert, wird trotzdem installiert und verschickt Mails, sobald Platz ist.

Was schon läuft, bleibt, wie es ist: Ohne dich wird keine App für eine neue angehalten.

## Einen Agenten bitten

Klicke in der Console unten rechts auf den Agenten und schreib, was du brauchst, etwa „Installiere etwas für unsere Passwörter“ oder „Wir brauchen ein Tool für Aufgaben“. Er sieht zuerst im Katalog nach, und eine App von dort installiert er sofort. Sie steht im Änderungsverlauf, und zurücknehmen kannst du es, indem du die App entfernst. Für alles andere schlägt er das offizielle Image oder Repository der App vor: Genehmige es in der Aufgabe, dann geht es weiter wie in [Eine eigene App installieren](https://get.eigen-platform.com/docs/de/guide/own-apps.md).

## Dich als Admin der neuen App anmelden

Wie eine App ihren ersten Admin hineinlässt, übernimmt die Plattform. Auf der Seite der App steht für Admins, und bei einer persönlichen App für die Person, der sie gehört, wie die Anmeldung geht.

1. Öffne unter Apps die Seite der App. Solange sie nicht fertig eingerichtet ist, steht die Anmeldung oben. Später klicke unter **So kommt man hinein** auf **Als ihr Admin anmelden**.
2. Klicke auf **Anzeigen**, um den Wert zu lesen, oder auf **Kopieren**.
3. Öffne die App und melde dich an. Nennt die Seite das allgemein bekannte Standardpasswort der App, ändere es dort sofort.

## Wieder hineinkommen, wenn das Admin-Passwort weg ist

1. Öffne unter Apps die Seite der App und klicke unter **So kommt man hinein** auf **Als ihr Admin anmelden**.
2. Klicke auf **Neues erzeugen** und bestätige. Das neue Passwort steht gleich darauf dort, das alte gilt nicht mehr. Alle, die das alte genutzt haben, brauchen das neue.
3. Klicke auf **Kopieren**, öffne die App und melde dich mit dem genannten Namen an.

Steht dort stattdessen **Den Agenten fragen**, weiß die Plattform noch nicht, wie diese App ein neues Passwort setzt. Klicke darauf: Der Agent liest es in der Dokumentation der App nach und schlägt es vor, du genehmigst es, und ab dann gibt es **Neues erzeugen**.

## Die Seite einer App lesen

Klicke unter Apps, `https://console.cloud.example.com/apps`, auf eine App. Ihre Seite sagt zuerst, wie es ihr geht, dann, was für dich wartet. Darunter:

- Eine Leiste mit dem, was man am häufigsten braucht: **Öffnen**, **Zugriff erlauben**, **Etwas wiederherstellen**, **Log**, **Einstellungen** und **Neu starten**. Ist sie pausiert, steht dort **Starten**.
- **Version**: was läuft, der Weg zurück zur vorigen und was mit neuen geschieht. Bei einer App, die hier gebaut wird, steht dort **Neueste aus der Quelle holen**.
- **Stimmt etwas nicht mit** der App? Beschreib es so, wie es dir aufgefallen ist, und der Agent sieht nach.
- **Personen** (wer sie nutzt und wer darf) und **Backup und Daten**.
- Alles, was man ab und zu nachsieht oder einstellt, jedes mit seinem Stand: **So kommt man hinein** zeichnet den Weg von der Person zur App, **Schutz** ihre Schichten und **So ist sie eingerichtet** den Rest. Gleich unter den Knöpfen zeichnet **So ist sie aufgebaut** die App, wie sie ist: den Server, ihre Dateien und ihre Datenbank in einem Maßstab und so voll, wie sie sind, ihren Teil der Festplatte, die zweite Kopie und die Backups, wer sie nutzt und womit sie arbeitet. Klicke auf einen Teil, um ihn zu sehen oder zu ändern.
- **Wenn du sie nicht mehr brauchst**: pausieren oder entfernen.
- **Technische Details** am Ende: jeder Container mit Arbeitsspeicher und Log und was die Plattform über die App weiß.

Manager, Auditoren und Betrachter sehen dieselbe Seite mit dem, was ihre Rolle lesen darf, und ohne Knöpfe, die sie nicht nutzen können.

## Benennen, wofür eine App da ist

Apps und die Karten im Katalog zeigen über dem Produktnamen, wofür eine App da ist, etwa „Passwörter“ über Vaultwarden. Der Katalog gibt jeder ein kurzes Wort. So nimmst du für deine eigene App oder statt des Katalogs das Wort deiner Firma:

1. Öffne die Seite der App und klicke unter **So ist sie eingerichtet** auf **Wie ihr sie nennt**. Das geht nur als Admin.
2. Tippe ein oder zwei Wörter und klicke auf **Speichern**. Lass das Feld leer und klicke auf **Namen wieder entfernen**, um zum ursprünglichen Wort zurückzukehren.

Ergebnis: Dein Wort steht über dem Produktnamen. Es ist nur eine Beschriftung, die App selbst bleibt unberührt.

Die Namen aus dem Katalog gibt es auf Deutsch und Englisch: Wer Deutsch liest, sieht „Passwörter“, wer Englisch liest, „Passwords“. Ein eigener Name ist für alle gleich. Soll er je nach Sprache anders sein, sag es einem Agenten: „Nenn sie Tresor, auf Englisch Vault.“

Hat deine Firma der App einen eigenen Titel gegeben, etwa „Tresor“ statt Vaultwarden, steht er überall zuerst: auf den Kacheln des Teams, auf der Startseite und unter Apps, mit dem Wort für den Zweck darunter.

## Eine App pausieren, die gerade niemand braucht

Eine App, die eine Weile niemand nutzt, etwa ein Umfrage-Tool zwischen zwei Umfragen, belegt trotzdem Arbeitsspeicher. Pausiere sie und starte sie wieder, wenn du sie brauchst: Alle Daten und Einstellungen bleiben. Das geht nur als Admin.

1. Öffne unter Apps die Seite der App, oder finde sie dort unter **Verwenden** bei den Apps, die kaum jemand nutzt.
2. Klicke unter **Wenn du sie nicht mehr brauchst** auf **Pausieren**. Die Seite sagt, was das bewirkt und wie viel Arbeitsspeicher frei wird.
3. Klicke auf **Ja, pausieren**. Damit genehmigst du es als Änderung: Die Plattform sichert die App zuerst und hält sie dann an.

Ergebnis: Apps zeigt sie grau als „Pausiert“ am Ende der Liste, mit der Person, die es war, und der Zeit. Niemand kann sie solange öffnen, ihre Tools verschwinden aus den Assistenten, und sie wird nicht noch einmal gesichert: Das Backup von vor der Pause enthält alle Daten.

Zum Starten klicke auf ihrer Seite oder daneben unter **Verwenden** auf **Starten**. Nach ein bis zwei Minuten ist sie wieder da, geprüft wie nach einem Update. Kommt sie nicht hoch, bleibt sie pausiert, und die Änderung sagt, warum.

- Solange eine App pausiert ist, antwortet die Plattform auf ein Update, einen Neustart oder eine Wiederherstellung mit „Starte sie zuerst“. Entfernen kannst du sie trotzdem.
- Bittest du einen Agenten darum, pausiert er eine App sofort. Schlägt er es selbst vor, etwa weil der Arbeitsspeicher knapp wird, wartet es unter Änderungen auf deine Genehmigung.
- Eine persönliche App, eine Kopie und eine einzelne Datenbank lassen sich nicht pausieren.

## Die Einrichtung der App abschließen

Eine App, die ihren ersten Besucher zum Admin macht oder ein Standardpasswort mitbringt, wartet auf ihre Einrichtung. Bis dahin können nur Admins der Plattform sie öffnen und ihre Tools in ihren Assistenten nutzen, und ihre weiteren Adressen und Ports bleiben zu, damit niemand anderes sie übernimmt. Installierst du dieselbe App über ihre behaltenen Daten neu, bleibt sie eingerichtet. Eine andere App unter dem Namen wartet auf ihre eigene Einrichtung.

1. Öffne die App auf ihrer Seite, oben beim Abschnitt zum Einrichten.
2. Werde in der App ihr Admin.
3. Klicke auf **Einrichtung fertig**.

Ergebnis: Alle, für die sie offen ist, können sie öffnen ([Festlegen, wer eine App öffnen darf](https://get.eigen-platform.com/docs/de/guide/access.md)). Dein Klick genehmigt das als Änderung im Änderungsverlauf.

## Die Schlüssel einer App eintragen

Manche Apps nutzen Schlüssel anderer Dienste, etwa den API-Schlüssel einer Bilddatenbank. Die verwaltest du in der Console, nicht in jeder App einzeln.

1. Öffne unter Apps die Seite der App und klicke unter **So ist sie eingerichtet** auf **Schlüssel**. Dort steht jeder Schlüssel, den die App liest, wofür er ist und ob er gesetzt ist.
2. Klicke auf **Schlüssel eintragen**, oder auf **Ersetzen**, wenn schon einer da ist, füge ihn ein und klicke auf **Speichern**.

Ergebnis: Die App startet innerhalb einer Minute damit neu. Der Schlüssel geht direkt auf die Plattform, keine Seite und kein Agent liest ihn zurück. Um einen optionalen nicht mehr zu nutzen, klicke auf **Ersetzen** und dann auf **Entfernen**.

## Gut zu wissen

- Manches, was eine App nutzt, ist optional: Mail, ein Relay für Anrufe, ein Schlüssel. Hat die Plattform es noch nicht, etwa weil ein eigener Mailserver fehlt, läuft die App ohne. Ihre Seite sagt in Worten, was fehlt, und nicht als Fehler. Kommt es dazu, bekommt die App es von selbst, ohne Neuinstallation. Mail steht in [Den Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md).
- Wie man sich bei einer App anmeldet, legst du bei der Installation fest. **Einstellungen** oben auf ihrer Seite zeigt es nur. Um es zu ändern, entferne die App und installiere sie neu.
- Um einer laufenden App ein anderes Passwort, einen Schlüssel oder Zugang zu geben, klicke oben auf ihrer Seite auf **Einstellungen**, neben **Einstellungen und Geheimnisse** auf **Ändern** und dann auf **Geheimnis hinzufügen**, und gib Namen und Wert ein. **Geheim machen** neben einer Einstellung verbirgt eine vorhandene, ihr Wert bleibt, bis du einen neuen eingibst. Eine Einstellung können alle lesen, die sehen, wie die App eingerichtet ist, ein Geheimnis niemand.
- Heißt eine App wie eine frühere, die Daten hinterlassen hat, übernimmt sie diese Daten. Die Änderung sagt es und gilt als hohes Risiko. Sieh sie dir an, bevor du sie annimmst.

## Wenn es nicht klappt

- Auf der Karte steht, was nicht geklappt hat: Lies es und klicke auf **Erneut versuchen**.
- Die Adresse ist vergeben: Eine andere App oder Installation nutzt den Namen oder die Adresse schon. Entferne sie zuerst oder benenne sie um.
- Keiner deiner Server kann die App betreiben: Lies die Meldung und frag den Agenten im Fragefeld, was sie braucht. Zu Servern siehe [Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md).
- Die Seite der App sagt, warum ein Wert für die Anmeldung fehlt, etwa wegen einer Datei, die es nicht gibt, oder eines Befehls, der nicht lief: Klicke auf **Den Agenten fragen**.
- Ein neues Admin-Passwort ließ sich nicht setzen: Das unter **Anmeldung** gilt weiter. Lies, was die App gesagt hat, und klicke noch einmal auf **Neues erzeugen**, oder frag den Agenten.
- Das Passwort unter **Anmeldung** funktioniert nicht, nachdem du die Datenbank auf eine frühere Minute zurückgesetzt hast, oder in der Kopie einer App, deren Admin-Passwort du erneuert hattest: Klicke dort auf **Neues erzeugen**. Nach der Wiederherstellung eines ganzen Backups zeigt **Anmeldung** das Passwort von damals, und es funktioniert.

## Details

- Was die Plattform einer App gibt: ein Zertifikat für ihre Adresse, das sie laufend erneuert, die Anmeldung der Plattform davor oder die eigene Anmeldung der App mit den Konten der Plattform, ein Backup vor jedem Update, und je nach Bedarf eine Datenbank, einen Cache, einen Bucket für Uploads, Mailversand mit eigenem Zugang, die Modelle der Plattform und einen gemeinsamen Server für Anrufe. Sie erstellt all das und trägt es in die Einstellungen der App ein.
- Eine Abschirmung: Eine App erreicht ihren eigenen Bereich, das Internet auf den Ports 80 und 443, die wenigen anderen Ports, die sie nennt, und andere Dienste der Plattform nur, wenn sie darum gebeten hat. Eine kaputte oder übernommene App erreicht den Rest nicht. Ein Update, das die App kaputt macht, wird zurückgerollt.
- Nur Admins installieren, ändern und entfernen Apps. Betrachter und Manager sehen den Zustand einer App, das Innere (Container, Logs, Ereignisse) nur Admins. Jede Änderung steht im Änderungsverlauf ([Entscheiden, was auf dich wartet](https://get.eigen-platform.com/docs/de/guide/changes.md)).
- Ein Agent installiert eine App aus dem Katalog nur dann sofort, wenn ein Admin darum gebeten hat, und wählt dabei höchstens die Adresse. Die tägliche Mail an die Admins führt sie auf. Hat eine frühere App dieses Namens Daten hinterlassen, wartet er auf einen Admin.
- Dein eigener Assistent ([Deinen eigenen Assistenten verbinden](https://get.eigen-platform.com/docs/de/guide/assistant.md)) kann eine Installation genauso starten. Eine App für die Firma wartet trotzdem auf einen Admin in der Console. Ein Passwort oder einen Schlüssel gibt immer eine Person in der Console ein.
- So lässt eine App ihren ersten Admin hinein: mit deinem Konto hier, wenn die Admins der Plattform auch ihre sind (Paperless-ngx, Forgejo) oder sie keinen eigenen kennt. Mit einem Passwort, das die Plattform bei der Installation erstellt hat (Nextcloud). Mit einem Token oder Passwort, das die App beim Start ausgegeben, in eine Datei geschrieben oder ihr Installer gespeichert hat, das die Plattform liest und behält, auch nach einem Neustart. Mit der eigenen Einrichtung der App, bei der die erste Person Admin wird. Oder mit dem bekannten Standardpasswort. Ein Passwort, das du später erneuerst, ersetzt all das. Jeder Wert ist verborgen, bis du auf **Anzeigen** klickst, und was die App selbst dazu sagt, steht einen Klick tiefer. Agenten und Assistenten bekommen diese Werte nie, sie geben dir einen Link, unter dem nur du sie liest.
- Eine App, die du selbst mitbringst, steht unter Apps als Karte, während sie eingerichtet wird. Ist es am letzten Tag nicht gelungen, bleibt sie dort, damit du liest, warum.
