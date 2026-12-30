> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Entscheiden, was auf dich wartet

Genehmige oder lehne ab, was Agenten und Personen vorschlagen, genehmige ein Update mit einer anderen Version, lies, was sich diese Woche geändert hat, und mach ein Update oder eine Wiederherstellung rückgängig.

Manche Änderungen brauchen eine Person: Ein Agent oder jemand aus dem Team schlägt sie vor, und sie warten, bis jemand mit dem Recht dazu ja sagt. Änderungen, `https://console.cloud.example.com/changes`, zeigt sie oben und darunter, was sich diese Woche geändert hat. Warum manche warten und andere von selbst gelten: [Wie Änderungen ablaufen](https://get.eigen-platform.com/docs/de/guide/how-changes.md). Auch was das Team sich wünscht, wartet dort: [Über Anfragen aus dem Team entscheiden](https://get.eigen-platform.com/docs/de/guide/requests.md).

Bevor du anfängst: Admins entscheiden alles. Ein Manager entscheidet über Updates, Neustarts und Wiederherstellungen einer App der eigenen Abteilung. Installieren und Entfernen warten auf einen Admin.

## Über eine Änderung entscheiden

1. Öffne Änderungen. **Wartet auf dich** oben zeigt jede Änderung, über die nur eine Person entscheiden kann, die neueste zuerst, mit dem, wer sie warum vorgeschlagen hat. Eine lange Liste zeigt die ersten und lässt sich aufklappen.
2. Klicke auf **Genehmigen**, um sie wie vorgeschlagen auszuführen, oder auf **Ablehnen**. Bis zu deiner Antwort ändert sich nichts. **Später** verschiebt sie auf morgen um acht, nur für dich: Dann steht sie am Ende der Seite unter **Verschoben**, und **Jetzt anzeigen** holt sie sofort zurück.
   Warten mehrere Updates auf dieselbe Genehmigung, nennt ein Vorschlag sie alle, und ein Klick genehmigt sie zusammen. Jedes macht trotzdem zuerst ein Backup und geht von selbst zurück, wenn seine App nicht startet.
3. Um zuerst zu sehen, was sie tut, klicke auf die Änderung selbst. Ihre Seite zeigt oben **Wartet auf dich**: wer sie warum vorgeschlagen hat, **Warum erst gefragt wird** und was die App damit bekommt. Darunter zeichnet **Was die Genehmigung bewirkt** die App vor und nach der Änderung mit den Schritten dazwischen, und **Wenn es schiefgeht** sagt, was beim Zurücknehmen passiert.
4. Optional: Klicke auf **Prüfungen ändern** (oder **Prüfungen hinzufügen**), um festzulegen, was beweist, dass die Änderung geklappt hat.
5. Optional, bei einem Update: Klicke auf **Änderung bearbeiten**, um eine andere Version oder Einstellung als die vorgeschlagene zu genehmigen, etwa `"version": "2.3"` statt `"2.4"`.
6. Klicke auf **Genehmigen** (oder **So geändert genehmigen**), oder klicke auf **Ablehnen**, schreib, warum, und klicke auf **Ja, ablehnen**. Der Agent, der sie vorgeschlagen hat, erfährt deinen Grund und schlägt etwas anderes vor.

Ergebnis: Eine genehmigte Änderung läuft, und die Woche darunter zeigt, wie sie ausging: erledigt, oder rückgängig gemacht, wenn die App danach nicht gesund war.

Tipp: Was ein Agent vorschlägt, steht auch in seinem Gespräch, du kannst also entscheiden, ohne die Antwort zu verlassen.

## Lesen, was sich geändert hat

Das Bild hat eine Zeile je App und eine Spalte je Tag. Jede Änderung ist ein Block, ein höherer Stapel heißt also mehr Änderungen. Blöcke der Agenten sind blau, die von Personen weiß oder schwarz, ein oranger hat nicht geklappt.

1. Klicke auf **Alle**, **Agenten** oder **Personen**, um zu sehen, wer was gemacht hat, oder auf einen Bereich wie **Apps**, **Zugriff** oder **Backups**, um nur dessen Änderungen zu sehen. Der Rest der Woche bleibt im Bild, blasser.
2. Klicke auf eine App, einen Tag oder einen Stapel, um nur das zu lesen. **Alles zeigen** führt zurück.
   Die letzte Spalte, **Geplant**, zeigt als Umrisse, was in den nächsten Tagen kommt: Updates, die auf das Zeitfenster warten, die nächsten Backups, Wiederherstellungstests und geplante Wartung an einem Server. Klicke darauf, um nur das zu lesen. Nichts darin ist geschätzt: Alles kommt aus dem Zeitfenster für Updates, dem Zeitplan der Backups einer App, der Regel für den wöchentlichen Wiederherstellungstest oder der Wartung, die ein Admin geplant hat.
3. Unter dem Bild stehen die Änderungen nach Tagen, jede mit der App und an deren Ecke, wer es war, und wie sie ausging, wenn etwas nicht klappte. **Ganze Woche zeigen** zeigt mehr, und **Ältere Änderungen zeigen** geht Seite für Seite zurück, durch dieses Jahr und die drei davor.
4. Klicke auf eine Änderung, um sie zu öffnen: die App vorher und nachher, die gelaufenen Schritte, warum sie lief, **Der Beweis** (ihre Prüfungen, jeder Wert neben seiner Grenze) und bei der Änderung eines Agenten **Wie der Agent darauf kam**.

Admins und Auditoren sehen auch, wenn jemand eine Person gesperrt oder wieder hereingelassen hat, und wer es war. Pausiert oder startet eine Person ihren eigenen Assistenten, ist das eine Änderung wie jede andere, ebenso, wenn ein Admin eine App der Firma pausiert oder startet ([Eine App installieren](https://get.eigen-platform.com/docs/de/guide/apps.md)).

Hat die Änderung eines Agenten nicht geklappt, sagt er es selbst: Die Zeile beginnt mit „Mein Fehler“, sagt in einfachen Worten, was schiefging und was der Agent deshalb getan hat, etwa welche Änderung er stattdessen vorgeschlagen hat. Das gilt für eine, die gescheitert oder rückgängig gemacht ist, und für eine, bei deren Aufgabe am Ende steht, dass sie nicht geholfen hat.

## Eine Einstellung genehmigen, die ein Agent vorschlägt

Was ein Passwort oder einen Schlüssel braucht, etwa der Speicherort für Backups, Mail und Modelle, ist ein Vorschlag bei der Aufgabe des Agenten, nicht unter Änderungen. Dasselbe gilt für den Aufruf eines Tools von außen, um den du nicht gebeten hast.

1. Prüfe bei der Aufgabe die Werte, und fülle aus, was nur du kannst, etwa ein Passwort oder einen Schlüssel.
2. Klicke auf **Ja, mach das** oder **Nein**.

Ergebnis: Die Schlüssel gehen direkt in das Secret der Einstellung, nie in die Aufgabe oder an den Agenten.

## Ein Update oder eine Wiederherstellung rückgängig machen

1. Klicke in der Woche unter Änderungen neben dem fertigen Update oder der Wiederherstellung auf **Rückgängig**.
2. Oder öffne sie und klicke auf **Änderung rückgängig machen**.

Ergebnis: Eine neue Änderung stellt wieder her, was die erste ersetzt hat, mit einem Backup vorher und einer Prüfung, ob die App gesund ist. Ein Update bekommt die früheren Einstellungen zurück. Eine Wiederherstellung bekommt die Daten von kurz davor zurück, aus dem Backup, das sie zuerst gemacht hat. Was seitdem geschrieben wurde, verschwindet und bleibt im Backup, das dabei entsteht. Rückgängig machen können nur Admins.

## Gut zu wissen

- Eine Prüfung beweist nach dem ersten Gesundheitscheck, dass die Änderung geklappt hat: Arbeitsspeicher, Prozessor oder Antwortzeit unter einer Grenze, keine Neustarts oder keine Zeile im Log mit einem bestimmten Text, so lange, wie du festlegst.
- Die Seite einer Änderung zeigt **Was sich geändert hat**, **Warum** und was passiert, **Wenn es schiefgeht**. **Technische Details** nennt Backup, Image und Referenz, **Genaue Änderung anzeigen** zeigt, was sie schreibt.
- Auf der Seite einer App oder eines Servers markiert jedes Diagramm die Änderungen in seinem Zeitraum. Admins öffnen eine, um Prozessor, Arbeitsspeicher, Antwortzeit und Fehler davor und danach zu vergleichen. Dass die Änderung einen Unterschied verursacht hat, steht dort nie.
- Neustarts und Installationen lassen sich nicht rückgängig machen. Statt einer Installation entferne die App ([Eine App entfernen](https://get.eigen-platform.com/docs/de/guide/remove-app.md)). Auch eine Wiederherstellung der Postfächer nicht: Stelle auf der Seite Mail unter dem Mail-Backup einen früheren Stand wieder her.
- Schlägt ein Agent in derselben Aufgabe später eine andere Änderung für dieselbe App vor, nach deiner Antwort oder nach Neuigkeiten zu einer Änderung, wird seine frühere, die noch wartet, zurückgelegt: Der Verlauf nennt sie „ersetzt durch einen überarbeiteten Vorschlag des Agenten“, und du entscheidest nur über die neue.

## Wenn es nicht klappt

- Jeder Fehler in der Console liest sich gleich: was passiert ist, warum und was zu tun ist, mit einem Knopf für den Schritt, der hilft. **Erneut versuchen** wiederholt, was du getan hast, wo das hilft. Admins klicken auf **Mit dem Agenten beheben**: Ops sieht direkt dort nach und kennt schon alles dazu, und du kannst ihm antworten. **Technische Details** zeigt den Code des Fehlers, den Eintrag, der ihn beweist, und den technischen Text.
- **Wartet** seit Langem: Niemand mit dem Recht dazu hat entschieden. Eine wartende Änderung verfällt nicht. Genehmige sie, oder frag einen Admin.
- **Rückgängig gemacht**: Der Gesundheitscheck oder eine Prüfung ist gescheitert, und die Plattform hat die früheren Einstellungen wiederhergestellt. Die Daten bleiben, wie sie sind. Die Änderung nennt das Backup von davor, und eine Person entscheidet, ob es wiederhergestellt wird ([Daten aus einem Backup wiederherstellen](https://get.eigen-platform.com/docs/de/guide/restore.md)).
- Gescheitert: Die Änderung lief nicht bis zum Ende, ihre Seite sagt, warum. Bei einer gescheiterten Installation bleibt die App da, damit ein Agent die Ursache finden kann.
- „An Nextcloud hat sich etwas geändert, seit du dir diese Änderung angesehen hast“: Die App ist inzwischen weiter. Lies den neuen Plan und entscheide dann.
- „Mach erst die späteren Änderungen rückgängig, angefangen bei der neuesten“: Die App wurde nach diesem Update noch geändert. Dasselbe gilt für eine Wiederherstellung: Ein späteres Update oder eine spätere Wiederherstellung der App kommt zuerst dran. Mehr Platz, den die App seitdem bekam, stört nicht: Er bleibt, und der Rest geht zurück.
- Das Backup von vor der Wiederherstellung ist weg: Es wird nicht mehr aufbewahrt, der Stand von davor kann also nicht zurückkommen. Stelle ein anderes Backup wieder her ([Daten aus einem Backup wiederherstellen](https://get.eigen-platform.com/docs/de/guide/restore.md)).
- „Über deine Fassung dieser Änderung entscheidet nur ein Admin“: Du bist Manager, und deine Fassung öffnet die App für mehr Personen, einen Port, die Plattform oder die Mails von Personen. Genehmige sie wie vorgeschlagen, oder frag einen Admin.
- **Änderung bearbeiten** fehlt: Nur die Änderung eines Updates selbst lässt sich bearbeiten. Ein Neustart, eine Wiederherstellung, ein Entfernen oder eine Installation hat keine Einstellungen dafür, und das Update einer eigenen App oder ein Rückgängigmachen schreibt ein ganzes Manifest. Lehne sie ab und sag, was du stattdessen willst.
- Ein Update, das nichts geändert hat, zeigt seine Prüfungen als „Nicht gelaufen“.

## Details

- Die Seite der Änderung zeigt außerdem: bei einer Wiederherstellung das Backup, und die Datei, wenn nur eine zurückkommt; bei einer Installation oder einem Update mit anderem Zugriff, was die App bekommt (wer sich anmeldet, wer sie öffnen darf, Ports ohne Anmeldung, Daten, Schlüssel, Modelle, das Internet, die Art Server), mit einer Warnung bei allem, was ohne Anmeldung erreichbar ist; unter **Image** das Image, auf das die Version festgelegt ist; wie eine Kopie der App lief, wenn ein Agent die Änderung dort zuerst ausprobiert hat; und **Genaue Änderung anzeigen**.
- Beim Zurücknehmen gelten entweder wieder die früheren Einstellungen, und die Daten bleiben, wie sie sind, oder das Backup von kurz vor der Änderung kommt zurück, und was die App seitdem geschrieben hat, geht verloren. Ein gewachsener Speicher oder eine Datenbank wird nie wieder kleiner, eine Änderung, die nur mehr Platz gab, lässt sich also nicht rückgängig machen: Auf ihrer Seite steht **Der Platz bleibt**.
- Ein Ja gilt genau für das, was du gesehen hast. Wählst du in der Antwort eines Agenten einen Vorschlag, fallen die anderen weg. **Prüfungen ändern** macht aus dem Knopf **Mit diesen Prüfungen genehmigen**.
- **Änderung bearbeiten** genehmigt deine Fassung im selben Schritt, nie vorher: Die Plattform prüft sie wie einen Vorschlag, legt das Image deiner Version fest und bewertet das Risiko neu. Die Änderung behält neben dem, was läuft, was vorgeschlagen war (`proposed` und `patch` in `getChange`), und deinen Namen als den, der genehmigt hat. Der Verlauf zeigt also, wer was geändert hat. Der Agent erfährt, was gelaufen ist. Ein Manager entscheidet über eine Fassung nur, wenn das Recht für den Vorschlag und für die Fassung reicht.
- Was die Plattform noch braucht, ist sofort da: der letzte Monat und die neuesten 20 Änderungen jeder App. Alles Ältere wandert in die Datenbank der Plattform und kommt, wenn du danach fragst, mit derselben Seite und denselben Worten (`before` von `listChanges`). Bei mehr als 500 Änderungen im Monat gehen die ältesten früher dorthin, nie innerhalb einer Woche. Dort bleiben sie dieses Jahr und die drei danach.
- Der Grund einer Ablehnung hat höchstens 1000 Zeichen, der eines Managers bleibt bei der Änderung. Alle anderen sehen nur den Plan, mit „Wartet auf einen Admin“. Dein Assistent genehmigt oder lehnt für dich ab, wenn du es ihm sagst. Um Daten endgültig zu löschen, braucht er deine Genehmigung für genau das.
- Prüfungen: bis zu acht je Installation, Update oder Neustart, jede für 1 Minute bis 7 Tage, ab zwei Minuten, nachdem die App gesund ist. Sie kann bestanden, gescheitert oder nicht eindeutig sein (das zählt nie als bestanden) oder noch laufen. Eine, die innerhalb von 15 Minuten scheitert, macht ein Update rückgängig, lässt eine Installation scheitern (die App bleibt zum Untersuchen) oder einen Neustart und eröffnet eine Aufgabe, um die Ursache zu finden. Später eröffnet sie nur die Aufgabe. Solange eine Änderung geprüft wird, beginnt keine andere derselben App, außer nach einer Installation: Ist die App gesund, beginnt die nächste, und die Prüfungen der Installation enden.
- Die Seite Start zeigt die neuesten fünf wartenden Änderungen.
- Alles, was auf dich wartet, ist auch eine Liste mit einer Zahl, `listInbox`: Änderungen, über die du entscheidest, Wünsche aus dem Team, eine Frage, eine Einstellung, ein Recht oder ein To-do eines Agenten, ein Alarm des Schadsoftware-Sensors, den jemand beurteilen muss, und was in deinen Apps wartet, etwa eine Rechnung, bevor sie rausgeht. Die Seite Start zeigt dieselbe Liste. Die Knöpfe einer App funktionieren direkt dort, und ihr Name darüber sagt, wo es wartet. Antwortet eine App gerade nicht, sagt es die Liste. Nicht jede App kann das melden: Deine eigene tut es, sobald ihr Manifest das Tool dafür nennt (`mcp.waiting`). Jeder Eintrag sagt, worum es geht, wer wann gefragt hat, und mit welchen Aufrufen man antwortet. Ein Admin sieht alles, ein Manager die Änderungen der Apps seiner Abteilungen, und alle, was in den Apps wartet, die sie öffnen. Dein eigener Assistent und die Agenten, die für dich arbeiten, lesen dieselbe Liste (nie die Worte aus dem Team), sagen dir, was wartet, und führen aus, was du entscheidest: „Genehmige die ersten zwei“. Was zu einer App gefragt war, endet von selbst, wenn sie entfernt wird: Der Vorschlag, die Frage oder das Recht verlässt die Liste und bleibt im Gespräch, das den Grund nennt. `snoozeInbox` verschiebt einen Eintrag nur für dich, bis zu 30 Tage: Er zählt nicht mehr mit und kommt von selbst zurück.
- Das Bild umfasst die letzten sieben Tage, gezählt wie auf der Seite Start. **Als Nachweis exportieren** lädt die gezeigten Zeilen als CSV herunter.
- Rückgängig machen geht nur, solange die App so ist, wie das Update oder die Wiederherstellung sie hinterlassen hat. Bei einer Wiederherstellung geht es, solange die Plattform das Backup behält, das sie zuerst gemacht hat, also so lange wie jedes Backup ([Wie Backups deine Daten schützen](https://get.eigen-platform.com/docs/de/guide/how-backups.md)). Skripte mit dem Konto eines Admins rufen `undoChange` auf. Dein Assistent und die Agenten tun es, wenn du darum bittest, ein Agent nie von sich aus.
- Den Vorschlag für eine Einstellung kannst du erst genehmigen, wenn der Agent geantwortet oder gefragt hat. **Nein** sagt es dem Agenten, der deinen Grund erfährt, wenn du antwortest.
- Die Wirkung einer Änderung vergleicht 1 Stunde, 1 Tag und 1 Woche vor ihrem Beginn und nach ihrem Ende, mit den anderen Aktionen in diesen Zeiträumen.
