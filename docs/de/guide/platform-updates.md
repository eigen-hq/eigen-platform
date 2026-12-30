> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Die Updates der Plattform selbst

Wie sich die Plattform aktualisiert, wie du das verschiebst oder früher bekommst, und was zu tun ist, wenn es nicht klappt.

Die Plattform aktualisiert sich nachts von selbst, im selben Zeitfenster wie die Apps ([Apps aktuell halten](https://get.eigen-platform.com/docs/de/guide/updates.md)). **Die Plattform selbst** auf der Seite Updates, `https://console.cloud.example.com/updates`, sagt, welche Version läuft, wann die nächste kommt und wie die letzten Updates liefen. Auch das Ubuntu deiner Server holt sich Sicherheitsupdates von selbst. Zu tun ist nichts: Eine neue Version lief schon eine Weile anderswo, bevor deine Plattform sie übernimmt, deine Apps laufen weiter, und die Console bleibt offen. Was jemand mittendrin ändert, wartet vielleicht ein paar Sekunden und geht dann von selbst durch, die Console sagt es. Ab und zu ist die Console bei einer Version weniger als eine Minute weg. Kommen Console, Anmeldung oder eine deiner Apps nicht zurück, kehrt die vorige Version von selbst wieder, und nichts geht verloren.

## Verschieben oder früher bekommen

So hältst du sie aus einer schlechten Woche heraus oder bekommst sie früher (nur Admins):

- **Jetzt nicht** verschiebt sie um heute Nacht, drei Zeitfenster oder eine Woche, mit deinem Grund daneben.
- **Auf dieser Version bleiben** behält die Version, bis du auf **Von selbst aktualisieren** klickst. Mach das nur für kurze Zeit: Auch Sicherheitsupdates kommen so. Nach vielen Monaten braucht sie vielleicht zwei, drei Nächte zum Aufholen, eine Version nach der anderen.
- **Jetzt aktualisieren** startet sie innerhalb weniger Minuten, zu jeder Tageszeit.
- **Was ändert sich?** zeigt, was die Version bringt.

Dein Assistent kann das alles für dich tun: „Lass die Plattform bis Januar, wie sie ist.“

## Wenn es nicht klappt

- **Die Plattform selbst** sagt, dass sie auf ihrer Version geblieben ist: Die neue startete hier nicht und ging zurück. Verloren ist nichts, und die nächste kommt wie üblich. **Erneut versuchen** nimmt dieselbe noch einmal.
- **Die Plattform selbst** sagt, dass das letzte Update hängen blieb: Auch das Zurückgehen hat nicht geklappt. Der erste Server versucht es jede Stunde erneut. `sudo journalctl -u cell-update` sagt dort, warum. Vielleicht behebt es eine neuere Version: Die Plattform übernimmt sie, sobald es sie gibt, und **Jetzt aktualisieren** startet sie sofort.
- Eine Warnung sagt, dass sich die Plattform nicht aktualisieren kann: Ihr Update hat drei Nächte hintereinander nicht einmal begonnen. Die Warnung nennt den Grund und was zu tun ist: Platz auf dem ersten Server schaffen oder ihm eine größere Festplatte geben, ihn github.com und ghcr.io erreichen lassen oder die Updates wieder einschalten (`sudo systemctl enable --now cell-update.timer`). Solange läuft alles auf der vorigen Version. Sagt sie, dass das Update nicht fertig wurde, hängt es: Der Server bricht es nach sechs Stunden ab und macht von selbst weiter. `sudo tail /var/log/cell-install.log` zeigt, worauf es wartet.
- Mitten in einem Update der Plattform fiel der Strom aus: Es ist nichts zu tun. Es geht von selbst weiter, wenn der Server wieder da ist, und klappt es nicht, kehrt die vorige Version zurück.

## Details

- Die Plattform: `GET /v0/platform-update` nennt Version, Zustand, wann die nächste kommt und die letzten Updates. `PUT /v0/platform-update` nimmt `do` (`now`, `later` mit `windows`, `hold`, `auto`) und einen `reason`. `GET /v0/platform-update/notes` liest die Versionshinweise. Jede Plattform übernimmt eine neue Version in einer der drei Nächte nach ihrem Erscheinen, spätestens nach einer Woche, und nie, während ein Backup, eine Wiederherstellung oder eine Änderung läuft. Eine Version, die eine Sicherheitslücke schließt, kommt in der nächsten Nacht.
