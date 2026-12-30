> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Daten aus einem Backup wiederherstellen

Setz die Daten einer App auf ein früheres Backup zurück, hol eine Datei oder einen Ordner wieder, eine Datenbank auf die Minute genau oder die Postfächer, oder sieh zuerst in ein Backup hinein.

Sind die Daten einer App durch ein Versehen oder ein fehlerhaftes Update weg oder beschädigt, setz die App auf ein Backup von davor zurück. Wie Backups funktionieren, steht in [Wie Backups deine Daten schützen](https://get.eigen-platform.com/docs/de/guide/how-backups.md).

Bevor du anfängst: Du brauchst die Rolle Admin.

## Die Daten einer App wiederherstellen

1. Öffne Backups, `https://console.cloud.example.com/backups`, klicke auf **Etwas wiederherstellen**, wähle **Eine App** und dann die App.
2. Zieh die Zeitleiste auf das letzte Backup, bevor es schiefging. Jeder Punkt ist ein Backup, mit den Pfeiltasten gehst du von einem zum nächsten.
3. Lies, was es bedeutet, klicke auf den Knopf, der die App wiederherstellt, und bestätige mit **Ja, wiederherstellen**. Das ist deine Genehmigung, es startet also sofort. Muss noch jemand anderes zustimmen, führt **Änderung öffnen** dorthin.
4. Warte, oder klicke auf **Verfolgen**. Die Plattform sichert zuerst den jetzigen Stand, hält die App an, spielt die Daten aus dem Backup ein und startet sie wieder. So lange zeigt die Seite der App, dass sie wiederhergestellt wird.

Ergebnis: Die Seite sagt, dass die App wieder da ist, mit **Rückgängig** daneben, und die App läuft mit den wiederhergestellten Daten. Was sie nach diesem Backup geschrieben hat, ist in ihr nicht mehr enthalten, das Backup von davor hat es.

Tipp: Oder bitte die Agenten, etwa „Stell das Wiki von gestern wieder her“. Deine Bitte gilt als Ja: Es startet sofort, mit einem Backup davor, und Rückgängig holt den heutigen Stand zurück. Schlägt der Agent es selbst vor, wartet es unter Änderungen, `https://console.cloud.example.com/changes`.

## Eine Datenbank auf die Minute genau wiederherstellen

Traf ein Versehen die PostgreSQL-Datenbank einer App zu einer bekannten Zeit, etwa um 14:05 gelöschte Bestellungen, stell nur ihre Datenbank auf die Minute davor wieder her. Die Dateien der App bleiben, wie sie sind.

1. Öffne Datenbanken, `https://console.cloud.example.com/databases`, und wähle unter **Wiederherstellen** die Datenbank der App, oder klicke im Bild darauf.
2. Zieh unter **Zeitpunkt** die Leiste auf die Minute vor dem Versehen, oder klicke auf einen Moment wie **Vor einer Stunde**. **Ein Tag**, **Eine Woche** und **Alles** legen fest, wie weit die Leiste zurückreicht, unter **Genaue Minute** tippst du sie ein. Eine Minute, die die Datenbank nicht erreicht, wird abgelehnt, und die Seite sagt, was sie erreicht.
3. Klicke auf **Wiederherstellen**, lies, was es bedeutet, und klicke noch einmal auf **Wiederherstellen**. Das ist deine Genehmigung, es startet also sofort.
4. Warte. Die Plattform macht ein Backup, hält die App an, baut ihre Datenbank aus dem Basis-Backup neu auf, spielt jede Änderung bis zu dieser Minute ein und startet die App.

Ergebnis: Die Datenbank ist so, wie sie am Anfang dieser Minute war. Was danach hineingeschrieben wurde, ist in der App nicht mehr enthalten. Das Backup von davor hat es, und die Änderung rückgängig zu machen, holt es zurück.

Tipp: Oder bitte Ops im Fragefeld, etwa „Jemand hat um 14:05 die Bestellungen im Shop gelöscht, setz die Datenbank auf 14:04 zurück“. Ops prüft, ob die Datenbank diese Minute erreicht, und stellt sie wieder her, weil du darum gebeten hast. Die Änderung nennt die Minute und das Basis-Backup, von dem sie ausgeht.

Hinweis: Eine Datenbank reicht bis zum ältesten Basis-Backup in ihrem Archiv zurück, und das bleibt so lange wie ihre Backups. Jede Wiederherstellung beginnt ein neues Archiv, dessen erstes Basis-Backup mit dem nächsten Backup der App kommt: Bis dahin sind die Minuten nach der Wiederherstellung nicht erreichbar, die davor schon. Dasselbe gilt, wenn das Ziel länger nicht geantwortet hat und die Datenbank keine Änderungen mehr dafür sammelte ([Wie Backups deine Daten schützen](https://get.eigen-platform.com/docs/de/guide/how-backups.md)). MariaDB und MySQL lassen sich nur als ganzes Backup wiederherstellen.

## Eine Datei oder einen Ordner wiederherstellen

Hat jemand eine Datei gelöscht oder überschrieben oder einen ganzen Ordner gelöscht, hol den Stand einer Nacht zurück. Was da ist, wird nicht überschrieben, und die App läuft weiter.

1. Öffne Backups, `https://console.cloud.example.com/backups`, klicke auf **Etwas wiederherstellen**, wähle **Eine Datei oder ein Ordner** und dann die App, in der sie war.
2. Zieh die Zeitleiste auf das letzte Backup vor dem Versehen.
3. Die Plattform vergleicht dieses Backup mit dem neuesten der App, das dauert Sekunden bis wenige Minuten. Dann stehen die seither gelöschten oder geänderten Dateien als Baum da: Öffne die Ordner, um die Datei zu finden.
4. Klicke bei der Datei auf **Wiederherstellen**, oder beim Ordner für alles, was darin fehlt. Das ist deine Genehmigung, es startet also sofort.

Ergebnis: Eine gelöschte Datei kommt dorthin zurück, wo sie war. Eine, die es noch gibt, bleibt unberührt, und die alte Fassung liegt daneben, mit dem Tag des Backups im Namen, etwa `Logo (2026-12-12).png`. Die Seite nennt den Namen. Ein Ordner kommt mit jeder daraus gelöschten Datei an seinen Platz zurück. Dateien, die noch da sind, bleiben, wie sie sind, auch von jemandem geänderte.

Tipp: Eine Notiz, eine Karte, eine Bestellung oder ein Kontakt ist meist keine Datei: Die App speichert sie in ihrer Datenbank. Sagt die Seite, dass sich keine Datei geändert hat, klicke dort auf **Kopie öffnen** und hol den Eintrag aus der Kopie, oder stell die Datenbank auf die Minute genau wieder her.

Hinweis: Die Liste zeigt, was sich bis zum neuesten Backup der App geändert hat. Verschwand die Datei danach, steht sie noch nicht da, und die Seite sagt, bis wann sie nachgesehen hat: Klicke unter der Liste auf **Jetzt sichern**, eine Minute später vergleicht die Seite von selbst noch einmal. Seither hinzugekommene Dateien fehlen in der Liste: Es gab sie damals nicht.

Hinweis: Manche Apps führen ihre eigene Liste der Dateien, etwa eine App zum Synchronisieren oder ein Dokumentenarchiv. Sie zeigen die Datei erst, wenn sie ihre Dateien das nächste Mal durchsehen, nach ihrem eigenen Zeitplan oder wenn ein Admin der App es auslöst.

Tipp: Diese Liste sehen nur Admins, weil die Namen von Dateien Inhalte der Apps sind. Ein Agent tut dasselbe von selbst mit `restoreApp` und einem `path` aus `getBackupChanges`, mit einem `/` am Ende ist der Pfad ein Ordner. Die Datei kommt neben das Original zurück.

## Als Kopie in ein Backup hineinsehen

Öffne ein Backup als zweite App, um zu sehen, was es enthält: für einen einzelnen gelöschten Eintrag, eine Datei, die nicht in der Liste steht, oder eine App, die Dateien in einer Datenbank speichert. Das Original bleibt unberührt.

1. Klicke auf der Seite Backups auf **Etwas wiederherstellen**, wähle **Eine Datei oder ein Ordner** oder **Eine App**, dann die App und den Zeitpunkt, und klicke am Ende auf **Kopie öffnen**.
2. Bestätige mit **Kopie öffnen**. Das ist deine Genehmigung, es startet also sofort, wie eine Installation. Sie ist bereit, sobald die Daten darin sind: nach ein paar Minuten, bei vielen Daten später. Ist kein Platz dafür, sagt es die Seite und zeigt den Weg zu einem weiteren Server. Mit **Öffnen, sobald Platz ist** wartet sie und startet von selbst.
3. Öffne die Kopie, `<app>-copy`, unter der Adresse der App mit `-copy` am Namen.
4. Exportiere, was du brauchst, und importiere es im Original, oder stell mit **Wiederherstellen** das ganze Backup wieder her.
5. Entferne die Kopie auf ihrer Seite, oder auf der Seite Speicher unter **Aufräumen**. Das löscht nur die Kopie.

## Die Postfächer wiederherstellen

Nur auf einer Plattform mit eigenem Mailserver. Alle Postfächer gehen zusammen auf eine nächtliche Kopie zurück, nie eines allein.

1. Öffne Backups, `https://console.cloud.example.com/backups`, klicke unter **Kopien** auf **Alle Backups und Einstellungen** und unter **Postfächer** auf **Kopie wiederherstellen**.
2. Wähle eine Kopie nach ihrem Datum, lies den Hinweis und klicke auf **Diese Kopie wiederherstellen**. Damit ist es sofort genehmigt.

Achtung: Mails, die nach der Kopie ankamen, sind verloren, und danach erstellte Passwörter für Mailprogramme gelten nicht mehr. Mach es zu einer ruhigen Zeit.

## Wenn ein Server weg ist

Erklärt ein Admin einen Server für endgültig verloren ([Einen Server herausnehmen](https://get.eigen-platform.com/docs/de/guide/remove-machine.md)), stellt die Plattform jede App, deren Daten nur dort lagen, aus ihrem neuesten fertigen Backup wieder her, von selbst und ohne neue Genehmigung, als Änderung mit dem Namen `moved-<app>-<time>`. Daten ohne Backup beginnen leer.

## Das Richtige wählen

- Du weißt nicht genau, was du brauchst: Nimm zuerst **Kopie öffnen**. Das kostet etwas Speicherplatz und Arbeitsspeicher, solange die Kopie da ist, und riskiert nichts.
- Nur die Datenbank ist betroffen, und du kennst die Minute: Stell die Datenbank auf die Minute davor wieder her. Rückgängig machst du es wie jede Wiederherstellung.
- Du kennst den letzten guten Zeitpunkt: Klicke bei diesem Backup auf **Wiederherstellen**. War es das falsche, öffne die Wiederherstellung unter Änderungen und klicke auf **Änderung rückgängig machen**: Das holt den Stand von kurz davor zurück ([Entscheiden, was auf dich wartet](https://get.eigen-platform.com/docs/de/guide/changes.md)).
- Die Plattform ist verloren: Nimm dein Notfallblatt und folge ihm ([Eine verlorene Plattform wiederherstellen](https://get.eigen-platform.com/docs/de/guide/lost-cell.md)).

## Wenn es nicht klappt

- **Etwas wiederherstellen** fehlt: Nur Admins sehen es, und eine App steht dort erst, wenn sie ein fertiges Backup hat. Persönliche Apps und Kopien haben keine Backups.
- Es scheiterte am ersten Schritt: Das Backup ist nicht mehr im Ziel (aufgeräumt, verloren oder das Ziel ist umgezogen). Die App ist unberührt. Wähle ein anderes.
- Es scheiterte beim Ersetzen der Daten: Die Plattform hat das Backup von davor wieder eingespielt, die App ist also wie zuvor. Die Änderung nennt den Schritt und die Ursache, oft das Ziel oder der Speicherplatz. Behebe sie und versuche es noch einmal.
- Die Daten sind zurück, aber die App startete nicht: Die Plattform konnte sie nicht innerhalb von 15 Minuten vorbereiten (oder der eigenen Frist der App plus 10 Minuten) und sagt, warum, etwa eine Anmeldung, die sich nicht einrichten ließ. Behebe die Ursache, dann startet die App von selbst.
- Die App bleibt danach angehalten: Auch das Backup von davor ließ sich nicht einspielen, oft weil das Ziel mittendrin ausfiel. Die Plattform sieht jede Stunde nach dem Ziel und spielt es von selbst wieder ein, sobald es antwortet, bis zu 3-mal. Du musst nicht darauf warten: Lies beide Ursachen unter Änderungen und stell ein anderes Backup wieder her, dann lässt die Plattform jenes ruhen.
- Eine Minute wird für eine Datenbank abgelehnt: Sie liegt außerhalb dessen, was sie erreicht, und die Antwort nennt den Bereich. Wähle eine Minute darin, oder stell ein ganzes Backup wieder her. Sichere die App direkt nach einer Wiederherstellung einmal, damit die Minuten ab dann erreichbar sind.
- Auch eine Minute, nach der die Datenbank nichts mehr geschrieben hat, geht: Sie kommt so zurück, wie sie damals war. Scheitert es doch am Schritt mit der Datenbank, gibt die Plattform nach 3 Versuchen auf, innerhalb von Minuten, und spielt wie immer das Backup von davor ein: Wähle eine frühere Minute oder ein ganzes Backup.
- Die Wiederherstellung wartet: Ein Backup, eine Änderung oder eine andere Wiederherstellung derselben App läuft. Sie laufen nacheinander.
- Die App ist kaputt und lässt sich nicht mehr sichern: Wiederherstellen kannst du sie trotzdem. Die Plattform versucht das Backup davor ein paar Minuten lang und macht dann ohne weiter. Die Änderung zeigt, dass es keines gibt, diese eine Wiederherstellung lässt sich also nicht rückgängig machen. Alle anderen Backups bleiben.
- „Die Datenbank aus diesem Backup lässt sich hier nicht öffnen“: Es stammt von einer Plattform mit einer neueren Datenbankversion. Die App ist unberührt. Aktualisiere die Plattform und stell das Backup dann wieder her.

## Details

- Ein altes Backup kann aus einer früheren Datenbankversion stammen. Die Plattform öffnet es damit und bringt die Daten dann von selbst auf die heutige, dafür ist die App ein bis zwei Minuten weg. Geht das nicht, läuft die App mit der früheren Version, und nichts ist verloren.
- Ein Admin startet eine Wiederherstellung, bittet einen Agenten darum oder genehmigt eine vorgeschlagene. Ein Manager genehmigt sie für eine App, die nur für die eigenen Abteilungen offen ist. Sie gilt immer als Änderung mit hohem Risiko.
- Der Reihe nach: das Backup im Ziel finden, den jetzigen Stand sichern, die App anhalten, ihre Schlüssel zurücksetzen, wo sie abweichen, dann die Dateien, die Dateien aus ihrem eigenen Bucket, falls im Backup enthalten, und die Datenbank von damals (nach 6 Stunden gibt die Plattform auf). Dann startet die App, ihre Schritte nach einem Backup laufen, und ihr Zugang zur Anmeldung wird neu geschrieben, weil die Daten aus einer anderen Zeit stammen können. Die Änderung zeigt die Schritte: Jetzigen Stand sichern, Backup wiederherstellen, Prüfung der Gesundheit und Fertig.
- Die Schlüssel in einem Backup sind die Geheimnisse und Passwörter, die die Plattform für die App erstellt hat, und die Werte, die jemand für sie eingegeben hat. Auf der Plattform, die das Backup gemacht hat, bleibt ein seither eingegebener Wert, auf einer neuen und in einer Kopie gelten die aus dem Backup. Bei einem ohne sie steht auf der Seite Backups „ohne Schlüssel“: Es lässt sich nicht als Kopie öffnen und nur auf der Plattform wiederherstellen, die es gemacht hat. Anderswo sagt die Wiederherstellung das und lässt die App unberührt.
- Auf die Minute genau laufen dieselben Schritte, nur mit der Datenbank: Die Plattform beginnt mit dem neuesten Basis-Backup vor dieser Minute und spielt das Archiv bis dahin ein. Agenten und Skripte nutzen `restoreDatabase` mit der Minute, `listDatabases` nennt je Datenbank, was sie erreicht.
- Agenten und Skripte nutzen `restoreApp`, das das Backup nennt oder das neueste fertige nimmt. Für persönliche Apps und Kopien wird es abgelehnt. Findet ein Agent eine App nach einer gescheiterten Wiederherstellung angehalten, nennt er dir die Ursache und versucht es nicht selbst noch einmal. Die Plattform tut es, sobald das Ziel antwortet.
- Eine Kopie trägt „(copy)“ im Titel, behält die Anmeldung des Originals, dieselben Personen können sie also öffnen, und bekommt Geheimnisse, Passwörter und eingegebene Werte aus dem Backup, weil die Daten sie brauchen können. Das Original kann sie nicht ändern. Sie hat kein Internet und keine Mail, damit keine kopierte Mail und kein Webhook jemanden erreicht, und verzichtet auf weitere Adressen, Ports, MCP-Tools, die zweite Kopie und den öffentlichen Bucket des Originals. Je App gibt es höchstens eine. Ein Agent, der am Original arbeitet, darf sie aktualisieren, neu starten oder entfernen, um eine Änderung dort zuerst auszuprobieren. Der wöchentliche Wiederherstellungstest nutzt verborgene Kopien und rührt deine nie an.
- Während die Postfächer wiederhergestellt werden, steht der Mailserver ein paar Minuten. Andere Mailserver behalten die Mails und stellen sie danach zu. Seither gesperrte Passwörter und die von gesperrten oder entfernten Personen werden wieder gesperrt. Startet der Server mit der Kopie nicht innerhalb von 15 Minuten, kehrt die Plattform zu den Postfächern von davor zurück. Mit `restoreMail` kann ein Agent es vorschlagen, genehmigen kann es nur ein Admin.
- Nach dem Verlust eines Servers läuft dieselbe Wiederherstellung, mit demselben Umgang mit Fehlern. Ihre Änderung sagt, welche Daten kein Backup hatten.
