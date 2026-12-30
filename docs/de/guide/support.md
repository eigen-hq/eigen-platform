> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Support von außen Zugriff geben

Lass die Person, die deine Firma von außen betreut, für ein paar Stunden auf die Plattform sehen oder eine App reparieren, ohne ihr dauerhaft ein Passwort zu geben.

Gehört die Person, die dir hilft, nicht zur Firma, etwa ein IT-Dienstleister oder der Hersteller der Plattform, gib ihr ein Support-Konto statt eines Admin-Kontos. Es bleibt gesperrt, bis du es öffnest: mit einem Grund, einer Stufe und einer Dauer. Danach sperrt es sich von selbst wieder.

Bevor du anfängst: Du brauchst die Rolle Admin. Hinzufügen kannst du die Person unter Team, hineinlassen in den Einstellungen, `https://console.cloud.example.com/me`: Klicke dort unter **Wenn ich nicht weiterkomme** auf **Jemanden von außen einladen**.

## Eine Person für den Support einmal einrichten

1. Füge sie unter Team mit ihrer Mailadresse hinzu, in der Gruppe `cell-support` und in keiner Rollengruppe ([Eine Person hinzufügen](https://get.eigen-platform.com/docs/de/guide/people.md)).

Innerhalb einer halben Minute ist das Konto gesperrt und steht unter **Hilfe von außen**.

Hinweis: Betreibt eine Firma deine Plattform für dich, ist ihr Support-Konto vielleicht vom ersten Tag an da, genauso gesperrt. Hinein kommt es nur, wenn du auf **Zugriff erlauben** klickst. Willst du es nicht, entferne diese Person unter Team. Sie kommt nicht zurück.

## Zugriff geben

1. Klicke in den Einstellungen auf **Jemanden von außen einladen** und dann unter **Hilfe von außen** in der Zeile der Person auf **Zugriff erlauben**.
2. Schreib unter **Was soll sich der Support ansehen?** den Grund auf. Er ist Pflicht und bleibt gespeichert.
3. Wähle unter **Was erlaubt ist** zwischen **Nur ansehen** und **Ansehen und reparieren**.
4. Wähle unter **Wie lange** 1 Stunde, 4 Stunden, 8 Stunden, 1 Tag oder 3 Tage.
5. Klicke auf **Zugriff erlauben**.

Ergebnis: Die Seite sagt, bis wann die Person Zugang hat und dass das Konto danach von selbst wieder gesperrt ist. Verschickt die Plattform Mails und ist eine Adresse da, bekommt die Person eine Einladung, die bis zum Ende des Zugriffs gilt. Damit wählt sie ein Passwort und meldet sich an.

Hinweis: Sagt die Seite, dass keine Einladung rausging (kein Mailversand oder keine Adresse), öffne die Person unter Team, lade sie noch einmal ein und gib ihr das Einmalpasswort.

## Was die Person tun kann

- **Nur ansehen**: Sie sieht, was die Rolle Betrachter sieht (Apps, Änderungen, Backups, Server), dazu Container, Logs, Ereignisse und Verbrauch jeder App.
- **Ansehen und reparieren**: Sie kann Apps außerdem neu starten, sichern und wiederherstellen. Mehr kann sie nicht ändern.
- In beiden Fällen meldet sie sich nur bei der Console und der API an, bei keiner App und keinem Dienst von außen. Personen, Gruppen, Rollen, Regeln für die Anmeldung, Einstellungen, Agenten, Tokens, Mail und Modelle ändert sie nie, und sie liest weder Aktivitätsprotokoll noch Wissen noch, was Personen miteinander teilen.

## Den Zugriff ändern oder beenden

In der Zeile der Person ersetzt **Ändern** den Zugriff durch einen mit neuem Grund, neuer Stufe oder neuer Dauer. **Jetzt beenden** sperrt das Konto und meldet es sofort ab.

## Gut zu wissen

- Jeder ihrer Aufrufe steht im Aktivitätsprotokoll, auch wenn sie nur liest ([Das Aktivitätsprotokoll lesen](https://get.eigen-platform.com/docs/de/guide/audit.md)).
- Kommt ein Agent bei einem Problem nicht weiter, schlägt er vielleicht vor, den Support hineinzulassen. Der Vorschlag wartet in seiner Aufgabe auf deine Genehmigung, und die tut dasselbe wie **Zugriff erlauben**. Von selbst öffnen Agenten den Zugriff nie.
- Niemand kann sich selbst hineinlassen. **Entsperren** unter Team öffnet ein Support-Konto nicht, das geht nur auf diesem Weg.

## Wenn es nicht klappt

- Die Anmeldung begrenzt den Support noch nicht auf die Console (503): Die Plattform richtet das nach einem Start gerade ein. Warte eine Minute und versuch es noch einmal.
- Das Konto ist kein Support-Konto: Füge es der Gruppe `cell-support` hinzu und prüfe, dass es in keiner Rollengruppe ist.
- Die Person ist entfernt: Öffne sie unter Team, klicke auf **Jetzt löschen** und füge sie neu hinzu.
- Du willst dich selbst hineinlassen: Das muss ein anderer Admin tun.
- Der Grund wird abgelehnt: Schreib auf, was sich der Support ansehen soll.

## Details

- Die API nimmt 1 Minute bis 72 Stunden, die Console schlägt 4 Stunden vor.
- Entsperrt jemand ein Support-Konto, sperrt es die Plattform beim nächsten Durchgang wieder. Wer in `cell-support` und zugleich in einer Rollengruppe ist, behält die Rolle, gilt nicht als Support-Konto und steht nicht auf der Liste.
- In der Zeile steht, bis wann die Person nachsieht oder repariert, warum, und wer es erlaubt hat.
- Im Aktivitätsprotokoll tragen ihre Zeilen den Vermerk „support (look until <time>, let in by <name>)“. Auch der Zugriff und sein Ende stehen dort: wer ihn gegeben hat, Stufe, Grund und Endzeit.
- Ohne laufenden Zugriff wird dem Konto jeder Aufruf verweigert, außer der Frage, wer es ist.
- Nennt der Vorschlag eines Agenten kein Konto, passt er nur, wenn es genau ein Support-Konto gibt.
- Auditoren lesen die Liste der Support-Konten.
