> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Personen in Gruppen ordnen

Ordne Personen in Gruppen, Abteilungen und Teams und entscheide darüber, wer welche Apps bekommt.

Eine Gruppe ist eine Liste von Personen. Gruppen entscheiden, wer welche App öffnen darf, und einige geben eine Rolle auf der Plattform ([Wer was darf](https://get.eigen-platform.com/docs/de/guide/roles.md)). Bilde Gruppen so, wie deine Firma aufgebaut ist, nicht eine pro Person: Einer einzelnen Person gibst du eine App auch ohne Gruppe ([Festlegen, wer eine App öffnen darf](https://get.eigen-platform.com/docs/de/guide/access.md)). Es gibt drei Arten:

- **Gruppe**: eine einfache Liste. Alle darin bekommen die Apps, die für sie offen sind.
- **Abteilung**: enthält Teams. Ihre Apps bekommen ihre eigenen Mitglieder und die aller ihrer Teams.
- **Team**: gehört zu einer Abteilung. Seine Mitglieder bekommen die Apps des Teams und die der Abteilung.

Apps gehen nur nach unten weiter. Ein Beispiel: die Abteilung Vertrieb mit den Teams Vertrieb Nord und Vertrieb Süd. Eine App für den Vertrieb öffnet sich für beide Teams, eine nur für Vertrieb Nord allein für dieses.

Bevor du anfängst: Du brauchst die Rolle Admin. Gruppen stehen unter Zugriff, `https://console.cloud.example.com/access`: **Wer was nutzen darf** zeichnet für jede Gruppe eine Tür, davor ihre Personen und dahinter die Apps, zu denen sie führt. Als Erstes kommt die Tür für alle.

## Eine Gruppe erstellen

1. Klicke auf **Neue Gruppe**.
2. Gib den **Namen** ein, so wie ihr ihn in der Firma sagt, etwa Vertrieb oder Büro Süd. So steht er überall.
3. Wähle die Art: **Abteilung**, **Team** oder **Gruppe**. Bei einem Team tippe auch auf seine Abteilung.
4. Klicke auf **Gruppe erstellen**.

Ergebnis: Die Gruppe hat eine eigene Tür. Die Tür eines Teams steht unter der seiner Abteilung.

## Personen zuordnen

1. Klicke an der Tür auf den Namen der Gruppe.
2. Tippe auf die Personen, die dazugehören. Oben steht, wer dazugehört, darunter, wer dazukommen könnte. Ein Tippen ordnet eine Person sofort zu.

Ergebnis: Es gilt sofort und ohne Genehmigung, und die Seite sagt, welche App die Person bekommt oder verliert. In der App selbst gilt es ab der nächsten Anmeldung dort. Das Blatt einer Person auf der Seite Team zeigt ihre Gruppen auch, und ein Tippen dort tut dasselbe.

## Eine Gruppe umbenennen

1. Öffne die Gruppe.
2. Ändere den Namen unter **Wie ihr sie nennt** und klicke auf **Umbenennen**.

Ergebnis: Sie heißt überall sofort so. Ihre Personen, ihre Apps und jede Regel für sie bleiben.

## Die Art einer Gruppe ändern

1. Öffne die Gruppe.
2. Wähle unter **Was sie ist** die neue Art, und bei einem Team seine Abteilung.
3. Klicke auf den Knopf darunter, etwa **Zum Team machen**.

Kommt ein Team in eine andere Abteilung oder wird es eine einfache Gruppe, verlieren seine Mitglieder bei der nächsten Anmeldung die Apps der alten Abteilung. Wird ein Team eine Abteilung oder eine einfache Gruppe, behält es seine Mitglieder und seine eigenen Apps.

## Eine Gruppe entfernen

Für eine aufgelöste Abteilung, ein Team, das es nicht mehr gibt, oder eine Gruppe zum Ausprobieren.

1. Öffne die Gruppe und klicke unten auf ihrem Blatt auf **Entfernen**.
2. Lies, was sich ändert. Links steht die Gruppe, die Linien rechts davon zeigen, was an ihr hängt. **Bleiben in der Firma** meint die Personen darin: Ihre Konten, Dateien und Mails bleiben unberührt. Darunter steht jede App, die die Gruppe öffnete, bei einem Team auch jede App seiner Abteilung, mit den Personen, die sie danach nicht mehr öffnen können. Was jemand über eine andere Gruppe bekommt, ist mitgezählt. Eine Linie mit Lücke steht für etwas, das endet.
3. Klicke auf **Entfernen** mit dem Namen der Gruppe, oder auf **Noch nicht**.

Ergebnis: Die Gruppe ist weg, und die Seite sagt, was passiert ist. Zuerst wird die Gruppe aus jeder App genommen, als Änderung, die mit dem Entfernen genehmigt ist. So nennt keine App eine Gruppe, die es nicht mehr gibt. War es die letzte Gruppe einer App, öffnet sie sich nur noch für Admins, bis du sie wieder jemandem gibst. Aus Versehen für alle offen ist sie nie. Apps, die für die Gruppe die Tools einer anderen App nutzten, tun das nicht mehr, und eine Regel nur für die Gruppe fällt weg, auch in persönlichen Apps.

Eine Abteilung mit Teams muss warten: Das Blatt nennt die Teams, ein Tippen öffnet jedes. Entferne zuerst die Teams, dann die Abteilung. Die Personen bleiben in der Firma. Die Gruppen der Plattform selbst, etwa die Admins, bleiben.

Das lässt sich nicht rückgängig machen: Eine neue Gruppe mit demselben Namen ist leer und öffnet nichts. Willst du weniger ändern, nimm einzelne Personen aus der Gruppe oder die Gruppe von einer App.

## Gut zu wissen

- Ops macht das auch für dich. Gib ihm die ganze Aufgabe, etwa „Richte Vertrieb, Support und Finanzen als Abteilungen ein“, und es erledigt alles, mit einem einzigen **Rückgängig** ([Eine ganze Aufgabe abgeben](https://get.eigen-platform.com/docs/de/guide/whole-job.md)).
- Welche Gruppen eine App öffnen dürfen, legst du auf der Seite der App fest ([Festlegen, wer eine App öffnen darf](https://get.eigen-platform.com/docs/de/guide/access.md)). Oder unter Zugriff: Klicke auf die App und dann auf die Tür jeder Gruppe, die sie öffnen darf, oder auf die für alle. Die Leiste unten sagt, wer hineinkommt und wer nicht mehr. Klicke auf **Zugriff geben**, **Zugriff entziehen** oder **Speichern**. Klickst du dort auf ein Gesicht, siehst du, was die Person öffnet. Unter **Einzelne Personen** steht, wer ohne Gruppe eine App bekommen hat, und welche. **Personen auswählen** führt zur App, die du gerade in der Hand hast. Getrennt davon stehen die Apps, die noch **Geschlossen** sind, bis sie eingerichtet sind, und die mit **Keine Anmeldung**. **Als Liste exportieren** lädt alles als Tabelle herunter.
- Soll eine Abteilungsleitung über Updates, Neustarts und Wiederherstellungen der Apps ihrer Abteilung entscheiden, nimm sie in die Gruppe der Abteilung auf, nicht nur in ein Team davon, und gib ihr die Rolle Manager ([Wer was darf](https://get.eigen-platform.com/docs/de/guide/roles.md)).
- Auf Gruppen tippst du auch, wenn du jemanden einlädst ([Eine Person hinzufügen](https://get.eigen-platform.com/docs/de/guide/people.md)).

## Wenn es nicht klappt

- Eine Person sieht eine App nicht, obwohl sie jetzt in der Gruppe ist: Sie muss sich dort neu anmelden. Prüfe auf der Seite der App, für welche Gruppen sie offen ist.
- Für ein Team wird erst eine Abteilung verlangt: Jedes Team gehört zu einer.
- Es gehören noch Teams dazu: Eine Abteilung wartet auf ihre Teams. Entferne sie zuerst.
- Das Entfernen hält bei einer App an und nennt den Grund: Die Gruppe ist noch da, die Apps davor sind schon erledigt. Behebe den Grund (starte etwa eine pausierte App) und klicke noch einmal auf **Entfernen**.
- Ein Team oder eine Abteilung lässt sich nicht verschieben: Ein Team gehört zu einer Abteilung, eine Abteilung zu keiner, und eine Abteilung mit Teams bleibt eine. Verschiebe oder ändere zuerst ihre Teams.
- „Vertrieb gibt es schon.“ oder „Dieser Name ist schon vergeben“: Zwei Gruppen heißen nie gleich, egal welcher Art. Wähle einen anderen Namen.

## Details

- Eine Gruppe hat einen Titel, den Personen lesen, und darunter einen Namen, den Zugriff, Budgets, Regeln und Apps kennen: „Büro Süd“ ist `buero-sued`. Der Name entsteht aus dem ersten Titel und ändert sich nie, auch nicht beim Umbenennen. Über die API gibst du beides an (`createGroup`, `setGroupStructure` mit `title`). Ein Name hat 2 bis 63 Zeichen: Kleinbuchstaben, Ziffern, Punkt, Unterstrich oder Bindestrich. Namen mit `cell-` am Anfang sind die Rollengruppen der Plattform: Sie können weder Abteilung noch Team werden und keine Art bekommen.
- Höchstens zwei Ebenen: Ein Team gehört zu genau einer Abteilung, eine Abteilung zu keiner, und ein Team enthält keine Teams. Eine Abteilung bekommt nicht die Apps ihrer Teams, ein Team nicht die eines anderen.
- In der Mitgliederliste einer Abteilung stehen nur ihre direkten Mitglieder, ihre Teams haben eigene. Bei Apps, die ein Team über seine Abteilung bekommt, steht deren Name.
- Jedes Tippen sendet nur diese eine Person. Zwei Admins, die dieselbe Gruppe bearbeiten, machen einander also nichts rückgängig.
- Wer schon in einer App ist, behält die Sitzung, bis sie abläuft. Wer eine Gruppe verlässt, verliert die Tokens, die Dienste von außen für die Person haben ([Mit dem Firmenkonto bei anderen Diensten anmelden](https://get.eigen-platform.com/docs/de/guide/sso.md)).
- Ist keine Gruppe ausgewählt, ist eine App für alle offen, die hier arbeiten. Apps ohne die Anmeldung der Plattform lassen sich nicht auf Gruppen begrenzen.
- Auditoren lesen Gruppen. Agenten ändern sie sofort, wenn ein Admin darum bittet und Gruppe und Personen nennt. Das Entfernen einer Gruppe und eigene Ideen der Agenten warten auf die Genehmigung eines Admins. Jede Änderung steht im Aktivitätsprotokoll.
- Gruppen, die ihre Mitglieder zu Superusern des Identitätsdienstes selbst machen, werden abgelehnt (403): Die verwaltest du dort, nicht hier.
