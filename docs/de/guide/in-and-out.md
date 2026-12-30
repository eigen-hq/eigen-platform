> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Sehen, wer hereinkommt und was hinausgeht

Wer jede App öffnen kann und wer es getan hat, was deine Apps und Agenten an KI-Anbieter senden und wohin sich Apps im Internet verbinden, in einem Bild.

Drei Fragen kommen in jeder Firma auf, von Kunden, bei einer Prüfung oder aus eigenem Antrieb: Wer sieht unsere Daten, was geht an den KI-Anbieter, und was spricht mit dem Internet? Die Plattform beantwortet alle drei auf einer Seite, aus dem, was sie selbst aufzeichnet.

Bevor du anfängst: Du brauchst die Rolle Admin oder Auditor. Auditoren lesen hier alles und ändern nichts.

## Das Bild ansehen

Öffne Netzwerk, `https://console.cloud.example.com/in-and-out`. In der Leiste ist es ein Reiter von **Schutz und Updates**, als **Netzwerk**.

Der Satz oben sagt, was du dir zuerst ansehen solltest: eine App, die mit dem Link für alle offen ist, Support, den du hineingelassen hast, oder ein neues Ziel im Internet. Gibt es nichts, sagt er, wie Personen hineinkommen. Die Zeile darunter zählt, wer wie viele Apps erreicht.

Unter **Netzwerkverkehr deiner Plattform** steht das Bild:

- Links die Türen, von der offensten bis zur am besten geschützten: **Alle mit dem Link**, **Geräte und Programme**, die über Ports hereinkommen, **Personen von außen**, die du eingeladen hast, samt Support, und **Dein Team** mit seinen Assistenten. Offen steht nur eine Tür, an der sich niemand anmelden muss. Eine graue Tür nutzt niemand.
- Hinter jeder Tür die Apps, zu denen sie führt. Führen mehrere Türen zu einer App, steht sie hinter der offensten. Apps ohne Tür, etwa eine Datenbank, stehen unten.
- Rechts die Wege hinaus, die meistgenutzten zuerst: **Das Internet**, **KI-Modelle**, **Backups und Mail** und **Verbundene Dienste**. Eine Lichtbahn ist so dick wie das, was in 7 Tagen hindurchging. Ein Ziel, das eine App noch nie aufgerufen hat, steht zuerst und trägt einen gelben Ring.

Zeig auf etwas oder klicke auf eine App, dann bleibt hell, womit sie verbunden ist: wer hinkommt und wohin sie sich verbindet. Ein Klick auf eine Tür, einen Weg hinaus oder ein Logo öffnet die Einzelheiten.

## Über ein neues Ziel im Internet entscheiden

Hat eine App ein Ziel aufgerufen, das sie noch nie erreicht hat, wartet das oben unter **Wartet auf dich** auf einen Admin: die App, eine Linie und das Ziel.

1. Lies die App und das Ziel.
2. Klicke auf **Das ist so gewollt**, wenn es zur App gehört. Dann gilt es nicht mehr als neu.
3. Oder klicke auf **Ansehen**, um zu sehen, wie oft und seit wann, oder auf **Fragen**: Der Agent sieht sich die App an und sagt dir, warum sie sich dorthin verbindet.

## Wer eine App sehen kann

1. Klicke auf **Wer deine Apps öffnet** und dann auf die App. Um sie herum steht ein Licht für jede Person, die sie öffnen darf, hell, wenn sie es in den letzten 30 Tagen getan hat. Apps, die für alle offen sind, und Apps mit Ports stehen zuerst, der Rest öffnet sich über den Link zu allen Apps.
2. Die Linie oben auf dem Blatt zeigt, wer hineinkommt, mit oder ohne Anmeldung, und wie weit die App hinausgeht. Lies **Wer sie öffnen darf**: die Gruppen oder alle, die hier arbeiten, wer von außen dazukam, und jede Person mit Namen. Ein grauer Name hat sich seit 30 Tagen nicht angemeldet.
3. Lies **Wie man sie erreicht**: ihre Anmeldung, und ob man sie aus dem Internet oder nur aus dem Netz deiner Firma erreicht. Ports und weitere Adressen ohne Anmeldung stehen darunter. Klicke auf **Anzeigen**, um sie zu sehen.
4. Um es einzugrenzen, klicke neben **Wer sie öffnen darf** auf **Ändern**, tippe auf die Gruppen oder wähle jemanden unter **+ Person**, und klicke auf **Ändern**. Es gilt sofort, **Rückgängig** nimmt es zurück.
5. Unter den Personen stehen die anderen Apps, die in ihr als die angemeldete Person lesen und schreiben, und für wen. Wegnehmen kannst du das auf der Seite der jeweiligen App ([Eine App die Daten einer anderen nutzen lassen](https://get.eigen-platform.com/docs/de/guide/app-uses-app.md)).
6. Um zu ändern, von wo sie sich öffnet, klicke neben **Wie man sie erreicht** auf **Ändern**: alle, nur wer hier angemeldet ist, oder nur aus dem Netz deiner Firma, dann **Ändern** ([Festlegen, wer eine App öffnen darf](https://get.eigen-platform.com/docs/de/guide/access.md)).

Ergebnis: Ist die Änderung durch, sehen Personen außerhalb der Gruppen bei der nächsten Anmeldung die Seite der Plattform statt der App ([Festlegen, wer eine App öffnen darf](https://get.eigen-platform.com/docs/de/guide/access.md)).

## Was an den KI-Anbieter geht

1. Klicke auf **KI-Anbieter** und dann auf einen Anbieter.
2. Lies, was er diesen Monat bekommen hat: Tokens hin und zurück und die Kosten zu den Preisen deiner Plattform. Darunter jede App, jeder Agent, jede Person, jeder Schlüssel und jeder eigene Assistent, der ihn genutzt hat, und welche Art Daten das ist: bei einer App, was Personen dort eingeben, bei einem Agenten, was er für seine Aufgaben liest.
3. Um eine App auf ein anderes Modell umzustellen, klicke auf die App, tippe unter **KI-Modelle** auf eines der eigenen Modelle der Plattform, dann geht nichts hinaus, oder auf einen anderen Anbieter, und klicke auf **Umstellen**.

Ergebnis: Die App fragt das neue Modell, sobald die Änderung durch ist ([Festlegen, welche Modelle eine App nutzt](https://get.eigen-platform.com/docs/de/guide/app-models.md)).

Was gesendet wurde, liest und speichert die Plattform für diese Seite nie. Die Art der Daten ergibt sich daraus, wer sie gesendet hat. Die Zahlen hat die Plattform selbst gezählt.

## Wohin sich Apps im Internet verbinden

1. Klicke auf **Das Internet**. Dort ist jedes Ziel der letzten 7 Tage ein Kreis: je größer, desto öfter, mit einem leichten orangen Schein, wenn es neu ist. **Alle Adressen nach App** zeigt sie alle, je App und je Teil der Plattform, mit einem Licht pro Tag.
2. Klicke auf ein Ziel, um zu sehen, wie oft es an jedem Tag aufgerufen wurde, seit wann und von welchen Apps. Für jede App:
   - **Das ist so gewollt**: Es gehört zur App und gilt nicht mehr als neu.
   - **Fragen, warum**: Der Agent sieht sich die App an und sagt dir, warum sie sich dorthin verbindet.
   - **Schließen**: Die Plattform öffnet oder schließt für eine App das ganze Internet, nicht ein einzelnes Ziel. Deshalb nennt sie vor dem Klick, was die App sonst noch verliert. **Rückgängig** öffnet es wieder, und mit **Anderen Weg suchen** sucht der Agent einen Weg, nur dieses Ziel zu schließen.
3. Auf dem Blatt der App ist dasselbe **Trennen**, neben **Kommt ins Internet**, dann **Vom Internet trennen**.

## Was sonst hinausgeht und wer sonst hineinkommt

- Klicke im Bild auf Backups, Mail, Warnkanäle, Agenten und Tools von außen, die Websuche oder die Dienste mit euren Konten, um zu lesen, wohin es geht, ob es verschlüsselt ist und wer es nutzt. Die Websuche für Agenten schaltest du unter KI ein und aus ([Agenten im Web suchen lassen](https://get.eigen-platform.com/docs/de/guide/web-access.md)).
- Klicke links auf die Assistenten von Personen oder den Support, um zu lesen, wem sie gehören und bis wann sie hineinkommen.
- **Zugänge für Geräte und Programme** zeigt jeden als offen oder zu: Apps, deren Ports oder weitere Adressen Geräte ohne Anmeldung hineinlassen, gelb, und für Admins die Anmeldung für Dienste von außen, Modelle für Programme auf Laptops, Mailprogramme und Zugänge zu Datenbanken. Ein Klick öffnet die jeweilige Seite. **Datenbanken und Zugänge** zeigt die eigenen Datenbanken der Plattform, wo ein Admin auch eine hinzufügt, und jedes Programm mit einem Zugang zu einer.

## Wenn es nicht klappt

- „Hier fehlt etwas, weil ein Teil der Plattform nicht geantwortet hat“: Der genannte Teil, etwa die Anmeldung, hat nicht geantwortet. Der Rest der Seite stimmt. Klicke in einer Minute auf **Erneut versuchen**.
- Eine App zeigt keine Ziele, obwohl sie das Internet nutzt: Sie verbindet sich direkt mit einer IP-Adresse, ohne nach einem Namen zu fragen, oder sie war in den letzten 7 Tagen still.
- „Ab jetzt wird festgehalten, wohin sich Apps verbinden.“: Die Aufzeichnung hat gerade erst begonnen.
- Bei einem Anbieter steht „Land unbekannt“: Die Plattform kennt ihn nicht. Frag ihn, wo er Daten verarbeitet, und lies seinen Vertrag zur Auftragsverarbeitung.

## Details

- Die Ziele stammen aus dem eigenen Namensdienst der Plattform. Er beantwortet jeden Namen, nach dem eine App vor dem Verbinden fragt. Eine Anfrage ist noch keine Verbindung, und was gesendet wurde, zeigt die Seite nicht. Aufbewahrt werden 35 Tage, gezählt nach Tag, App und Name.
- Neu: zum ersten Mal mehr als einen Tag nach der ersten Aufzeichnung der App angefragt, innerhalb der letzten 7 Tage.
- Abgelehnt: Eine eigene App, die nichts außerhalb erreichen darf, hat nach dem Ziel gefragt, und die Plattform hat ihr gesagt, es gebe keins.
- Ein Ziel, das eine App der Firma auf einem für sie geschlossenen Port anfragt, steht hier trotzdem: Verbindungen, die die Abschirmung verwirft, zeichnet die Plattform noch nicht auf.
- Wer sich angemeldet hat: die Anmeldungen der letzten 30 Tage, die die Anmeldung der Plattform aufbewahrt. Bei einer App, die für alle offen ist, gibt es keine.
- Die KI-Nutzung zählt ab dem Monatsersten in der Zeitzone der Plattform. Ein Modell mit unbekanntem Preis zählt geschätzt, und sein Anbieter sagt es ([Budgets für KI festlegen](https://get.eigen-platform.com/docs/de/guide/budget.md)).
- Für Assistenten und Skripte: `getBoundary` liest die ganze Seite, `setExpectedHosts` markiert Ziele als gewollt. Eingrenzen, von wo sich eine App öffnet und Modelle umstellen geht mit `setAccess`, `setReach` und `updateApp`.
