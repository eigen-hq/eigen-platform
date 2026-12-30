> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Eine App mit eigenen Änderungen betreiben

Ändere in deiner eigenen Kopie des Quellcodes, was eine Open-Source-App kann, betreibe diese Kopie, und behalte deine Änderungen, wenn das Projekt eine neue Version herausbringt.

Manchmal kann eine App etwas nicht, das deine Firma braucht, etwa eine Abteilung bei jeder Aufgabe. Bei Open-Source-Apps kannst du das ändern: Du hast deine eigene Kopie des Quellcodes mit deiner Änderung, und die Plattform betreibt sie. Bringt das Projekt eine neue Version heraus, überträgt die Plattform deine Änderungen darauf und sagt, ob sie noch passen.

Bevor du anfängst: Für eine Einstellung, ein Logo oder ein Plugin brauchst du keine Kopie. Sieh zuerst in den Einstellungen der App nach, oder frag Ops auf ihrer Seite. Um eine Kopie muss sich jemand kümmern: eine Entwicklerin oder jemand mit einem Coding-Tool.

## Eine App auf deine Kopie umstellen

1. Klicke auf der Seite der App unter **Version** auf **Versionen** und dann neben **Ändern, was sie kann** auf **Starten**.
2. Öffne das genannte Projekt und mach beim Git-Anbieter deiner Wahl eine Kopie davon, einen Fork. Lass die Änderung dort machen.
3. Füge unter **Link eintragen** den Link der Kopie ein. Ist sie privat, fragt die Plattform gleich dort nach Lesezugriff: ein Token oder ein Schlüssel, den sie für dieses eine Repository erstellt.
4. Klicke auf **Geänderte Kopie starten**.

Ergebnis: Die Plattform baut deine Kopie, probiert sie an einer verborgenen Kopie der App mit deren letztem Backup aus und fragt dich, bevor sie etwas ersetzt. Daten, Einstellungen und Adresse bleiben.

Für eine App, die noch nicht läuft, nimm **Eigene App** mit dem Link der Kopie ([Eine eigene App installieren](https://get.eigen-platform.com/docs/de/guide/own-apps.md)).

## Wenn das Projekt eine neue Version herausbringt

Die Seite der App zeigt es unter **Deine Änderungen**: Die neue Version des Projekts und deine Kopie laufen zusammen und dann an drei Stationen vorbei, **Zusammenführen**, **Bauen** und **Ausprobieren**. Die Zeile darüber sagt, wie es ausging:

- **Sie passen zur neuesten Version**: Die Plattform hat beides zusammengeführt, gebaut und ausprobiert. Das Update wartet auf deine Genehmigung oder kommt von selbst, wie du es für neue Builds festgelegt hast ([Apps aktuell halten](https://get.eigen-platform.com/docs/de/guide/updates.md)).
- **Sie passen nicht zur neuesten Version**, lassen sich nicht bauen oder laufen damit nicht: Es hat sich nichts geändert, die App läuft weiter wie bisher. Die Person, die sich um die Änderungen kümmert, bekommt eine Mail.

## Lösen, was nicht passt

1. Klicke auf der Seite der App unter **Deine Änderungen** auf **Aufgabe kopieren** und gib sie deinem Coding-Tool. Darin steht, was sich widerspricht, in welchen Dateien und Zeilen, wofür deine Änderungen da sind und wann es gelöst ist. Oder bitte deinen eigenen Assistenten: Er liest dieselbe Aufgabe ([Deinen eigenen Assistenten verbinden](https://get.eigen-platform.com/docs/de/guide/assistant.md)).
2. Push die Lösung in deine Kopie.

Ergebnis: Innerhalb weniger Minuten bemerkt es die Plattform, baut die Lösung, probiert sie aus und macht mit dem Update weiter. Du klickst auf nichts.

## Zurück zum Original

Klicke unter **Deine Änderungen** auf **Zurück zum Original** und dann auf **Ja, zurück zum Original**. Die App läuft dann mit dem, was das Projekt veröffentlicht, und mit deinen Daten. Deine Kopie bleibt, wo sie ist.

## Gut zu wissen

- **Mit deinen Änderungen** unter Apps führt jede geänderte App auf: ob sie aktuell ist und wer sich um sie kümmert. **Ändern** neben dem Namen übergibt sie an jemand anderen.
- **Übernimmt von selbst** legt fest, was die App übernimmt: **Neue Versionen** des Projekts, **Auch Commits** in deine Kopie, oder **Nichts** davon.
- Je weniger Stellen du änderst, desto öfter passen deine Änderungen. Biete dem Projekt eine Änderung an, die auch anderen nützt: Ist sie erst einmal dort drin, musst du dich nicht mehr darum kümmern.
- Manche Lizenzen, etwa die AGPL, verlangen, dass du deine Änderungen veröffentlichst: Lies die Lizenz des Projekts.

## Wenn es nicht klappt

- Die Plattform kann die App „nicht aus einer Kopie bauen“: Das Projekt baut sie auf eine Weise, die sich hier nicht wiederholen lässt. Bitte das Projekt um die Änderung, oder lass jemanden ein Image damit veröffentlichen und installiere das.
- „Deine Kopie hat mit dem Projekt keinen gemeinsamen Ursprung“: Der Quellcode wurde als Dateien kopiert. Gib einmal an, von welcher Version er stammt.
- „Die Plattform darf dieses Repository noch nicht lesen“: Es ist privat, oder der Link stimmt nicht. Gib ihr dort ein Token oder einen Schlüssel.
- Der Git-Anbieter zeigt einen anderen Schlüssel als bisher: Die Plattform lehnt ihn ab. Hat er seinen absichtlich gewechselt, erstelle für das Repository einen neuen.
- Das Projekt nennt keine Versionen: Gib an, welchem seiner Branches die App folgen soll. Die Plattform übernimmt dessen Commits dann einmal am Tag.

## Details

- Die Plattform liest beide Repositorys nur. Sie schreibt nie hinein, und kein Agent der Plattform ändert deinen Code. Ob Änderungen passen, entscheidet allein Git.
- Sie sieht alle 5 Minuten nach. Eine Version ist ein Versions-Tag wie `v2.8.0`, nie eine Vorabversion. Nach einem Durchlauf, der nicht passte, werden gepushte Commits von selbst übernommen, auch wenn die App ihre Version behalten soll.
- Die gezeigten Sicherheitslücken sind die, die das Projekt selbst in seinen Commits und seinem Änderungsprotokoll nennt.
- Zum Ausprobieren dient das neueste Backup. Ohne Backup, ohne Platz für eine Kopie oder bei einer Datenbank, die sich Apps teilen, entfällt es, und das Update sagt es.
- Git funktioniert über https und über ssh auf Port 22. Ein Token oder Schlüssel liegt auf der Plattform, nur der Job, der das Repository holt, liest ihn, und niemand liest ihn zurück. Submodule und große Dateien in Git LFS werden nicht geholt, Chart-Apps und Compose-Projekte lassen sich so nicht ändern.
- `getAdaptation` sagt einem Agenten oder Assistenten, wie es um die Änderungen steht, und gibt die Aufgabe. Lesen können es ein Admin und die Person, die sich um die Änderungen der App kümmert.
