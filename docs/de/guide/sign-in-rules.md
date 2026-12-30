> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Regeln für die Anmeldung festlegen

Entscheide, ob alle einen Code vom Handy brauchen und wie lang Passwörter sein müssen, und sieh, wer die Regeln noch nicht erfüllt.

Zwei Regeln gelten für jede Anmeldung: ob ein Code vom Handy Pflicht ist (zweiter Faktor) und wie lang ein Passwort sein muss. Wer sie noch nicht erfüllt, bei dem steht es im Organigramm. Was ein zweiter Faktor ist: [Wie die Anmeldung funktioniert](https://get.eigen-platform.com/docs/de/guide/sign-in.md).

Bevor du anfängst: Du brauchst die Rolle Admin. Auditoren können die Regeln und die Liste lesen.

## Die Regeln ändern

1. Öffne Zugriff, `https://console.cloud.example.com/access`, und klicke auf **Anmeldung**.
2. Wechsle unter **Zwei-Faktor-Anmeldung** zwischen **Pflicht** und **Empfohlen**. Ab Werk ist sie Pflicht. Die Wahl gilt sofort.
3. Stelle unter **Passwort**, wo ein Punkt für jedes Zeichen steht, mit Minus und Plus die Länge neuer Passwörter ein, von 8 bis 128 Zeichen. Ab Werk sind es 12. Klicke auf **Speichern**.

Ergebnis: Der Abschnitt bestätigt, was sich geändert hat.

## Die Regeln zurückstellen

Ändern sich die Regeln außerhalb der Plattform, direkt in der Verwaltung des Identitätsdienstes oder durch ein Skript, bekommen die Admins eine Mail: seit wann und durch wen.

1. Öffne Zugriff, `https://console.cloud.example.com/access`. Der Link in der Mail führt dorthin.
2. Klicke auf **Wieder einschalten**, oder auf **Zurückstellen**, wenn es um die Länge der Passwörter geht. **Rückgängig** nimmt das zurück.

War die Änderung gewollt: Klicke auf **Anmeldung**, dann auf **So lassen**.

## Was die Regeln bewirken

- **Pflicht**: Wer noch kein Handy verbunden hat, tut es bei der nächsten Anmeldung, bevor es weitergeht. Bis dahin könnte jemand mit dem Passwort statt der Person ein Handy verbinden. Bitte sie also, sich bald anzumelden. Wer noch keins hat, steht dort mit Gesicht.
- **Empfohlen**: Jede Person entscheidet selbst über den Code. Wer ein Handy verbunden hat, nutzt es weiter, und die Kacheln auf der Seite Team zeigen, wer sich nur mit Passwort anmeldet.
- Die Länge gilt für jedes neue Passwort: bei Einladungen, ersten Passwörtern und Änderungen. Bestehende Passwörter bleiben. Ein Passwort darf nicht gleich dem Anmeldenamen sein.

## Sehen, wer auffällt

Auf der Seite Team, `https://console.cloud.example.com/team`, zeigen die Kacheln im Organigramm aus den Daten der Plattform:

- wer sich nur mit Passwort anmeldet oder das verlangte Handy noch nicht verbunden hat.
- Konten, mit denen sich 90 Tage lang niemand angemeldet hat. Sperre oder entferne die, die niemand braucht ([Eine Person entfernen oder wiederherstellen](https://get.eigen-platform.com/docs/de/guide/remove-person.md)).
- wer sich noch nie angemeldet hat und wer gesperrt ist.

Jedes Gesicht öffnet die Person, und was meistens hilft, steht gleich darunter. Wie viele Konten alles ändern können, also die Admins, zeigt die oberste Stufe von **Rollen in der Console** unter Zugriff. Halte sie klein.

## Gut zu wissen

- Die Regeln gelten für Personen. Das Konto eines Skripts meldet sich mit einem App-Passwort und ohne Code an, Agenten und Apps mit eigenen Tokens.
- Wie lange eine Anmeldung gilt, gehört nicht zu diesen Regeln, siehe [Wie die Anmeldung funktioniert](https://get.eigen-platform.com/docs/de/guide/sign-in.md).

## Wenn es nicht klappt

- Ein neues Passwort wird abgelehnt: Es ist kürzer, als die Plattform verlangt, oder gleich dem Anmeldenamen.
- Die Knöpfe fehlen: Nur Admins ändern die Regeln.

## Details

- Ein nie genutztes Konto zählt ab dem Tag, an dem es hinzugefügt wurde. Gesperrte Konten und Konten für Skripte stehen nicht auf der Liste.
- Skripte lesen die Regeln mit `getLoginPolicy` und setzen sie mit `setLoginPolicy`, das beide Einstellungen braucht. `changed` in der Antwort sagt, seit wann sie von dem abweichen, was hier eingestellt wurde, durch wen, und wie sie vorher waren.
- Die Plattform vergleicht einmal in der Minute. Von selbst stellt sie nichts zurück.
