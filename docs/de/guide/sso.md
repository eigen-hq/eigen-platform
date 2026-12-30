> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Mit dem Firmenkonto bei anderen Diensten anmelden

Lass Personen sich bei einem Dienst außerhalb der Plattform, etwa einem CRM oder einem Chat, mit ihrem Firmenkonto anmelden.

Ein Dienst außerhalb der Plattform, etwa ein CRM oder ein Chat, kann dasselbe Konto nutzen wie alles hier. Das heißt Single Sign-on. Wer hier gesperrt oder entfernt wird, verliert auch dort den Zugriff.

Bevor du anfängst: Du brauchst die Rolle Admin und in einem zweiten Fenster die Einstellungen des Dienstes für Single Sign-on (OIDC). Dort findest du seine Rückkehradresse, und dort trägst du die Werte der Plattform ein.

## Einen Dienst hinzufügen

1. Öffne Zugriff, `https://console.cloud.example.com/access`, klicke auf **Andere Dienste** und dann auf **Erstellen**.
2. Gib unter **Name, den alle kennen** einen ein, etwa CRM. So steht der Dienst in der Liste. Der **Kurzname** ergibt sich daraus. Unter **Technisches** kannst du einen eigenen festlegen.
3. Trage unter **Wohin er nach der Anmeldung zurückschickt** die Rückkehradresse ein, die der Dienst in seinen Einstellungen nennt. Mehrere stehen untereinander, eine pro Zeile.
4. Tippe unter **Wer sich dort anmelden darf** auf **Alle** oder auf die Gruppen.
5. Klicke auf **Hinzufügen**.
6. Kopiere **Aussteller (Issuer)**, **Client-ID** und **Client-Secret** in die Einstellungen des Dienstes.

Ergebnis: Die Personen, die du ausgewählt hast, melden sich beim Dienst mit ihrem Firmenkonto an.

Hinweis: Die Console zeigt das Secret nur einmal. Brauchst du ein neues, entferne den Dienst und füge ihn wieder hinzu.

## Einen Dienst ändern oder entfernen

- Klicke auf einen Dienst, um Namen, Adressen und die Personen zu ändern, die sich anmelden dürfen. Client-ID und Secret bleiben. Eine Änderung beendet die Tokens, die der Dienst bisher hatte: Wer nicht mehr darf, bleibt draußen, alle anderen werden unbemerkt neu angemeldet.
- **Entfernen** im selben Blatt fragt noch einmal nach, mit **Endgültig entfernen**. Danach meldet sich dort niemand mehr mit dem Firmenkonto an.

## Gut zu wissen

- Nimmst du eine Person aus einer Gruppe oder ein Team aus seiner Abteilung, enden auch ihre Tokens bei den Diensten, die diese Gruppe zulassen.
- Konten für den Support von außen öffnen diese Dienste nie ([Support von außen Zugriff geben](https://get.eigen-platform.com/docs/de/guide/support.md)).
- Auditoren lesen die Liste. Dein Assistent und die Agenten ändern sie, wenn du darum bittest. Das Secret eines neuen Dienstes bekommst nur du, über einen Link.

## Wenn es nicht klappt

- **Hinzufügen** bleibt grau, solange nichts ausgewählt ist: Tippe auf **Alle** oder mindestens eine Gruppe, damit niemand aus Versehen hineinkommt.
- Der Name wird abgelehnt: Er ist vergeben oder verstößt gegen die Regeln unter Details.
- Eine Rückkehradresse wird abgelehnt: Sie muss mit `https` anfangen und darf keine Platzhalter enthalten.
- Beim Dienst steht „Niemand, die Gruppen gibt es nicht mehr“: Die Gruppen, die er nannte, sind weg, also darf sich niemand anmelden. Klicke darauf und wähle andere.
- Der Dienst weist eine Person aus der richtigen Gruppe ab: Sie muss sich dort neu anmelden. Prüfe unter **Andere Dienste** seine Gruppen.

## Details

- Ein Kurzname hat bis zu 40 Zeichen: Kleinbuchstaben, Ziffern und Bindestriche, am Anfang ein Buchstabe. Die Client-ID wird `cell-sso-<name>`.
- Rückkehradressen: 1 bis 20, mit `https`, eine pro Zeile, keine Platzhalter.
- Skripte nutzen `listSSOClients`, `createSSOClient`, `updateSSOClient` und `removeSSOClient`.
