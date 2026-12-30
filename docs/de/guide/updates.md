> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Apps aktuell halten

Wähle, wann Apps und Plattform nachts aktualisiert werden, halte eine App auf ihrer Version, aktualisiere von Hand, stelle eine App auf ihr Repository um, übernimm neue Versionen deiner eigenen Apps und mach ein Update rückgängig.

Apps aus dem Katalog aktualisieren sich nachts von selbst, in einem Zeitfenster, das du wählst. Vor jedem Update gibt es ein Backup, und das Update geht von selbst zurück, wenn die App danach nicht gesund ist oder innerhalb von zehn Minuten abstürzt ([Wie Änderungen ablaufen](https://get.eigen-platform.com/docs/de/guide/how-changes.md)). Die neue Version wird geladen, während die alte noch läuft. Ist sie nicht zu bekommen, ändert sich nichts, die App bleibt an, und in der nächsten Nacht folgt ein neuer Versuch.

Zu tun hast du nichts. Diese Seite ist dafür da, wenn du nachsehen, die Zeit wählen oder eine App so lassen willst, wie sie ist.

## Sehen, was diese Woche aktualisiert wird

Öffne Updates, `https://console.cloud.example.com/updates`. Admins und Auditoren sehen die Seite.

- Die Überschrift sagt, was jetzt zählt: ein Update, das läuft, eines, das auf deine Genehmigung wartet, eines, das nicht geklappt hat, oder dass alles aktuell ist.
- **Diese Woche** zeichnet die Apps auf einer Zeitlinie: die der letzten Tage, was gerade läuft, was im nächsten Zeitfenster kommt, und am Ende **Wartet auf dich**: was deine Genehmigung braucht oder auf seiner Version bleibt.
- Klicke auf eine App, um ihr Update unter der Linie zu sehen: Sie steht dort, wo sie auf dem Weg von einer Version zur nächsten gerade ist, durch Backup, Update und Prüfung, mit dem Weg zurück, falls die Prüfung nicht klappt. Neben ihrem Namen steht, wann es losgeht, etwa heute Nacht um 1 Uhr oder in der Nacht, auf die ein Admin es verschoben hat. Das errechnet die Plattform aus dem Zeitfenster und dem Zustand der App.
- Bei einer App, die sich selbst aktualisiert, verschiebt **Jetzt nicht** das Update über die nächsten Zeitfenster, und **Auf dieser Version bleiben** hält sie, wo sie ist. Bei einer, die auf ihrer Version bleibt, startet der Knopf **Auf … aktualisieren** das Update auf die Version im Katalog. Bei einem fertigen nimmt **Rückgängig** es zurück.
- Noch kein Speicherort für Backups: Eine App mit Daten wartet am Ende der Linie, denn jedes Update sichert sie zuerst. Klicke auf **Ort für Kopien wählen** ([Den Speicherort für Backups festlegen](https://get.eigen-platform.com/docs/de/guide/backups.md)), dann kommt das Update im nächsten Zeitfenster. Eine Version, die du selbst willst, wartet aus demselben Grund.
- Ein Update, das auf eine Genehmigung wartet, steht oben unter **Wartet auf dich**: Klicke auf **Genehmigen** oder **Ablehnen**.

## Ein Update verschieben und sehen, was es bringt

Klicke unter einem Update auf **Was ändert sich?**, um zu lesen, was das Projekt selbst dazu schreibt. Klicke auf **In einfachen Worten**, dann erklärt der Agent, was es für dich bedeutet.

So hältst du ein Update aus einer schlechten Woche heraus, etwa beim Monatsabschluss:

1. Klicke auf der Linie auf die App und dann auf **Jetzt nicht**. Das geht nur als Admin.
2. Wähle **Heute Nacht auslassen**, **Dreimal auslassen** oder **Eine Woche**, und schreib dazu, warum, wenn du willst.
3. Klicke auf **Verschieben**.

Ergebnis: Das Update steht in seiner neuen Nacht, mit der Person, die es verschoben hat, und dem Grund. Zurück geht es mit **Im nächsten Zeitfenster machen**. Nach den ausgelassenen Fenstern läuft es wie üblich. **Auf dieser Version bleiben** hält eine App, bis du sie selbst aktualisierst.

## Das Zeitfenster festlegen

1. Öffne Updates, `https://console.cloud.example.com/updates`, klicke auf **Zeitfenster für Updates** und dann auf **Ändern**.
2. Stelle mit − und + ein, um wie viel Uhr es beginnt und wie viele Stunden es offen bleibt. Wähle Stunden, in denen niemand die Apps braucht: Beim Update ist eine App ein, zwei Minuten weg.
3. Klicke auf **Speichern**.
4. Gelten die Stunden am falschen Ort, klicke bei **Wo deine Firma ist** auf **Ändern**, tippe eine Stadt ein, etwa „New York“, und wähle die Zeile.

Ergebnis: **Zeitfenster für Updates** zeichnet die Stunden auf eine Uhr, mit dem Ort, an dem sie gelten, und deiner eigenen Zeit daneben, wenn sie abweicht.

In diesem Zeitfenster starten auch deine Server neu, einer nach dem anderen, wenn ein Update ihres Systems das braucht und alles gesund ist. Die Apps darauf sind ein paar Minuten weg. Willst du es selbst tun, wähle unter **Neustarts deiner Server** **Von Hand**.

## Die Updates der Plattform selbst

Auch die Plattform aktualisiert sich selbst, im selben Zeitfenster. **Die Plattform selbst** unter Updates sagt, welche Version läuft, wann die nächste kommt und wie die letzten Updates liefen. Zu tun ist nichts: Eine neue Version lief schon eine Weile anderswo, bevor deine Plattform sie übernimmt, deine Apps laufen weiter, und die Console bleibt offen. Was jemand mittendrin ändert, wartet vielleicht ein paar Sekunden und geht dann von selbst durch, die Console sagt es. Ab und zu ist die Console bei einer Version weniger als eine Minute weg. Kommen Console, Anmeldung oder eine deiner Apps nicht zurück, kehrt die vorige Version von selbst wieder, und nichts geht verloren.

So hältst du sie aus einer schlechten Woche heraus oder bekommst sie früher (nur Admins):

- **Jetzt nicht** verschiebt sie um heute Nacht, drei Zeitfenster oder eine Woche, mit deinem Grund daneben.
- **Auf dieser Version bleiben** behält die Version, bis du auf **Von selbst aktualisieren** klickst. Mach das nur für kurze Zeit: Auch Sicherheitsupdates kommen so. Nach vielen Monaten braucht sie vielleicht zwei, drei Nächte zum Aufholen, eine Version nach der anderen.
- **Jetzt aktualisieren** startet sie innerhalb weniger Minuten, zu jeder Tageszeit.
- **Was ändert sich?** zeigt, was die Version bringt.

Dein Assistent kann das alles für dich tun: „Lass die Plattform bis Januar, wie sie ist.“

## Welche Apps sich selbst aktualisieren

Eine App aus dem Katalog übernimmt neue Versionen von selbst, im Zeitfenster für Updates. Eine, die nicht geklappt hat, wird in der nächsten Nacht noch einmal versucht, eine neuere sofort. Die Plattform fragt einmal pro Stunde, ob das Projekt eine veröffentlicht hat, und übernimmt sie nach ein paar Tagen, damit eine fehlerhafte auffällt, bevor sie dich erreicht. Ein größerer Schritt, etwa eine neue Hauptversion, kommt mit einem Update der Plattform, sobald der Weg dorthin geprüft ist. **Versionen** auf der Seite der App sagt unter **Woher neue Versionen kommen**, welche Regel gilt, was es Neues gibt und wann es kommt.

Ein Update bringt mit, was die neue Version braucht, etwa eine neue Einstellung oder mehr Platz. Was du selbst eingestellt hast, bleibt. Dürfte die neue Version mehr als bisher, etwa eine andere App im Namen von Personen nutzen oder etwas außerhalb erreichen, arbeitet die App ohne das weiter, und ein Admin wird gefragt: „Eigen HR nach dem Update mehr erlauben“ steht auf der Seite Start unter **Wartet auf dich**, mit dem, was neu ist. Klicke auf **Ja** oder **Nein**. Ein Nein gilt, und die Frage kommt nicht wieder.

Eine App, die du anders eingerichtet hast als der Katalog, etwa mit eigener Anmeldung statt der der Plattform, bekommt nur die neue Version und läuft so weiter, wie du sie eingerichtet hast. Verlangt eine Änderung etwas, das die App nicht hat, sagt es die Plattform, bevor sie die App anfasst.

Selbst mitgebrachte Apps, persönliche Apps und Kopien tun das nicht, und auch keine App, die aus dem Katalog verschwunden ist: Sie läuft mit Daten und Personen weiter, bekommt aber keine neuen Versionen von selbst. **Jetzt aktualisieren** geht weiterhin mit einer Version, die du nennst, oder stelle sie auf ihr Repository um ([Eigene Apps aktualisieren](https://get.eigen-platform.com/docs/de/guide/own-app-updates.md)). Eine zurückgerollte Version wird nicht noch einmal versucht, darüber entscheidest du. Unter **Wer entscheidet** tippt ein Admin auf eine App, um sie zwischen **Von selbst** und **Erst mich fragen** zu verschieben, oder stellt mit **Alle von selbst** oder **Bei allen fragen** alle zugleich um. Einmal am Tag bekommen die Admins eine Mail mit dem, was von selbst geschah.

## Eine App auf ihrer Version halten

Für eine App, die sich gerade nicht ändern darf, etwa die Buchhaltung vor dem Jahresabschluss.

1. Klicke auf der Seite der App unter **Version** bei **Neue Versionen** auf **Auf dieser bleiben**.

Ergebnis: Das Schloss steht bei **Auf dieser bleiben**, und die App behält ihre Version. Soll sie sich wieder aktualisieren, klicke auf **Von selbst**.

Die Linie darüber zeigt die Versionen, die die App hatte, und die verfügbare. Eine App aus deinem eigenen Repository hat eine dritte Möglichkeit, **Erst mich fragen**: Jede neue Version wartet dann auf deine Genehmigung.

## Von Hand aktualisieren

1. Klicke auf der Seite der App unter **Version** bei der verfügbaren auf **Jetzt aktualisieren**. Für eine andere klicke auf **Versionen**.
2. Tippe unter **Diese Version soll laufen** die Version ein, oder klicke auf die aus dem Katalog, wenn die App von dort kommt und es eine neuere gibt. Steht „ohne zu warten“ dabei, ist sie schon da, aber noch nicht lange genug, damit die Plattform sie von selbst übernimmt.
3. Klicke auf **Aktualisieren**. Es beginnt sofort, mit einem Backup.

## Ein Update rückgängig machen

1. Öffne Änderungen, `https://console.cloud.example.com/changes`, und dort das fertige Update.
2. Klicke auf **Änderung rückgängig machen**. Das geht nur als Admin.

Oder klicke auf der Seite der App unter **Version** neben dem letzten Update auf **Rückgängig**. Oder unter Updates auf der Linie auf die App und dann auf **Rückgängig**.

Ergebnis: Ein neues Update bringt die Einstellungen zurück, die das alte ersetzt hatte, mit einem Backup davor. Eine Version, von der du zurückgegangen bist, kommt nicht von selbst wieder, eine neuere schon. Daten bringt das nicht zurück: Hat die neue Version welche geändert, siehe [Daten aus einem Backup wiederherstellen](https://get.eigen-platform.com/docs/de/guide/restore.md).

## Wenn es nicht klappt

- Unter **Wo deine Firma ist** findet sich die Stadt nicht: Tippe die nächste große Stadt in derselben Zeitzone ein.
- Für die Version gibt es kein Image: Es hat sich nichts geändert. Sieh auf der Release-Seite der App nach dem genauen Tag (`v2.21.1` oder `2.21.1`) und versuch es noch einmal.
- Die Registry hat nicht geantwortet: Es hat sich nichts geändert. Versuch es in einer Minute noch einmal.
- Es steht da, welche Server ein Image braucht: Keiner der Server hier kann diese Version betreiben.
- Eine App aktualisiert sich nie von selbst: Sie bleibt auf ihrer Version, stammt nicht aus dem Katalog oder hat Buchstaben in der Version, die die Plattform nicht vergleichen kann. Aktualisiere sie von Hand.
- Ein Update ging zurück: Die App war mit der neuen Version nicht gesund. Die Änderung sagt, warum, und der Agent Ops sieht nach ([Eine App mit Problemen reparieren](https://get.eigen-platform.com/docs/de/guide/app-problems.md)).
- Rückgängig machen wird abgelehnt: Nimm zuerst die späteren Änderungen der App zurück, die neueste zuerst.

- **Die Plattform selbst** sagt, dass sie auf ihrer Version geblieben ist: Die neue startete hier nicht und ging zurück. Verloren ist nichts, und die nächste kommt wie üblich. **Erneut versuchen** nimmt dieselbe noch einmal.
- **Die Plattform selbst** sagt, dass das letzte Update hängen blieb: Auch das Zurückgehen hat nicht geklappt. Der erste Server versucht es jede Stunde erneut. `sudo journalctl -u cell-update` sagt dort, warum. Vielleicht behebt es eine neuere Version: Die Plattform übernimmt sie, sobald es sie gibt, und **Jetzt aktualisieren** startet sie sofort.
- Eine Warnung sagt, dass sich die Plattform nicht aktualisieren kann: Ihr Update hat drei Nächte hintereinander nicht einmal begonnen. Die Warnung nennt den Grund und was zu tun ist: Platz auf dem ersten Server schaffen oder ihm eine größere Festplatte geben, ihn github.com und ghcr.io erreichen lassen oder die Updates wieder einschalten (`sudo systemctl enable --now cell-update.timer`). Solange läuft alles auf der vorigen Version. Sagt sie, dass das Update nicht fertig wurde, hängt es: Der Server bricht es nach sechs Stunden ab und macht von selbst weiter. `sudo tail /var/log/cell-install.log` zeigt, worauf es wartet.
- Mitten in einem Update der Plattform fiel der Strom aus: Es ist nichts zu tun. Es geht von selbst weiter, wenn der Server wieder da ist, und klappt es nicht, kehrt die vorige Version zurück.

## Details

- **Was ändert sich?** liest die Versionshinweise erst beim Klick, aus dem Feed des Projekts (die Adresse im Katalog plus `/releases.atom`, so wie GitHub, Forgejo und Gitea ihn anbieten), und zeigt sie, wie sie dort stehen. Gibt es für eine Version keine, sagt es die Seite.
- Eine App, die nach der Zeitzone der Firma fragt, bekommt sie als Wert ihrer Einstellungen, über den Platzhalter `.cell.timeZone` in ihrem Manifest, zum Beispiel Paperless-ngx für den Tag eines Dokuments. Nach einer Änderung bei **Wo deine Firma ist** übernimmt sie die neue im Update-Fenster.
- Die Plattform: `GET /v0/platform-update` nennt Version, Zustand, wann die nächste kommt und die letzten Updates. `PUT /v0/platform-update` nimmt `do` (`now`, `later` mit `windows`, `hold`, `auto`) und einen `reason`. `GET /v0/platform-update/notes` liest die Versionshinweise. Jede Plattform übernimmt eine neue Version in einer der drei Nächte nach ihrem Erscheinen, spätestens nach einer Woche, und nie, während ein Backup, eine Wiederherstellung oder eine Änderung läuft. Eine Version, die eine Sicherheitslücke schließt, kommt in der nächsten Nacht.
- Releases einer App aus dem Katalog sind die Versions-Tags in der Registry ihres Images. Vorabversionen, Varianten und nach Datum benannte Builds zählen nicht, und das Image muss es für jede Art Server geben, die der Katalog nennt. `GET /v0/apps/{name}` nennt unter `catalog.follows` die Regel, die neueste Version und die wartende. Nur die Version ändert sich. Ein Release, das eine neue Einstellung braucht, kommt mit dem Katalog. Eine App, die als Chart kommt, etwa Forgejo, bekommt neue Versionen nur mit dem Katalog.
- Die Liste unter `GET /v0/updates` enthält jedes wartende Update mit seinem Zustand (window, postponed, holds oder went back) und dem Moment, in dem es beginnen darf. `GET /v0/updates/{name}/notes` liest die Versionshinweise, `PUT` und `DELETE /v0/updates/{name}/postponement` verschieben ein Update und nehmen das zurück. Eine Verschiebung gilt bis zum Ende des letzten ausgelassenen Fensters. Sie hält kein Update auf, das jemand von Hand startet.
- Zeitfenster: auf einer neuen Plattform ab 1 Uhr für 4 Stunden, möglich sind 1 bis 24 Stunden ab einer vollen Stunde, mit Sommerzeit. Alle 5 Minuten prüft die Plattform, ob eine App dran ist. Ihre Zeitzone kommt vom Browser des ersten Admins. Meldet er UTC, bleibt sie leer, bis ein Admin eine wählt.
- Zeiten werden in UTC gespeichert und jeder Person in ihrer eigenen gezeigt. Die Seiten der Console nutzen die Zeit deines Browsers, bei Warnungen und Logeinträgen steht UTC daneben. Mails und Warnkanäle nutzen die Zeitzone der Plattform mit UTC daneben, etwa „2026-12-19 03:12 EST (08:12 UTC)“. Die Warnung, bevor eine persönliche App entfernt wird, nennt den Tag dort.
- Updates aus dem Katalog brauchen eine App, die läuft, an der gerade nichts geändert wird, die kein Chart ist und für die es eine neuere Version desselben Images gibt. Klappt das Backup davor nicht, ändert sich nichts.
- Ein Update von Hand ist auf das Image festgelegt, das die Version in dem Moment hat ([Entscheiden, was auf dich wartet](https://get.eigen-platform.com/docs/de/guide/changes.md)). Weitere Container (ein Worker, ein Scheduler) behalten ihres. Bei einer Chart-App ist die Version die des Charts. Manager dürfen ein Update einer App genehmigen, die nur für ihre Abteilungen offen ist.
- Das Update eines Agenten auf eine neue Version gilt von selbst, mit einem Backup davor. Bei einer App, die auf ihrer Version bleiben soll, wartet es auf dich, außer du bittest darum. Admins können festlegen, dass ein Agent vorher fragt ([Festlegen, was die Agenten dürfen](https://get.eigen-platform.com/docs/de/guide/crew.md)).
- Geht ein Update nach der Update-Regel oder aus einem Repository zurück, spielt die Plattform das Backup ein. Ebenso nach einer neuen Version durch einen Agenten. Hat ein Agent nur Einstellungen geändert, kommen die früheren zurück, und die Daten bleiben.
- Neustarts, Wiederherstellungen und Installationen lassen sich nicht rückgängig machen. Eine Installation nimmst du zurück, indem du die App entfernst ([Eine App entfernen](https://get.eigen-platform.com/docs/de/guide/remove-app.md)).
