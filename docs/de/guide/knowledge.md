> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Wissen mit Team und Agenten teilen

Sieh dich um, was die Firma weiß und was zusammengehört, teile Anleitungen, Richtlinien und Links, und wähle, wer was liest.

Wissen ist das gemeinsame Notizbuch der Plattform: Anleitungen, Richtlinien, Entscheidungen, Links zu Dokumenten und was deine Firma in Apps wie ihrem Wiki schreibt. Wen du auswählst, findet, was du teilst, ebenso deren eigene Assistenten (siehe [Deinen eigenen Assistenten verbinden](https://get.eigen-platform.com/docs/de/guide/assistant.md)) und mit Grenzen die Agenten. Auf „Wie stellen wir eine gelöschte Datei wieder her?“ kommt dann die Antwort der Firma und keine Vermutung.

Wissen, `https://console.cloud.example.com/knowledge`, können alle öffnen, die hier arbeiten, auch ohne Rolle.

## Umsehen

Wissen öffnet sich als lebendige Wolke, wie ein Gedächtnis: Jeder helle Punkt ist ein Eintrag, und was nah beieinander liegt, gehört zusammen. Die großen Kacheln sind die Apps, aus denen die Einträge kommen, was Personen geteilt haben, und diese Anleitung. Die Wolke dreht sich langsam, Licht läuft an ihren Fäden von Eintrag zu Eintrag, und was dein Zeiger berührt, leuchtet auf.

1. Zieh, um sie zu drehen. Scrolle oder zieh mit zwei Fingern auf, um näher heranzugehen, dann erscheinen Titel. **Alles** zeigt wieder das Ganze, **Drehen** hält das langsame Drehen an oder startet es wieder.
2. Klicke auf eine Kachel im Raum oder darunter auf ihren Namen unter **Woher es kommt**, um nur den Teil einer App zu sehen.
3. Klicke auf einen Punkt. Der Raum fliegt dorthin und beleuchtet, was dazugehört, und ein Zettel daneben nennt die Verbindungen. Klicke auf **Öffnen**, dann öffnet sich der Eintrag neben dem Raum: sein Text, der Weg zur Quelle und die Verbindungen, jede mit ihrem Grund.
4. Klicke auf eine Verbindung oder einen leuchtenden Punkt, um von dort weiterzugehen. Der Weg zurück steht oben im Eintrag, die Zurück-Taste deines Browsers tut dasselbe.

Unter dem Raum sagen **Woher es kommt** und **Das Neueste** dasselbe in Worten, für Handy, Tastatur oder Screenreader.

## Etwas finden

Tippe in das Suchfeld. Kurz nach deinem letzten Buchstaben fliegt der Raum zu den Treffern und beleuchtet sie, und daneben stehen sie unter **Gefunden**. Enter öffnet den ersten. Du siehst deine eigenen Einträge und die, die mit allen, mit einer deiner Gruppen oder mit dir persönlich geteilt sind.

Frag in deinen Worten und deiner Sprache. Suchst du nach ein oder zwei Wörtern, kommen zuerst die Einträge, in denen sie stehen, und unter **Meint etwas Ähnliches** die, die dasselbe mit anderen Worten oder in einer anderen Sprache sagen: „Regenschirm“ findet auch „Was man bei Regen mitnimmt“. Ein Wort wird auch in einem längeren und mit anderer Endung gefunden: „Pumpe“ findet „Zahnradpumpen“, „übergabe“ findet „Schlüsselübergabe“. Stellst du eine ganze Frage, etwa „was tun bei Krankheit“, kommen zuerst die Einträge, die sie am besten beantworten. Die Liste ist kurz: Was nur entfernt damit zu tun hat, fehlt, und passt nichts, siehst du nichts. Eine Bestellnummer oder ein Name findet genau das.

Über den Einträgen steht unter **Gerade in deinen Apps**, was deine Apps in diesem Moment dazu haben: das Unternehmen, eine offene Rechnung, eine Frage von dort. Jede App zeigt nur, was du dort sehen darfst, und ein Klick öffnet es in der App. Antwortet eine App nicht, wird sie genannt. Apps, deren Tools die Plattform nicht durchsuchen kann, werden nicht gefragt.

Dein eigener Assistent findet beides genauso, und ein Agent, den du fragst, auch.

Was jemand aus dem Team in einer App geschrieben hat, die im Wissen ist, findest du hier auch, mit einem Knopf, der es in der App öffnet. Du musst nicht wissen, in welcher App es steht, und musst sie noch nie geöffnet haben.

## Sagen, was zusammengehört

Die Plattform verbindet Einträge von selbst: wenn einer Nummer, Adresse oder Person eines anderen nennt oder wenn eine App es sagt. Du kannst ergänzen, was sie nicht wissen kann, und entfernen, was falsch ist.

1. Öffne einen Eintrag und klicke auf **Verbinden**.
2. Klicke im Raum auf den Punkt des anderen Eintrags, oder tippe seinen Titel ein und wähle ihn.
3. Um eine Verbindung zu entfernen, klicke daneben auf das Kreuz. **Rückgängig** bringt sie zurück.

Unter **Könnte dazugehören** bietet ein Eintrag bis zu drei andere an, in denen es um dasselbe geht und die noch nicht verbunden sind. **Verbinden** neben einem verbindet beide. Das Kreuz sagt, dass sie nicht zusammengehören, dann kommt der Vorschlag nicht wieder.

Ergebnis: Alle, die beide Einträge lesen, sehen die Änderung. Eine entfernte Verbindung kommt nicht von selbst zurück.

## Wählen, wer die Texte für die Suche liest

Damit die Suche nach der Bedeutung findet, muss ein kleines KI-Modell jeden Eintrag einmal lesen. Das macht die Plattform von selbst: Sobald Personen oder Apps etwas geteilt haben und ein Server viel freien Arbeitsspeicher hat, läuft das Modell dort, und kein Text verlässt die Plattform. Hat kein Server genug übrig, wird ein Admin auf der Seite Start einmal gefragt: Ein Anbieter, den die Plattform schon nutzt, kann die Texte lesen, oder niemand tut es. Bevor ein Admin zustimmt, geht nichts an einen Anbieter. Ein Admin kann die Wahl jederzeit ansehen und ändern.

1. Klicke unter Wissen auf die kleine Zeile unter dem Suchfeld, etwa **Sucht auch sinngemäß** oder **Sucht nur nach Wörtern**.
2. Klicke auf **Wer die Texte liest** und wähle:
   - **Diese Plattform**: ein kleines Modell auf deinem eigenen Server. Es braucht etwa 290 MB Arbeitsspeicher.
   - **Anbieter**: Der Text jedes Eintrags und jede Suche gehen an den dort genannten Anbieter. Hier braucht es keinen Arbeitsspeicher. Die Plattform findet selbst ein kleines, günstiges Modell dieses Anbieters und sagt, was es kostet, alles zu lesen, meist weniger als einen Cent. Mit **Modell selbst nennen** nimmst du ein anderes.
   - **Niemand, nur Wörter finden**: Einträge werden nur über die Wörter darin gefunden. Eine Frage findet trotzdem die, in denen ihre wichtigsten Wörter stehen.
3. Klicke auf den Knopf darunter. Er sagt, was passiert.

Ergebnis: Die Suche funktioniert weiter, während alles einmal gelesen wird, und die Zeile zeigt, wie weit sie ist. Ein paar Hundert Einträge dauern einige Minuten.

## Etwas teilen

1. Öffne Wissen und klicke auf **Etwas teilen**.
2. Gib einen **Titel** ein.
3. Wähle unter **Betrifft** die ganze Plattform oder eine App. Das bestimmt, bei welchen Aufgaben Agenten den Eintrag lesen dürfen.
4. Schreib den **Text**: Schritte, Regeln, eine Entscheidung und ihren Grund. **Textdatei laden** füllt ihn aus einer `.md`- oder `.txt`-Datei.
5. Oder gib als **Link** an, wo der Rest steht. Ein Text, ein Link oder beides, eines davon muss sein.
6. Optional: Leg unter **Prüfen bis** ein Datum fest. Ab dann sagt der Eintrag, dass er geprüft werden sollte, weil er veraltet sein kann.
7. Wähle unter **Wer es außer dir liest** entweder **Alle hier**, Gruppen oder **Personen** mit ihren Benutzernamen, durch Kommas getrennt. Ohne Auswahl liest nur du ihn.
8. Klicke auf **Teilen**.

Ergebnis: Der Eintrag öffnet sich neben seinem Platz im Raum, verbunden mit dem, was er nennt, und alle, die ihn lesen dürfen, finden ihn in der Suche.

Oder sag es einem Agenten oder deinem eigenen Assistenten: „Teile mit allen: Der Drucker im ersten Stock braucht montags einen Neustart.“ Nenn dazu, wer es liest: alle, eine Gruppe oder eine Person. Der Eintrag gehört dir, als hättest du ihn hier geschrieben. „Merk dir, dass ...“ allein macht eine Notiz für die Agenten, keinen Eintrag.

## Eine App ins Wissen aufnehmen

Das meiste, was eine Firma weiß, steht in ihren Apps: Dateien, Aufgaben, Notizen, Kontakte, Tickets. Sind sie im Wissen, fragt man, statt zu suchen: „Was haben wir mit Akkutec vereinbart, und was ist noch offen?“

Paperless und Documenso sind von Anfang an dabei: Die Plattform weiß, was jemand dort privat hält, und lässt es draußen. Nach Nextcloud, Kaneo, Penpot und Forgejo fragt die Einrichtung einmal, wenn du sie auswählst. Jede andere nimmt ein Admin mit einem Klick auf.

1. Geh unter Wissen zu **Deine Apps** und klicke neben der App auf **Aufnehmen**. Oder öffne die App unter Apps und klicke unter **So ist sie eingerichtet** auf **Wissen**.
2. Lies, wer es danach findet. Wer die App öffnen darf, findet alles darin, auch was jemand dort privat hält, etwa eigene Notizen oder ein Board für zwei. Bei einigen Apps, etwa Paperless und Documenso, weiß die Plattform, was privat ist: Von ihnen kommt nur hinein, was alle in der App sehen, und die Seite sagt es. Sind das zu viele Personen, klicke zuerst auf **Zugriff ändern**. Solange die App noch auf ihre Einrichtung wartet, finden nur Admins, was darin ist.
3. Klicke auf **Ins Wissen aufnehmen**.

Ergebnis: Die ersten Einträge sind nach ein paar Minuten da, eine große App dauert länger. Danach sieht die Plattform alle fünf Minuten nach. Sie liest nur: In der App ändert sich nichts, und Passwörter und Schlüssel bleiben, wo sie sind.

Um einen Teil draußen zu lassen, öffne die Seite der App noch einmal und klicke auf **Im Wissen**. Unter **Was gelesen wird** siehst du, woraus die App besteht, etwa Dateien, Kalender oder Kommentare. **Ausschließen** neben einem nimmt ihn für alle heraus, **Aufnehmen** holt ihn zurück. Für einen einzelnen Ordner sag Ops: „Lass den Ordner Personal in Nextcloud nicht ins Wissen“.

Um die ganze App wieder herauszunehmen, klicke auf **Aus dem Wissen nehmen** und dann auf **Ja, herausnehmen**. Alles davon verlässt das Wissen innerhalb einer Minute.

Oder sag es einem Agenten oder deinem eigenen Assistenten: „Nimm Nextcloud ins Wissen auf.“

## Was Apps mitbringen

Einige Apps bringen von selbst mit, was Personen darin schreiben, etwa Eigen CRM und Eigen Service. Dafür ist nichts einzurichten. Die ersten Einträge kommen ein paar Minuten nach der Installation, Tausende davon dauern bis zu einer Stunde. Jede Person findet nur, was die App sie lesen lässt: Schließt du dort eine Seite für jemanden, ist sie hier sofort aus der Suche dieser Person verschwunden.

Wie es läuft, sieht ein Admin auf der Seite der App: Klicke unter **So ist sie eingerichtet** auf **Wissen**, dann siehst du, wie viele Einträge es seit wann sind und wann zuletzt nachgesehen wurde.

1. Um eine App draußen zu lassen, öffne sie unter Apps und klicke auf **Aus dem Wissen nehmen** und dann auf **Ja, herausnehmen**. Ihre Einträge verschwinden für alle. In der App ändert sich nichts.
2. Um sie wieder hereinzulassen, klicke auf **Ins Wissen aufnehmen**.

## Zu einem Eintrag fragen

Ops beantwortet Fragen zum Betrieb der Plattform. Ein Admin findet das Fragefeld am Ende einer Seite dieser Anleitung und bei dem, was Personen geteilt haben. Ops liest den Eintrag und was damit verbunden ist, soweit du oder ein Admin es geschrieben hat. Bei dem, was andere geschrieben haben, sag in deiner Frage, worauf es ankommt.

Ein Eintrag aus einer App, etwa ein Ticket oder ein Dokument, hat kein Fragefeld: Öffne ihn mit dem Knopf in seiner App und arbeite dort damit, oder frag deinen eigenen Assistenten, der liest, was du lesen darfst.

## Was die Agenten lesen

- Agenten lesen Einträge, die ein Admin geschrieben und mit allen oder mit den Admins geteilt hat, zur ganzen Plattform oder zur App ihrer Aufgabe.
- Arbeitet ein Agent für eine Person, liest er auch, was diese liest, wenn sie selbst oder ein Admin es geschrieben hat, und was in den Apps im Wissen steht, die diese Person öffnen darf.
- Was ein Agent liest, geht in seine Aufgabe, die jeder Admin lesen kann, und an den KI-Anbieter (siehe [Die KI-Modelle auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)). Schreib keine Passwörter oder Schlüssel in einen Eintrag.

## Gut zu wissen

- Deinen Eintrag änderst oder löschst nur du: **Ändern** und dann **Änderung speichern**, oder **Löschen** und dann **Ja, endgültig löschen**. Auch ein Admin liest einen Eintrag nur, wenn er mit ihm geteilt ist.
- Auch die Anleitung der Plattform steht hier, für diese Version und mit den Adressen deiner Plattform. Klicke unter **Woher es kommt** auf **Anleitung der Plattform**, um zu sehen, wie ihre Seiten zusammengehören.
- Mit der Tastatur: Die Pfeiltasten drehen den Raum, Plus und Minus gehen näher heran und zurück, Escape lässt den Punkt los. Die Listen unter dem Raum öffnen jeden Eintrag. Verlangt dein System weniger Bewegung, steht der Raum still und springt, statt zu fliegen.
- Ein Agent oder dein eigener Assistent schreibt hier nur, wenn du darum bittest. Der Eintrag gehört dann dir.

## Wenn es nicht klappt

- Ein erwarteter Eintrag ist nicht verbunden: Die beiden nennen einander nicht. Verbinde sie.
- **Dazu finde ich nichts, was mit dir geteilt ist.** Den Eintrag darfst du nicht lesen, oder die Suche braucht weniger oder andere Wörter.
- Die Suche sagt **Sucht nur nach Wörtern**, und niemand hat das gewählt: Kein Server hat viel freien Arbeitsspeicher, oder noch hat niemand etwas geteilt. Klicke darauf und wähle, wer die Texte liest. Heißt es, dass deine Anbieter kein Modell dafür haben, füge einen hinzu, der eines hat (siehe [Die KI-Modelle auswählen](https://get.eigen-platform.com/docs/de/guide/models.md)).
- Die Suche hat ein Problem oder wird nicht fertig: Klicke auf die Zeile. Sie sagt den Grund, etwa dass kein Server genug Arbeitsspeicher hat, ein Anbieter das Modell ablehnt oder das Budget der Suche aufgebraucht ist (siehe [Budgets für KI festlegen](https://get.eigen-platform.com/docs/de/guide/budget.md)). Bis es gelöst ist, findet die Suche Wörter.
- Eine Seite aus einer App fehlt: Neue und geänderte kommen innerhalb von etwa fünf Minuten an. Kann die Person sie in der App nicht öffnen, findet sie sie auch hier nicht. Eine lange Seite steht hier mit ihren ersten 20.000 Bytes, Wörter danach findest du nur in der App.
- Wer gerade zu einer Gruppe kam, findet deren Seiten hier vielleicht erst nach der nächsten Anmeldung in der App, weil eine App oft erst dann von der Gruppe erfährt. Wer eine verlassen hat, findet sie sofort nicht mehr.
- Beim Wissen auf der Seite der App steht **Unterbrochen**: Dort stehen der Grund und was zu tun ist. Wähle bei der App **Neu starten**, wenn sie das Wissen nicht mehr hereinlässt, sonst **Ops nachsehen lassen**. Solange die App nicht antwortet, findet niemand ihre Einträge, weil nur sie weiß, wer sie lesen darf.
- Etwas aus einer aufgenommenen App fehlt: Die Person darf die App nicht öffnen, der Teil ist ausgeschlossen, es ist privat in einer App, deren Privates draußen bleibt, oder es gehört in einer sehr großen Liste nicht zu den neuesten. Den Rest schlagen dein Assistent und die Agenten in der App selbst nach. Scans und Bilder ohne Text werden nur über ihren Namen gefunden.
- Jemand aus dem Team sieht deinen Eintrag nicht: Er ist nicht mit dieser Person geteilt. Klicke auf **Ändern** und ergänze ihre Gruppe oder ihren Benutzernamen.
- Ein Agent weiß etwas nicht, das du geteilt hast: Es betrifft nicht die ganze Plattform oder die App seiner Aufgabe, ist nicht für alle oder die Admins, oder es stammt nicht von einem Admin. Bitte einen Admin, es im eigenen Namen für alle zu teilen, oder mach eine Notiz daraus (siehe [Lesen, was sich die Agenten merken](https://get.eigen-platform.com/docs/de/guide/memory.md)).
- Eine Aufgabe schreibt keine Notizen mehr und sucht nicht mehr im Web: Sie hat einen Eintrag gelesen, den nur ihre Person liest, und ist nun privat. Bitte genau darum („sieh im Web nach“, „merk dir das“), oder beginne für den Rest eine neue Aufgabe ohne ihn.

## Details

- Die Suche umfasst Titel und Text. Ein Titel zählt mehr als der Text, Großschreibung und Akzente spielen keine Rolle (`ubergabe` findet `Übergabe`). Zuerst kommt ein Eintrag mit dem Wort selbst oder einem, das damit beginnt, dann einer, in dem es in einem längeren steckt: ein Wort mit vier Buchstaben nur am Ende (`akte` findet `Personalakte`, nicht `Charakter`), ein kürzeres nur am Anfang. Ohne ein Modell, das die Texte liest, steht ein Eintrag mit nur einigen der Wörter als nächstliegender da, wenn keiner alle hat, und bei einer Frage. Je seltener ein Wort in deinen Einträgen ist, desto mehr zählt es, und Wörter wie „the“ oder „für“ zählen nicht. Mit Modell kommt danach ein Eintrag mit einer genannten Nummer, dann, was etwas Ähnliches meint, das nächste zuerst: höchstens drei, und mehr nur, wenn sie etwa so nah sind wie der erste. Bei einer Frage mit mehr als drei Wörtern kommt das Nächste zuerst, auch wenn ein anderer Text jedes Wort enthält, außer ein Titel hat sie alle. Bei zwei etwa gleich nahen kommt, was deine Firma geschrieben hat, vor dieser Anleitung. Eine Suche nur nach einer Nummer oder mit Anführungszeichen oder einem Minus (`backup -photos`) sucht nichts Ähnliches.
- Das eigene Modell der Plattform dafür ist `bekko-embedding-v1-a25m`, offen (MIT), einmal 137 MB zum Herunterladen, mehr als 100 Sprachen. Neues und Geändertes liest es innerhalb von etwa einer Minute. Über die API: `getKnowledgeSearch`, `setKnowledgeSearch` und `getSimilarContext` für das, was zu einem Eintrag gehören könnte. Von einem Anbieter nimmt die Plattform das günstigste Modell, das weiß, was deutsche und englische Texte gemeinsam haben. Das prüft sie mit eigenen Sätzen, nicht mit deinen. OpenAI, Mistral, Google, Cohere und OpenRouter haben solche Modelle, Anthropic nicht.
- Such „Anleitung Assistent“ oder „Anleitung wiederherstellen“ für einen Abschnitt der Anleitung. Ein offener Eintrag zeigt seinen Text, den Link, was dazugehört, wer ihn liest, wer ihn wann geteilt hat und bis wann er geprüft werden soll.
- Eine Verbindung sieht nur, wer beide Einträge liest. Einer, den du nicht lesen darfst, erscheint weder als Verbindung noch in einer Zahl.
- Die Plattform verbindet zwei Einträge, wenn eine App es sagt, wenn einer die Adresse des anderen enthält, dessen Nummer nennt (etwa `INV-2041`) oder eine Person oder Firma mit eigenem Eintrag, oder wenn beide zur selben Seite führen. Verbindungen folgen jeder Änderung und verschwinden mit ihrem Eintrag. Dein Assistent und die Agenten bekommen sie mit dem Eintrag und verbinden oder trennen, wenn du darum bittest.
- Der Raum zeichnet die neuesten 400 Einträge, die du lesen darfst. Die Suche findet alle, bis zu den neuesten 2.000. Dieselben Einträge landen immer an derselben Stelle.
- Grenzen: **Titel** bis 200 Zeichen; **Text** bis 20.000 Bytes, Markdown bleibt, wie es ist; **Link** eine Adresse mit `https://` oder `http://` bis 2048 Bytes. Ein Benutzername, den es nicht gibt, wird abgelehnt. Zu einer Gruppe gehören auch ihre Teams, zu einer Abteilung auch deren Teams.
- Eine Änderung nennt die Version, von der sie ausgeht, zwei Tabs können einander also nicht überschreiben. Der Eintrag gehört dem Konto, nicht dem Benutzernamen: Ein späteres Konto mit demselben Namen besitzt und liest nichts vom früheren. Einträge einer entfernten Person bleiben für alle lesbar, mit denen sie geteilt sind, und niemand ändert sie.
- Die Anleitung kommt mit jedem Update, und niemand ändert sie. Agenten lesen sie wie jeden Eintrag, der mit allen geteilt ist.
- Ein Eintrag, den jemand ohne Admin-Rechte mit allen geteilt hat, erreicht Agenten erst, wenn ein Admin ihn im eigenen Namen teilt. Der Text einer anderen Person erreicht nie einen Agenten: Er hat mehr Rechte als die meisten und ließe sich damit über deren Rechte hinaus lenken.
- Ein Agent liest nur für seine Person, solange ihr Konto aktiv ist, und eine weitergegebene Aufgabe behält dieselbe Sicht.
- Eine private Aufgabe schreibt keine Notiz, ruft kein Tool von außen auf, schreibt keinem Agenten von außen und sucht und liest nichts im Web (siehe [Agenten im Web suchen lassen](https://get.eigen-platform.com/docs/de/guide/web-access.md)), außer die Person, für die sie arbeitet, bittet genau darum. Nur diese Person antwortet ihr oder entscheidet, was sie vorschlägt.
- Ein Assistent liest mit den Rechten seiner Person, in deren eigenem Programm.
- Was in Paperless oder Documenso privat wird, verlässt die Suche innerhalb von etwa fünf Minuten, und ein Assistent, der in der App nachsieht, findet es ab diesem Moment nicht mehr. Notizen und Dateien dazu gehen mit.
- Eine App mit `needs.context: true` im Manifest schickt ihre eigenen Dokumente hierher (Dokumente, Tickets, Personen, Firmen), mit den Angaben, wer sie geschrieben hat und wer sie liest. Du liest sie wie jeden Eintrag, änderst sie aber in der App. Für BookStack, eine App, die du selbst mitbringen kannst, macht das die Plattform: Sie liest Bücher, Kapitel und Seiten mit einem eigenen Konto, das nichts ändern kann, aber keine Kommentare, Anhänge und Bilder. Die Einträge einer App verschwinden innerhalb einer Minute, nachdem sie entfernt oder herausgenommen wurde. Agenten lesen davon nur, was ein Admin oder die Person selbst geschrieben hat.
- Von einer aufgenommenen App liest die Plattform die Datenbank (PostgreSQL, MariaDB, MySQL oder SQLite), die Dateien (Text, Office, OpenDocument, PDF, Kalender, Kontakte, Mails) und den Bucket, egal, welche App es ist. Die Suche findet die neuesten 3.000 jeder Liste und 5.000 Dateien jedes Volumes, `queryAppData` erreicht alle. Das braucht etwa 20 MB Arbeitsspeicher je App. Persönliche Apps, Kopien und eine von mehreren Apps geteilte Datenbank bleiben draußen. Über die API: `updateApp` mit `{"knowledge": {"read": true}}`, `describeAppData`, `queryAppData`.
