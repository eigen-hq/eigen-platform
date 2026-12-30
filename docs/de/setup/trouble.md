> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Wenn die Installation stehen bleibt

Was jede Meldung bedeutet und was du tust.

Führe zuerst denselben Befehl noch einmal aus. Er macht dort weiter, wo er aufgehört hat, und nichts geht kaputt. Das ganze Protokoll steht in `/var/log/cell-install.log`.

## Domain

**„führt noch nirgendwohin“**

Der DNS-Eintrag fehlt oder gilt noch nicht. [Prüfe ihn](https://get.eigen-platform.com/docs/de/setup/domain.md#prüfen), warte ein paar Minuten und führe den Befehl noch einmal aus.

**„führt zu einem anderen Server“**

Im Eintrag steht eine andere Adresse. Ändere sie auf die deines Servers. Ist beim Eintrag ein Proxy oder CDN eingeschaltet? Schalte es aus.

**Der AAAA-Eintrag führt woandershin**

Ändere ihn auf die IPv6-Adresse des Servers oder lösche ihn.

## Zertifikate

**„Let's Encrypt could not check“**

Port 80 kommt nicht bei deinem Server an. Öffne ihn in der [Firewall deines Anbieters](https://get.eigen-platform.com/docs/de/setup/server.md#ports-öffnen), und auf dem Server selbst, falls du ufw nutzt.

## Server

**„Ein anderes Programm belegt Ports“**

Auf dem Server läuft noch etwas, oft ein Webserver. Beende es oder nimm einen leeren Server.

**Zu wenig Arbeitsspeicher oder Festplatte**

Nimm einen größeren Server. Mindestens nötig sind 8 GB Arbeitsspeicher und 40 GB Festplatte.

**„Hier läuft schon eine Installation“**

Die von vorhin läuft weiter. Im Terminal zeigt derselbe Befehl sie dir.

**„did not start“**

Die Meldung nennt den Dienst und den Grund. Führe den Befehl noch einmal aus. Er wartet, solange weitere Dienste starten.

**„IPv6 is switched off“**

Schalte es ein, wie die Meldung sagt. Oder installiere ohne, was sich später nicht ändern lässt:

```bash
curl -fsSL https://get.eigen-platform.com | CELL_IPV6=0 bash
```

## Von deinem Computer aus

**„lässt … nicht hinein“**

Benutzer oder Passwort stimmen nicht, oder der Server nimmt nur Schlüssel. Nenne deinen mit `--identity ~/.ssh/mein-key`.

**„hat einen anderen Fingerabdruck“**

Unter dieser Adresse antwortet eine andere Maschine, oder der Server wurde neu aufgesetzt. Vergleiche mit dem, was dein Hoster anzeigt, bevor du weitermachst.

**„antwortet nicht auf Port 22“**

Die Adresse stimmt nicht, der Server ist aus, oder eine Firewall lässt SSH nicht durch.

## Konto

**Der Link ist weg oder abgelaufen**

Führe die Installation noch einmal aus. Solange noch niemand ein Konto hat, zeigt sie einen neuen.

**Niemand kann sich mehr anmelden**

Über das Konto `admin` kommst du wieder hinein. Das zeigt auf dem Server sein Einmalpasswort:

```bash
sudo k3s kubectl -n cell-system get secret identity-admin -o jsonpath='{.data.password}' | base64 -d
```

Melde dich als `admin` an und [hilf deinem eigenen Konto](https://get.eigen-platform.com/docs/de/guide/account-help.md).

## Der Server ist verloren

Mit dem Notfallblatt: [Tu, was darauf steht](https://get.eigen-platform.com/docs/de/guide/lost-cell.md).

**Es gibt kein Notfallblatt**

Du brauchst den Backup-Schlüssel und den Zugang zu deinem Cloud-Speicher (S3). Ohne den Schlüssel kann niemand die Backups lesen. Auf dem neuen, leeren Server, mit deinen Werten:

```bash
(umask 077; cat > /root/cell.env) <<'END'
CELL_DOMAIN=cloud.example.com
CELL_BACKUP_PASSWORD=<Backup-Schlüssel>
CELL_BACKUP_S3_ENDPOINT=https://s3.example.com
CELL_BACKUP_S3_REGION=eu-1
CELL_BACKUP_S3_BUCKET=<Bucket>
CELL_BACKUP_S3_ACCESS_KEY=<Access Key>
CELL_BACKUP_S3_SECRET_KEY=<Secret Key>
END
curl -fsSL https://get.eigen-platform.com | CELL_SETTINGS_FILE=/root/cell.env bash
```

Danach sind Personen und Einstellungen zurück. [Hol dann die Apps herein](https://get.eigen-platform.com/docs/de/guide/lost-cell.md).

## Noch einmal von vorn

Eine fehlgeschlagene Installation braucht das nicht: Führe denselben Befehl noch einmal aus. Das hier entfernt alles endgültig vom Server, auch die Daten. Sieh vorher mit `hostname -I` nach, ob du auf dem richtigen bist:

```bash
sudo cell-remove --purge
```

## Es klappt immer noch nicht

Gib deiner KI die letzten Zeilen des Protokolls und diese Seite, oder [melde es auf GitHub](https://github.com/eigen-hq/eigen-platform/issues). Lies die Zeilen vorher durch und nimm Privates heraus.
