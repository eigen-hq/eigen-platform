> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Eine App nur für dich nutzen

Betreibe eine App, die nur du nutzt, ohne Genehmigung, und mach sie zur App der Firma, sobald auch andere sie brauchen.

Eine persönliche App nutzt nur du: dein Feedreader, eine Notiz-App oder ein Tool zum Ausprobieren. Niemand sonst kann sie öffnen, niemand genehmigt sie, und sie verschwindet von selbst, wenn du sie nicht mehr nutzt.

Bevor du anfängst: Wer hier arbeitet, darf persönliche Apps starten, sobald die Plattform eine zweite Domain dafür hat, bis dahin nur Admins. Ein Admin ändert das auf der Seite Apps unter **Persönliche Apps** (**Alle dürfen persönliche Apps starten**). Die App muss hinter der Anmeldung der Plattform funktionieren. Eine mit eigener Anmeldung muss eine App der Firma sein.

## Eine persönliche App starten

1. Starte eine Installation wie in [Eine eigene App installieren](https://get.eigen-platform.com/docs/de/guide/own-apps.md).
2. Wähle bei der Frage, für wen sie ist, **Nur ich**.
3. Klicke auf **Für mich installieren**.

Ergebnis: Sie wird sofort installiert. Auf ihrer Seite steht, dass es deine persönliche App ist und wann sie verschwindet, und nur du kannst sie öffnen.

Achtung: Eine persönliche App hat keine Backups. Wird sie entfernt oder läuft sie ab, sind ihre Daten gelöscht.

## Eine über deinen Assistenten starten

Du brauchst dafür weder Admin noch Console: Bitte deinen Assistenten, dein Tool auf die Plattform zu bringen. Er startet es als App nur für dich.

Das Internet und die KI-Modelle der Firma hat sie von Anfang an. Will sie mehr erreichen, etwa ein Gerät im Büro, sag deinem Assistenten, was er antworten soll, oder antworte selbst unter **Eigene Apps** in der Console (auch in den Einstellungen, unter https://console.cloud.example.com/own):

1. Lies, was sie erreichen will, etwa den Drucker im Büro.
2. Klicke auf **Ja**, wenn du weißt, warum sie es braucht, oder auf **Nein**, um sie ohne zu installieren. Um nur einen Teil zu erlauben, schalte den Rest vorher aus.

Ergebnis: Sie wird innerhalb weniger Minuten installiert und steht unter „Läuft für dich“, mit dem, was sie erreicht, und **Öffnen**.

**Eigene Apps** zeigt unter „Läuft für dich“ auch jeden Start, der noch läuft, mit **Start abbrechen**. Braucht einer einen Wert, den nur du kennst, etwa den API-Schlüssel eines anderen Dienstes, fragt er dort danach: Gib ihn ein und klicke auf **Speichern**, niemand liest ihn zurück. Jede App steht in einem Raum aus Glas, mit einer Lichtlinie zu dem, was sie erreichen darf. Läuft eine nicht, klicke bei ihr auf **Neu starten**. Ein Start, der in der letzten Woche nicht geklappt hat, steht unter **Nicht gestartet**, mit dem Grund und dem nächsten Schritt, und mit **Neu starten**, wenn er sich aus seiner Quelle wiederholen lässt.

## Sie läuft in einer Sandbox

Persönliche Apps laufen in einer Sandbox, einer Mauer um jede einzelne. Den Code eines Tools, das eine KI für dich geschrieben hat, muss also niemand vorher lesen: Was auch immer daran falsch ist, erreicht weder die Server der Plattform noch die Apps anderer. Du merkst davon nichts. Das Image jeder App, auch einer der Firma, wird hinter derselben Mauer gebaut.

Wenige Programme brauchen etwas vom Server, das die Sandbox nicht gibt, etwa ein eigenes Netzwerkgerät oder eine Festplatte zum Einbinden. So eine App sagt es auf ihrer Seite und bei der Installation. Der Ausweg ist, sie als App der Firma zu betreiben (siehe unten), und darüber entscheidet ein Admin.

## Sie ins Internet lassen

Deine App erreicht von Anfang an Websites und Dienste im Internet, aber keine andere App und nichts im Netz deiner Firma.

- Soll sie ohne starten, schalte bei der Installation **Internet** aus.
- Bekommt sie eine Kopie von Firmendaten, geht ihr Internet zu. Will eine neue Version dann ins Internet, wirst du vorher gefragt.
- Ist es zu und die App sucht einen Server, nennt ihre Seite ihn. Klicke auf **Internet erlauben** oder auf **Jetzt nicht**.
- Jederzeit kannst du auf der Seite der App unter **Schutz** auf **Internet** klicken und **Das Internet** öffnen oder schließen.

Hinweis: Solange es offen ist, kann die App alles, was du eingibst, an jeden Server schicken. Schließ es für ein Tool, dem du diese Daten nicht anvertraust.

Eigene Datenbank, Cache, Bucket und Ordner brauchen keine Frage, sie gehören nur dieser App. Schalte sie in ihren Einstellungen ein, siehe unten.

## Ihr geben, was die Plattform hat

Klicke oben auf der Seite der App auf **Einstellungen**. Dort schaltest du ein, was sie von der Plattform braucht:

- Eigenes, so viel du willst: eine Datenbank, einen Cache, einen Bucket und Ordner. Sie entstehen für diese App, nur sie liest sie, und sie verschwinden mit ihr.
- Geteiltes, innerhalb deines Limits: die **KI-Modelle** der Firma. Die persönlichen Apps jeder Person dürfen 5 im Monat ausgeben, in der Währung des Budgets, wenn kein Admin etwas anderes festlegt. Ihre Seite zeigt den Verbrauch. Bei 0 sind die Modelle für sie gesperrt, und der Schalter sagt es.
- Nicht für eine persönliche App: ein Zugang zu einer Datenbank der Firma oder zu Daten einer anderen App, Diktieren und Vorlesen, Schreiben ins Wissen der Firma, Anrufe, Postfächer und Mailversand. Braucht eine App etwas davon, wird sie eine App der Firma.

## Behalten oder gehen lassen

Eine persönliche App, die du 14 Tage nicht geöffnet hast, wird samt Daten entfernt. Am 10. Tag sagt dir eine Mail, wann. Willst du sie behalten, öffne sie einfach, einen Knopf dafür gibt es nicht. Um sie früher zu entfernen, klicke auf ihrer Seite unter **Wenn du sie nicht mehr brauchst** auf **Entfernen und löschen**, oder unter **Eigene Apps** auf **Entfernen**, und bestätige. Sie ist sofort weg, samt Daten.

## Mit einer Kopie von Firmendaten arbeiten

Um deine App mit echten Daten auszuprobieren, gib ihr eine Kopie einer Datenbank der Firma. Sie arbeitet mit der Kopie, die Daten der Firma bleiben unberührt.

1. Klicke auf der Seite der App unter **So ist sie aufgebaut** auf **Dateien**, am Handy auf **Speicher**, und dann auf **Daten aus einer anderen App**.
2. Suche die Datenbank, etwa die des Shops oder des CRM. Bei jeder stehen die Größe und die Zeit des Backups, aus dem die Kopie stammt.
3. Klicke in ihrer Zeile auf **Einen Admin fragen**.

Ergebnis: Ein Admin liest unter Änderungen, wessen App welche Daten bekommt, und entscheidet. Nach einem Ja ersetzt die Kopie, was in der Datenbank deiner App steht. Bei einer großen dauert das ein paar Minuten. Danach sagt die Seite, welche Daten sie enthält. Nur du öffnest die App, und die Kopie verschwindet mit ihr.

Die Kopie stammt aus dem letzten Backup, nicht von dieser Minute. Sie kommt als PostgreSQL, deine App braucht also eine PostgreSQL-Datenbank oder keine.

## Ihre Datenbank auf deinem Laptop öffnen

Hat deine App eine Datenbank, kannst du ihre Daten mit einem Programm auf deinem Laptop ansehen, etwa DBeaver, TablePlus oder Excel.

1. Klicke auf der Seite der App unter **So ist sie aufgebaut** auf die Datenbank und dann auf **Für ein Programm öffnen**.
2. Benenne das Programm, etwa `dbeaver`, und wähle **Darf Daten ändern** nur, wenn es schreiben soll.
3. Klicke auf **Öffnen**. Wähle den Reiter deines Programms und kopiere, was dort steht. Kopiere das Passwort jetzt, es wird nie wieder gezeigt.

Ergebnis: Das Programm verbindet sich unter `cell.mesh.internal`, von deinen Geräten im Netz der Plattform. Kein fremdes Gerät erreicht es, und aus dem Internet antwortet es nie. Klicke in der Zeile auf **Schließen**, um den Zugang zu beenden.

Bevor du anfängst: Dein Laptop kommt mit der Tailscale-App ins Netz der Plattform, angemeldet unter `mesh.cloud.example.com` mit deinem Firmenkonto.

## Zur App der Firma machen

Erweist sich eine persönliche App als nützlich für alle, öffnet ein Admin ihre Seite, klickt auf **Zur Firmen-App machen**, sieht sich an, was sie bekäme, und installiert sie. Sie läuft dann unter eigener Adresse, mit Backups, Gruppen und allem anderen. Sie startet leer: Daten kommen nicht mit, exportiere also vorher, was wichtig ist. Die persönliche läuft weiter, bis du sie entfernst oder sie abläuft.

## Gut zu wissen

- Deine persönliche App änderst du ohne Genehmigung: neu starten, Einstellungen ändern, **Mehr Platz geben** oder **Aus der Quelle aktualisieren**. Alles gilt sofort.
- Eine persönliche App bekommt höchstens 10 GB je Volume und für ihre Datenbank, zusammen 30 GB, und 8 GB Arbeitsspeicher. Steht in ihrem Manifest mehr, wird es darauf gekürzt, und die Änderung sagt es.
- Ist das Internet offen, erreicht sie Websites und Dienste auf den Ports 80 und 443. Andere Ports, die sie nennt, etwa 993 zum Lesen eines Postfachs, werden genauso erfragt.
- Nur du öffnest ihre Datenbank für ein Programm, und nur für deine eigenen Geräte: kein Admin und nicht das Internet.

## Persönliche Apps sehen und beenden (Admins)

Admins sehen alle auf der Seite Apps unter **Persönliche Apps**: wem jede gehört, was sie außerhalb ihrer Mauern erreicht und was die Apps jeder Person diesen Monat für KI ausgegeben haben.

1. Öffne **Apps** und klicke auf **Persönliche Apps**.
2. Klicke neben einer App auf **Beenden** und bestätige.

Ergebnis: Die App hält an, und ihre Daten werden gelöscht. Backups gibt es bei persönlichen Apps nicht.

Der Schalter oben bestimmt, wer persönliche Apps starten darf. Für alle lässt er sich erst einschalten, wenn die Plattform eine zweite Domain für sie hat (`CELL_APPS_DOMAIN`, siehe Installation), damit eine persönliche App nie Cookies mit der Console teilt.

## Wenn es nicht klappt

- „Eigene Apps dürfen hier nur Admins starten“: Bitte einen Admin, es allen zu erlauben oder sie für dich zu starten.
- Dein Assistent sagt, dass die App auf dich wartet: Sie will etwas außerhalb ihrer Mauern erreichen oder braucht einen Wert, den nur du kennst. Öffne **Eigene Apps** und antworte dort.
- Bei einem Start steht, dass ein Admin entscheidet: Die Prüfung hat ein schädliches Paket gefunden, oder der Agent hat eine Frage, die nur ein Admin beantwortet. Warte oder klicke auf **Start abbrechen**.
- Die App ist weg: Sie ist abgelaufen. Eine neue Installation aus derselben Quelle bringt sie zurück, mit leeren Daten.
- Eine Änderung wartet: Sie betraf den ausgehenden Port 25, alle Ports oder ein Gerät im Firmennetz. Darüber entscheidet ein Admin unter Änderungen, `https://console.cloud.example.com/changes`.
- „Die App braucht etwas vom Server, das eigene Apps nicht bekommen“: Sie kann nicht in der Sandbox laufen. Ein Admin klickt bei der fehlgeschlagenen Installation auf **Zur Firmen-App machen**, dann läuft sie außerhalb der Sandbox.
- „Die App braucht mehr Arbeitsspeicher, als sie bekommt“: Bitte Ops auf der Seite der App, ihr mehr zu geben, oder stelle in der App etwas Kleineres ein.
- Die App kann etwas aus dem Internet nicht laden, oder in ihrem Log steht „not found“ oder „no such host“: Das Internet ist für sie zu. Schalte es auf ihrer Seite unter **Schutz**, **Internet** ein.
- Kein Server hat Platz: Die Kopie ist so groß wie die Datenbank der Firma. Bitte einen Admin, Speicher freizumachen oder hinzuzufügen.
- Die KI der App antwortet nicht mehr: Deine Apps haben das Limit für diesen Monat aufgebraucht, oder es gibt noch keines. Die Seite der App sagt, was davon. Ein Admin ändert es unter KI, `https://console.cloud.example.com/ai`, unter **Einzelne Limits ›**.
- Der Name ist vergeben: Wähle beim Start einen anderen.
- Mehr gehen pro Person nicht: Du hast fünf eigene Apps. Entferne zuerst eine unter **Eigene Apps**.
- Die App hält an und startet neu, oder ihr Log sagt, dass sie beendet wurde: Sie hat mehr Arbeitsspeicher oder Speicherplatz gebraucht, als eine persönliche App darf. Frag Ops auf ihrer Seite oder mach sie zur App der Firma.
- **Zur Firmen-App machen** klappt nicht: Die persönliche App nutzt ein Image mit einem Tag, der inzwischen etwas anderes bezeichnen kann. Aktualisiere sie zuerst aus ihrem Image.

## Details

- Nur die Person, der sie gehört, öffnet sie, über die Anmeldung der Plattform. So steht es auch auf ihrer Seite.
- Die eigene Änderung gilt als Entscheidung: Kein Admin genehmigt Installation, Update, Neustart oder neue Einstellungen. Eine wartende Änderung kann ein Admin trotzdem ablehnen. Folgt sie den Releases oder Commits ihres Repositorys, werden auch diese Updates von selbst installiert. Nur die Person selbst kann die Installation wiederholen.
- Sie hat keine Ports, keine weiteren Adressen, keine Gruppen, keine Tools für die Agenten der Plattform, keine zweite Kopie ihrer Daten, keine Chart-Quelle (Helm) und verschickt keine Mails im Namen der Firma.
- Vor einer Änderung gibt es keinen Snapshot. Ein Rollback bringt die früheren Einstellungen zurück, nicht die Daten.
- Das Internet ist ein einziger Schalter, keine Liste von Websites: Die Plattform kann Adressen aufhalten, aber keine Namen. Solange es zu ist, kann die App nicht einmal einen Namen außerhalb nachschlagen. Was ein Agent für deine eigene App vorschlägt, kannst du auch genehmigen.
- Ausgehender TCP-Port 25 und „alle Ports“ warten auf einen Admin, denn Spam aus einer App bringt die Adresse der ganzen Plattform auf Sperrlisten. Auch ein Gerät im Firmennetz (ein NAS, ein Drucker, das Verzeichnis im Büro) wartet auf einen Admin.
- Zugangsdaten, die du eingibst, gehören dir. Zugangsdaten, die die Plattform selbst hat, gibt sie einer persönlichen App nie.
- Die 14 Tage zählen ab dem Start oder deiner letzten Anmeldung bei ihr, je nachdem, was später war. Die Anmeldung gilt 24 Stunden, jeder Tag mit Nutzung zählt also. Die Plattform prüft mindestens alle 6 Stunden, und lassen sich die Anmeldungen nicht lesen, wird nie etwas entfernt. Die Mail am 10. Tag braucht einen Mailserver und eine Adresse von dir. Auf der Seite steht, wann die App verschwindet, wenn du sie nicht öffnest.
- Ein Admin kann die persönliche App einer anderen Person entfernen. Sie ist sofort weg, samt Daten, und kein Backup holt sie zurück.
- **Zur Firmen-App machen** übernimmt das getestete Image und das Manifest ohne die Person und bereitet eine Installation für die Firma vor. Ein Admin genehmigt sie, weil es ein neues Image ist. Die persönliche App muss dafür jedes Image über seinen Digest nutzen.
