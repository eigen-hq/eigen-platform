> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Das Aktivitätsprotokoll lesen

Sieh, wer wann was auf der Plattform geändert hat, finde, was nicht geklappt oder die Sicherheit berührt hat, und exportiere es.

Das Aktivitätsprotokoll beantwortet: Wer war das, und wann? Es hält jede Änderung auf der Plattform fest, durch Personen, Skripte, Agenten und die Plattform selbst. In der Console kann es niemand bearbeiten.

Bevor du anfängst: Du brauchst die Rolle Admin oder Auditor. Sonst sieht niemand das Protokoll.

## Finden, was passiert ist

1. Öffne das Aktivitätsprotokoll, `https://console.cloud.example.com/audit`. In der Leiste ist es ein Reiter von **Schutz und Updates**, als **Aktivitätsprotokoll**.
2. Der Satz oben sagt, ob in dem Zeitraum alles geklappt hat, wie viele Aktionen die Sicherheit berührten und was währenddessen ausfiel. Unter **Wer was getan hat** hat jede Person und jeder Agent eine Zeile und jeder Tag eine Spalte, heute rechts: Die Zahl im Feld sagt, wie viele Aktionen es waren. Eine orange Linie darunter ist der Teil, der nicht geklappt hat.
3. Schreib oben deine Frage, etwa „Was hat Jonas letzte Woche geändert?“, und klicke auf **Suchen**. Verstanden werden Namen, Apps, Zeiten (heute, gestern, letzte Woche, dieser Monat, ein Wochentag, die letzten 10 Tage), was getan wurde (neu gestartet, aktualisiert, entfernt), was ausfiel („War Nextcloud letzte Nacht weg?“) sowie **Fehlgeschlagen** oder **Sicherheit**. Die Frage bleibt in deinem Browser.
4. Oder tippe: Ein Gesicht zeigt eine Person oder einen Agenten, sein Feld eines Tages den Tag, ein Tag alle, die etwas getan haben, und unter **Betrifft** das Logo einer App, was mit ihr geschah. **Alle**, **Personen**, **Agenten**, **Die Plattform**, **Server**, **Fehlgeschlagen** (auch zurückgerollt), **Vorfälle** (was ausfiel oder in Gefahr war) und **Sicherheit** wählen eine Art. Was du gewählt hast, steht über der Liste. Klicke darauf, um es wegzunehmen, oder auf **Alles zeigen**.
5. Wähle neben **Wer was getan hat** den Zeitraum: 7, 30 oder 90 Tage. Um darin weiter zurückzulesen, klicke auf **Ältere zeigen**.

Ergebnis: die Tage, der neueste zuerst, in Sätzen erzählt: wer was getan hat, rechts die Uhrzeit. Mehrmals dasselbe ist ein Eintrag, ein Klick zeigt jedes einzelne. Was nicht geklappt hat, ist orange und sagt es. Was noch auf eine Genehmigung wartet, gerade läuft oder die Sicherheit berührte, sagt es auch. Sobald jemand entschieden hat, steht dort, wie es ausging.

Klicke auf einen Eintrag, um ihn zu öffnen: wer es wann tat, die Einzelheiten, worum es ging (jedes führt zu seiner Seite, eine Änderung hat ihren Plan und ihren Weg zurück), die Aufgabe des Agenten mit seinen Gründen und wie es ausging. Bei einer Aktion an einer App oder einem Server klickt ein Admin auf **Auswirkungen auf** die App und sieht ihre Kennzahlen davor und danach und was um diese Zeit sonst mit ihr geschah. **Herausfinden, warum** gibt eine fehlgeschlagene Aktion an den Agenten.

## Rückgängig machen, was getan wurde

Für alles, was jemand mit Personen, Gruppen und dem Zugriff auf Apps getan hat: ein neues Konto oder eine neue Gruppe, wer dazukam oder ging, oder eine ganze Aufgabe, die ein Agent in einem Zug erledigt hat.

1. Öffne den Eintrag. **Was gemacht wurde** zählt alles auf. Hat ein Agent für eine Antwort mehrere Schritte gemacht, stehen sie zusammen, als **Alles, was in einem Zug geschah**, egal welchen davon du öffnest.
2. Klicke auf **Rückgängig**. Dafür musst du Admin sein.

Ergebnis: Alles ist wieder wie vorher, und die Liste ist durchgestrichen. Was sich so nicht zurückholen lässt, etwa ein Befehl, der in einer App lief, wird vorher und nachher genannt. Das Rückgängigmachen ist ein eigener Eintrag, mit deinem Namen.

Arbeitet inzwischen jemand damit, ändert die Plattform nichts und sagt, was im Weg steht: ein Konto, mit dem sich schon jemand angemeldet hat oder das ein Postfach hat, eine Gruppe, in die andere gekommen sind oder die noch etwas öffnet, oder eine Einstellung, die seitdem jemand geändert hat. Tu dann, was sie empfiehlt, etwa die Person unter Team entfernen.

Ein Update, eine Wiederherstellung oder eine andere Änderung an einer App machst du auf deren eigener Seite rückgängig ([Entscheiden, was auf dich wartet](https://get.eigen-platform.com/docs/de/guide/changes.md)).

## Gut zu wissen

**Die Plattform** steht für alles, was sie von selbst getan hat: was eine genehmigte Änderung, ein Backup oder ein Aufräumen braucht.

Sie schreibt auch auf, was ausfiel, jedes einmal: einen Ausfall, ein Anzeichen für einen Angriff oder ein Problem. Solange es anhält, steht **noch nicht vorbei** daneben. Klicke darauf, um zu lesen, was es war, wie lange es dauerte und **Was der Agent gefunden und getan hat**. Melden muss dafür niemand etwas.

## Exportieren

Klicke auf **Als Tabelle exportieren**. Das lädt den Zeitraum mit deinen Filtern als CSV-Datei herunter, `audit-<from>-to-<today>.csv`. Bewahre sie für deine Unterlagen auf. Für eine Prüfung gibt es alles zusammen (Änderungen, Zugriffe, Backups, Vorfälle und Updates in einer Datei) unter Nachweise ([Nachweise für eine Prüfung bereitstellen](https://get.eigen-platform.com/docs/de/guide/evidence.md)).

## Auf ein Sicherheitsereignis reagieren

Eine Aktion mit dem Zeichen **Sicherheit** betrifft, wer hineinkommt, etwa ein neuer Admin, ein zurückgesetzter zweiter Faktor oder Regeln zur Anmeldung, die jemand außerhalb der Plattform geändert hat. Die Plattform schickt sie auch per Mail an die anderen Admins und an die betroffene Person. Siehst du eine, die du nicht erwartet hast:

1. Lies, wer es war, und die Einzelheiten.
2. Sperre das Konto oder melde es überall ab ([Eine Person entfernen oder wiederherstellen](https://get.eigen-platform.com/docs/de/guide/remove-person.md)).
3. Ist die Person Admin, nimm ihr die Rolle ([Wer was darf](https://get.eigen-platform.com/docs/de/guide/roles.md)).
4. Prüfe, was sie sonst getan hat.

## Wenn es nicht klappt

- Das Protokoll ist nicht verfügbar (503): Diese Plattform hat keine eigene Datenbank dafür.
- Eine Aktion lässt sich nicht aufzeichnen (503): Die Datenbank antwortet nicht. Bis sie es tut, werden Änderungen abgelehnt, denn ohne Eintrag ändert sich nichts.
- Eine Aktion brach ab, weil die Plattform mittendrin neu startete: Sie hat angehalten oder sich aktualisiert, und niemand weiß, wie weit die Aktion kam. Sieh dir an, worum es ging, bevor du sie wiederholst.
- Eine Zeile fehlt, die du erwartest: Lesen wird nicht aufgezeichnet. Oder prüfe Zeitraum und Filter.

## Details

- Aufgezeichnet wird jeder Aufruf, der etwas ändert, durch eine Person in der Console, das Konto eines Skripts, einen Agenten oder einen Assistenten. Eine Änderung, die sich nicht aufzeichnen lässt, läuft nicht. Dazu Aufrufe, die die Plattform einem bekannten Konto verweigert (zu niedrige Rolle, ein Agent außerhalb seiner Aufgabe), als fehlgeschlagen und mit Grund, bei Wiederholung einmal pro Minute. Was der Operator ausgeführt hat: genehmigte Änderungen und ihre Rollbacks, geplante und manuelle Backups und jeder wöchentliche Wiederherstellungstest. Server, die dazukommen oder gehen (der Filter **Server**). Das Löschen einer entfernten Person nach 20 Tagen und das Ende eines Zugriffs für den Support. Die Mails, die Admins gewarnt haben. Was ausfiel, sobald die Plattform sicher ist oder handelt: eine App, die nicht mehr läuft, ein Teil der Plattform, der seine Prüfungen nicht besteht, eine Warnung an einen Agenten oder an Personen, Funde des Sensors und des Scanners für Schadsoftware. Nicht: eine persönliche App, die nicht läuft, eine Kopie, eine pausierte App oder ein geplanter Neustart. Änderungen in der Verwaltung des Identitätsdienstes, die betreffen, wer was darf.
- Nicht aufgezeichnet wird Lesen (außer bei Support-Konten), Aufrufe ohne gültiges Token, die eigene Buchführung eines Agenten in seiner Aufgabe und was Personen tippen: Passwörter und Schlüssel stehen dort nie.
- Wie lange es bleibt: dieses Jahr und die drei davor, ebenso die Änderungen mit Plan und Prüfungen. Ein Gespräch mit den Agenten wird ein Jahr nach dem letzten Wort gelöscht ([Welche Daten über Personen gespeichert sind und wie lange](https://get.eigen-platform.com/docs/de/guide/data-protection.md)).
- Ein Aufruf durch den eigenen Assistenten einer Person sagt in den Einzelheiten „via assistant“. Aufrufe des Supports sagen „support (...)“, mit der Stufe und wer es erlaubt hat. Öffne eine Zeile für die genaue Zeit.
- **Ältere zeigen** liest je 200 Zeilen. Die CSV hat die Spalten id, started, ended, actor kind, actor, action, targets, task, outcome, detail.
- Das Zeichen **Sicherheit** gibt es nur für Aktionen, die geklappt haben: ein zurückgesetzter zweiter Faktor, ein neuer Admin oder geänderte Mitglieder der Admin-Gruppe. In der Verwaltung des Identitätsdienstes: Rechte zu seiner Verwaltung gegeben oder entzogen, Zugangsdaten entfernt, ein Passwort gesetzt oder als jemand anderes angemeldet. Außerdem: jemand wurde mit dem Schlüssel der Plattform zum Admin gemacht, oder die Regeln zur Anmeldung wurden außerhalb der Plattform geändert ([Regeln für die Anmeldung festlegen](https://get.eigen-platform.com/docs/de/guide/sign-in-rules.md)). Und wenn die Aufzeichnung des Identitätsdienstes aus war und wieder eingeschaltet wurde.
- Jedes Sicherheitsereignis geht einmal, innerhalb einer Stunde, per Mail an die aktiven Admins mit Mailadresse und an die Warnkanäle ([Warnungen per Mail oder Chat bekommen](https://get.eigen-platform.com/docs/de/guide/warnings.md)). Die Mail nennt mit Namen, wer es wann tat, was und bei wem. Hat ein Agent einen Admin hinzugefügt, steht das im Betreff. Wer es selbst war, bekommt keine, ein neuer Admin auch nicht. Wessen zweiter Faktor zurückgesetzt, wessen Passwort gesetzt wurde oder wer kein Admin mehr ist, liest es in der Du-Form und mit der Person, die man fragen kann, auch ohne Admin zu sein. Die Mail ist selbst eine Zeile, die sagt, an wen sie ging. Ist der Mailserver oder ein Kanal gerade nicht da, kommt die Nachricht später, und die Zeile sagt es. Gibt es beides nicht, versucht es die Plattform, bis das Ereignis eine Stunde alt ist.
- Die API dahinter ist `listActions`. Mit `since`, `until`, `before` und `limit` (1 bis 1000) blätterst du darin, und `task` zeigt, was eine Aufgabe eines Agenten getan hat. `undoAction` macht einen Eintrag rückgängig, dessen `undo` auf `open` steht, und mit ihm jeden anderen mit gleichem `task` und `run`. Ein rückgängig gemachter sagt es und durch welchen Eintrag. Ein neues Konto, das niemand genutzt hat, wird sofort endgültig gelöscht, sein Anmeldename ist also wieder frei. Der Assistent eines Admins oder Auditors liest es für die Person, ein Agent, den sie fragt, auch.
