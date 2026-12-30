> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Über Anfragen aus dem Team entscheiden

Das Team fragt nach einer App, nach Zugriff auf eine oder will die eigene teilen. Du sagst ja, nein oder fragst zurück. Ein Ja führt bis zur laufenden App.

Dein Team fragt nach Software, wo es arbeitet: in einem Tool der Firma, das es anbietet, oder über den eigenen KI-Assistenten ([Deinen eigenen Assistenten verbinden](https://get.eigen-platform.com/docs/de/guide/assistant.md)). Jede Anfrage kommt als eine Frage zu dir, auf der Seite Start, oben unter Änderungen, `https://console.cloud.example.com/changes`, und oben unter Team. Fragen mehrere nach demselben, ist es eine Anfrage.

Bevor du anfängst: Über Anfragen entscheiden nur Admins.

## Ja sagen

1. Öffne Team. Unter **Wartet auf dich** zeigt eine Anfrage, wer fragt, welche App es sein soll und mit welchen Worten. Die App steht dort, wie man sie nennt, mit dem Produkt daneben, etwa Passwörter (Vaultwarden). Das Ja dort lässt alle hinein, für die gefragt wurde.
2. Für das ganze Bild klicke auf die Gesichter und die App (unter Änderungen auf **Ansehen**): was mit der App kommt, was die Leute geschrieben haben, was das schon kann, wie viel vom freien Platz sie braucht und wer hineinkommt. Klicke auf die Zugänge, die du willst, das Bild folgt. Nur wer gefragt hat, kommt hinein, außer es wurde für mehr gefragt.
3. Klicke auf das Ja: **Installieren**, **Zugriff geben**, **Teilen** oder **Einrichten**.

Ergebnis: Die Plattform installiert oder öffnet die App und lässt sie hinein. Du wirst nicht noch einmal gefragt, außer die App will mehr, als die Anfrage zeigte. Wer gefragt hat, sieht dort jeden Schritt und die Adresse, sobald sie bereit ist.

## Zurückfragen oder nein sagen

- **Zurückfragen**, in der Anfrage neben den Worten einer Person: Schreib deine Frage. Die Anfrage wartet auf die Antwort, und du kannst trotzdem schon entscheiden.
- **Nein**: Schreib, warum, und klicke auf **Ablehnen**. Die Leute lesen es, wie du es geschrieben hast, und wie sie noch einmal fragen können.
- **Darauf hinweisen**: erscheint, wenn sie eine App, die das schon kann, bereits öffnen dürfen. Es schreibt die Frage für dich.

## Etwas anderes geben

In der Anfrage:

- **Stattdessen diese** öffnet ihnen eine App, die schon läuft.
- Neben der App, die es würde, stehen andere aus dem Katalog für dieselbe Aufgabe. Klicke auf eine, um zu sehen, was mit ihr kommt.
- Von außerhalb des Katalogs: Klicke auf **Etwas anderes**, füge einen Link zu einem Git-Repository oder ein Image ein und klicke auf **Das nehmen**. Dann nennt die Anfrage das Repository oder Image und die Version. Ihr Name ist nur, was jemand aus dem Team getippt hat. Die Plattform liest es nach deinem Ja. Will es mehr als eigene Daten und das Internet, wartet die Installation unter Änderungen auf dich.

## Sehen, was aus einer Anfrage wurde

**Anfragen** unter Änderungen und **Anfragen aus dem Team** unter Team listen auf, was das Team wollte, jeweils mit dem Stand. Öffne eine für ihren Weg von der Frage bis zur fertigen App, wer warum entschieden hat, und den Weg zur App oder zur Installation.

## Wenn es nicht klappt

- „Der letzte Versuch hat nicht geklappt“: Die Installation ist gescheitert, und die Anfrage kam mit dem Grund zu dir zurück. Öffne die App unter Apps, oder frag Ops, was los ist, und entscheide dann noch einmal.
- „Wähle aus, welche App es wird“: Gewünscht war etwas, das der Katalog nicht hat. Klicke auf eine der gezeigten Apps, füge ein, woher sie kommt, oder frag zurück, wofür sie gebraucht wird.
- „Diese Anfrage hat sich geändert, seit du sie angesehen hast“: Jemand kam dazu, oder der Plan ist weiter. Lies sie noch einmal und entscheide.
- Es ist kein Platz: Füge einen Server hinzu, oder entferne eine App, die niemand braucht ([Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md)).
- Es bleibt bei **Wird eingerichtet**: Die Installation wartet auf etwas, das nur du weißt, etwa einen Schlüssel, oder auf deine Genehmigung, weil sie mehr will. **Zur Einrichtung** in der Anfrage führt dorthin, jeder Schritt mit seinen Prüfungen.

## Details

- Den Plan bestimmen Regeln: aus dem Katalog, dem Manifest der App und dem freien Arbeits- und Speicherplatz. Nur wenn keine Regel weiß, was jemand meint, sucht Ops danach, höchstens zehn Minuten. Seine Worte stehen unter **Was Ops gefunden hat**. Für eine Anfrage schlägt Ops nur nach: Was jemand aus dem Team schreibt, kann es nicht dazu bringen, etwas zu ändern.
- Bei **Nur** denen, die gefragt haben, kommt jede Person einzeln hinein: Die Seite der App nennt sie unter **Personen**. Lass dort mit **Zugriff ändern** andere hinein ([Festlegen, wer eine App öffnen darf](https://get.eigen-platform.com/docs/de/guide/access.md)).
- Hat eine frühere App mit demselben Namen Daten hinterlassen, sagt es die Anfrage. Die neue App übernimmt sie.
- Das Team fragt mit `findSoftware` und `createMyRequest` über den eigenen Assistenten: „Ich brauche etwas, um unsere Messe zu planen“. Zuerst sieht man, was man schon öffnen kann. Eine Person hat höchstens fünf offene Anfragen und schickt höchstens 20 am Tag.
- Eine Anfrage von jemandem, dessen Konto gesperrt oder weg ist, schließt sich von selbst. Was ein Ja eingerichtet hat, bleibt.
- Eine geschlossene Anfrage wird nach einem Jahr gelöscht.
- Wer gefragt hat, aber nicht unter denen ist, die du hineinlässt, liest, dass die App läuft, aber nicht für sie oder ihn offen ist, und kann nach Zugriff fragen.
- Dein Assistent entscheidet über eine Anfrage für dich, wenn du es ihm sagst. Ein Agent tut das nur auf deine Worte, nie auf das hin, was die fragende Person geschrieben hat.
- Wer ein Tool baut, in dem das Team fragt, liest `docs/requests.md` im Repository der Plattform.
