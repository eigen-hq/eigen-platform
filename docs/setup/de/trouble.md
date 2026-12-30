---
title: "Wenn die Installation stehen bleibt"
summary: "Was jede Meldung bedeutet und was du tust."
---

Führe zuerst denselben Befehl noch einmal aus. Er macht dort weiter, wo er aufgehört hat, und nichts geht kaputt. Das ganze Protokoll steht in `/var/log/cell-install.log`.

## Domain

**„führt noch nirgendwohin“**: Der DNS-Eintrag fehlt oder gilt noch nicht. [Prüfe ihn](domain.md#prüfen), warte ein paar Minuten und führe den Befehl noch einmal aus.

**„führt zu einem anderen Server“**: Im Eintrag steht eine andere Adresse. Ändere sie auf die deines Servers. Ist beim Eintrag ein Proxy oder CDN eingeschaltet? Schalte es aus.

**Der AAAA-Eintrag führt woandershin**: Ändere ihn auf die IPv6-Adresse des Servers oder lösche ihn.

## Zertifikate

**„Let's Encrypt could not check“**: Port 80 kommt nicht bei deinem Server an. Öffne ihn in der [Firewall deines Anbieters](server.md#ports-öffnen), und auf dem Server selbst, falls du ufw nutzt.

## Server

**„Ein anderes Programm belegt Ports“**: Auf dem Server läuft noch etwas, oft ein Webserver. Beende es oder nimm einen leeren Server.

**Zu wenig Arbeitsspeicher oder Festplatte**: Nimm einen größeren Server. Mindestens nötig sind 8 GB Arbeitsspeicher und 40 GB Festplatte.

**„Hier läuft schon eine Installation“**: Die von vorhin läuft weiter. Im Terminal zeigt derselbe Befehl sie dir.

**„did not start“**: Die Meldung nennt den Dienst und den Grund. Führe den Befehl noch einmal aus. Er wartet, solange weitere Dienste starten.

**„IPv6 is switched off“**: Schalte es ein, wie die Meldung sagt, oder installiere ohne:

```bash
curl -fsSL https://get.eigen-platform.com | CELL_IPV6=0 bash
```

## Von deinem Computer aus

**„lässt … nicht hinein“**: Benutzer oder Passwort stimmen nicht, oder der Server nimmt nur Schlüssel. Nenne deinen mit `--identity ~/.ssh/mein-key`.

**„hat einen anderen Fingerabdruck“**: Unter dieser Adresse antwortet eine andere Maschine, oder der Server wurde neu aufgesetzt. Vergleiche mit dem, was dein Hoster anzeigt, bevor du weitermachst.

**„antwortet nicht auf Port 22“**: Die Adresse stimmt nicht, der Server ist aus, oder eine Firewall lässt SSH nicht durch.

## Konto

**Der Link ist weg oder abgelaufen**: Führe die Installation noch einmal aus. Solange noch niemand ein Konto hat, zeigt sie einen neuen.

**Niemand kann sich mehr anmelden**: Über das Konto `admin` kommst du wieder hinein. Das zeigt auf dem Server sein Einmalpasswort:

```bash
sudo k3s kubectl -n cell-system get secret identity-admin -o jsonpath='{.data.password}' | base64 -d
```

## Noch einmal von vorn

Eine fehlgeschlagene Installation braucht das nicht: Führe denselben Befehl noch einmal aus. Das hier entfernt alles endgültig vom Server, auch die Daten. Sieh vorher mit `hostname -I` nach, ob du auf dem richtigen bist:

```bash
sudo cell-remove --purge
```

## Es klappt immer noch nicht

Gib deiner KI die letzten Zeilen des Protokolls und diese Seite, oder [melde es auf GitHub](https://github.com/eigen-hq/eigen-platform/issues). Lies die Zeilen vorher durch und nimm Privates heraus.
