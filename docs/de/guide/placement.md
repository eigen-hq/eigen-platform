> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Festlegen, wo eine App läuft

Halte eine App an einem Ort oder auf Servern, denen du vertraust, verschiebe sie, oder behalte eine zweite Kopie ihrer Daten.

Die Plattform wählt für jede App einen Server mit Platz, und den meisten Apps reicht das. Wähle selbst, wenn es darauf ankommt, wo eine App läuft und ihre Daten liegen: Daten, die in einem Land oder Büro bleiben müssen, sensible Daten, die nie neben Apps liegen dürfen, die jemand nur ausprobiert, oder eine App, die weiterlaufen soll, wenn ein Server ausfällt.

Bevor du anfängst: Du brauchst die Rolle Admin, und bei den Servern müssen **Standort** und **Für sensible Daten freigegeben** gesetzt sein ([Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md)).

## Festlegen, wo sie läuft

1. Öffne die Seite der App und klicke unter **So ist sie aufgebaut** auf den Namen des Servers, am Handy auf **Wo sie läuft**: deine Standorte als Bahnen, jeder Server als Kachel, und warum, wenn eine Regel sie dort hält.
2. Klicke oben auf **Ändern**.
3. Lass unter **Standort** **Überall** stehen, oder wähle einen deiner Standorte. Die App läuft dann nur dort und behält dort ihre Daten.
4. Enthält sie sensible Daten, wähle unter **Ihre Daten** **Sensibel: nur freigegebene Server**: Sie läuft dann nur auf freigegebenen Servern, nie neben persönlichen Apps.
5. Lies die Zeile darunter: ob die App bleibt oder umzieht, und wie viele Daten kopiert werden.
6. Klicke auf **Verschieben**.

Ergebnis: Der Umzug beginnt sofort, auch wenn ein Agent sie verschiebt, auf einen Server mit Platz oder weil du darum gebeten hast. Eine App, der du einen Standort gegeben hast, bleibt dort. Die Plattform sichert die App, startet sie auf dem richtigen Server und kopiert ihre Daten dorthin. Sie ist etwa eine Minute weg, bei großen Datenmengen länger.

Tipp: Beides zusammen sagt zum Beispiel „Die HR-App bleibt in Deutschland und auf freigegebenen Servern“: Standort `germany` und sensibel.

## Eine zweite Kopie ihrer Daten behalten

Ab zwei Servern behält die Plattform von selbst eine zweite Kopie der Daten jeder Firmen-App auf dem anderen, solange dort ein Viertel der Festplatte frei bleibt. Braucht eine App den Platz, weicht die Kopie. Fällt ein Server aus, startet die App auf dem anderen ohne Datenverlust. Bei einem einzigen Server decken die Backups dessen Verlust ab.

Willst du eine, wo die Plattform keinen Platz fand, oder keine:

1. Klicke auf der Seite der App unter **So ist sie aufgebaut** auf **Dateien**, am Handy auf **Speicher**.
2. Klicke auf **Zweite Kopie erstellen** und bestätige.

Ergebnis: Zuerst wird kopiert, dann ist sie an. Die Daten brauchen doppelt so viel Festplatte, und Schreiben wird etwas langsamer. **Zweite Kopie entfernen** gibt den Platz frei, und die Plattform macht keine neue, bis du es willst.

## Gut zu wissen

- Eine persönliche App läuft nie auf einem freigegebenen Server, eine sensible teilt sich also nie einen mit Apps, die jemand ausprobiert.
- Eine App, deren Images es nur für einen Prozessortyp gibt (x86_64 oder arm64), läuft nur auf solchen Servern.
- Aus „Verschieb das Wiki auf den Server in Frankfurt“ machen Agenten eine Änderung und sagen, wohin sie geht und wie viele Daten kopiert werden. Von selbst verschieben sie eine App, wenn das hilft, nie von einem Standort weg, den du gewählt hast, und Standort oder Freigabe eines Servers können sie nicht setzen.

## Wenn es nicht klappt

- **Verschieben** ist gesperrt, und die Seite sagt „Gerade passt kein Server dazu“: Kein bereiter Server passt zu Standort, Freigabe oder Prozessortyp. Setze sie bei einem Server, füge einen hinzu, oder ändere die Auswahl.
- Standort oder Freigabe eines Servers wird abgelehnt: Eine App darauf könnte ihre eigenen Regeln nicht mehr einhalten. Ändere zuerst, wo diese App läuft.
- Der Umzug wartet lange: Ein Admin oder Manager hat noch nicht entschieden. Die Seite Start zeigt ihn als wartend.
- Nach einem Umzug wartet eine App und startet nicht: Kein bereiter Server, auf dem sie laufen darf, hat Platz. Oben auf der Seite Server steht, ob der Platz reicht und welcher fehlt.
- Ein Umzug wird abgelehnt: Die App könnte danach nirgendwohin, oder für zwei Kopien fehlte ein Server. Der Grund steht dabei.
- Die zweite Kopie wartet auf einen Server: Die App darf auf weniger als zwei laufen, oder die Platte des anderen wäre damit zu mehr als 75 Prozent voll. Füge einen hinzu oder mach dort Platz, dann beginnt die Kopie von selbst.

## Details

- Unter **Wo sie läuft** ist eine gefüllte Kachel ein Server, auf dem die App gerade läuft, eine gestrichelte, blasse einer, den ihre Regeln ausschließen, ein Schloss ein freigegebener, und „mit Daten“ einer mit einer Kopie ihrer Daten. Einer ohne Standort steht unter „Kein Standort genannt“.
- „Eine Kopie der Daten liegt noch auf machine-3, wo sie nicht mehr sein darf“: Die Daten folgen der App, soweit sie können, und die Plattform löscht diese Kopie, sobald es auf einem erlaubten Server eine gesunde gibt.
- Die Daten werden einmal über das Netz zwischen den Servern kopiert. Für Apps bevorzugt die Plattform hinzugefügte Server vor dem ersten. Eine aus einem Backup geöffnete Kopie einer App behält die Regeln des Originals und kann sie nicht ändern.
- Bevor du einer App einen Standort gibst, sorge dafür, dass dort ein Server bereit ist. Bevor du einen Server herausnimmst, lies seinen Plan ([Einen Server herausnehmen](https://get.eigen-platform.com/docs/de/guide/remove-machine.md)): Er nennt die Apps, die umziehen müssen.
- Zweite Kopie: nur auf Plattformen, deren Speicher das kann, und nur für Apps mit Daten, die nicht persönlich sind. Sie ist aus, wird kopiert (mit der Zahl der fertigen Volumes), ist an oder wartet auf einen Server. Gibt es Standorte, nimmt sie lieber einen Server an einem anderen, damit eine App den Verlust eines ganzen Standorts übersteht. Die Regeln der App gelten für beide Kopien. Mit **Zweite Kopie entfernen** nimmst du sie weg, nach einer Bestätigung, und auch das wartet auf eine Genehmigung.
- Agenten lesen Standorte, Freigaben und Platz mit `listNodes` und `capacity` und schlagen einen Umzug mit `updateApp` und dessen Placement vor.
