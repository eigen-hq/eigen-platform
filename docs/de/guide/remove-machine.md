> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Einen Server herausnehmen

Nimm einen Server heraus, ohne Daten zu verlieren, oder sag der Plattform, dass einer endgültig weg ist.

Nimm einen Server heraus, um einen alten zu ersetzen, zu verkleinern, oder wenn dein Hoster ihn abschaltet. Seine Apps und ihre Daten ziehen zuerst auf die anderen um. Ist ein Server tot und kommt nicht zurück, sag der Plattform stattdessen, dass er weg ist.

Bevor du anfängst: Du brauchst die Rolle Admin, und der Server muss laufen und bereit sein. Um einen zu ersetzen, füge zuerst den neuen hinzu ([Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md)).

## Einen Server herausnehmen

1. Öffne Server, `https://console.cloud.example.com/machines`, und klicke auf den Server.
2. Klicke unter **Server herausnehmen** auf **Ansehen, was passiert**.
3. Lies den Plan: wie lange es dauert, wie viele Daten kopiert werden, wie viele Apps umziehen, und die Risiken, etwa eine App mit Daten und ohne Backup.
4. Starte es mit **Leeren und herausnehmen**.
5. Warte. Das Bild markiert ihn mit **wird geleert** und zählt, wie viele Daten noch fehlen, beim Klick darauf steht **Wird geleert**. Jede App startet einmal auf einem anderen Server neu und ist dabei kurz weg.

Ergebnis: Ist alles umgezogen, verschwindet der Server innerhalb von ein bis zwei Minuten aus der Liste. Kündige ihn bei deinem Hoster: Er enthält nichts mehr von der Plattform, und sie hat keinen Zugriff mehr auf ihn. Einen im Hosting gebuchten musst du nicht kündigen: Dein Hoster erfährt es, löscht ihn, und die Kosten enden.

Tipp: Anders überlegt? **Doch nicht** hält es an, bis der letzte Schritt begonnen hat. Was schon umgezogen ist, bleibt dort.

## Ein Server, der endgültig weg ist

Nimm das, wenn ein Server verbrannt ist, dein Hoster ihn gelöscht hat oder er nicht zurückkommt.

Sieh vorher nach ihm: Ist er eingeschaltet und im Netz? Hast du ihn gemietet, starte ihn auf der Seite deines Hosters neu. Oft läuft er dann nach Minuten wieder, und nichts muss umziehen.

1. Warte, bis bei ihm 30 Minuten lang **antwortet nicht** steht. Der Agent sagt es dann oben auf der Seite Server.
2. Klicke auf den Server und unter **Endgültig weg?** auf **Er ist weg**.
3. Lies, was passiert, und bestätige mit **Er ist endgültig weg**.

Ergebnis: Seine Apps starten auf den anderen Servern. Eine App, deren Daten nur dort lagen, wird von selbst aus ihrem neuesten fertigen Backup wiederhergestellt. Eine mit einer zweiten Kopie ihrer Daten behält sie.

Achtung: Daten, die nur auf dem toten Server lagen und kein Backup haben, sind verloren: Sie beginnen leer. Die Änderung sagt, was weg ist. Deshalb sind Backups wichtig: [Den Speicherort für Backups festlegen](https://get.eigen-platform.com/docs/de/guide/backups.md).

## Wenn es nicht klappt

- **Er kann noch nicht weg** nennt statt des Plans einen Grund: Es ist der erste Server, der sich nie herausnehmen lässt; er ist nicht bereit (melde ihn stattdessen als weg); die Regeln einer App erlauben keinen anderen Server ([Festlegen, wo eine App läuft](https://get.eigen-platform.com/docs/de/guide/placement.md)); oder Arbeitsspeicher oder Daten der Apps passen nicht auf die anderen (füge einen hinzu). Behebe das und sieh noch einmal nach.
- **Er ist weg** fehlt: Es erscheint erst nach 30 Minuten ohne Antwort und nie beim ersten oder einem bereiten Server.
- Eine App ließ sich nicht verschieben, nachdem du einen Server als weg gemeldet hast: Klicke auf ihn und dann auf **Erneut melden**.

## Details

- Die Zeit im Plan ist geschätzt: 2 Minuten plus die Daten mit etwa 30 MiB in der Sekunde. Unter den Risiken steht auch eine App, die ihre zweite Kopie verliert oder nur noch auf einem Server laufen darf.
- Beim Herausnehmen gibt die Plattform dem Server nichts Neues mehr, verschiebt seine Apps und die Kopien ihrer Daten und beendet dann ihre Software darauf.
- Eine Wiederherstellung nach dem Verlust eines Servers ist eine Änderung mit dem Namen `moved-<app>-<time>`. Daten auf einem anderen Server bleiben, wie sie sind. Um Daten von Hand wiederherzustellen, siehe [Daten aus einem Backup wiederherstellen](https://get.eigen-platform.com/docs/de/guide/restore.md).
- Kommt ein als weg gemeldeter Server zurück, bekommt er wieder Arbeit und verschwindet aus der Liste der verlorenen.
- Einen Server herauszunehmen, entscheidet ein Admin. Agenten lesen den Plan (`removalPlan`), tun es aber nicht.
