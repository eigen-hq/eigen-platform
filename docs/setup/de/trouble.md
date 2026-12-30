---
title: "Wenn die Installation stehen bleibt"
summary: "Was jede Meldung bedeutet und was du tust."
---

Führe zuerst denselben Befehl noch einmal aus. Er macht dort weiter, wo er aufgehört hat, und nichts geht kaputt. Das ganze Protokoll steht in `/var/log/cell-install.log`.

## Domain

<details>
<summary>„führt noch nirgendwohin“</summary>

Der DNS-Eintrag fehlt oder gilt noch nicht. [Prüfe ihn](domain.md#prüfen), warte ein paar Minuten und führe den Befehl noch einmal aus.

</details>

<details>
<summary>„führt zu einem anderen Server“</summary>

Im Eintrag steht eine andere Adresse. Ändere sie auf die deines Servers. Ist beim Eintrag ein Proxy oder CDN eingeschaltet? Schalte es aus.

</details>

<details>
<summary>Der AAAA-Eintrag führt woandershin</summary>

Ändere ihn auf die IPv6-Adresse des Servers oder lösche ihn.

</details>

## Zertifikate

<details>
<summary>„Let's Encrypt could not check“</summary>

Port 80 kommt nicht bei deinem Server an. Öffne ihn in der [Firewall deines Anbieters](server.md#ports-öffnen), und auf dem Server selbst, falls du ufw nutzt.

</details>

## Server

<details>
<summary>„Ein anderes Programm belegt Ports“</summary>

Auf dem Server läuft noch etwas, oft ein Webserver. Beende es oder nimm einen leeren Server.

</details>

<details>
<summary>Zu wenig Arbeitsspeicher oder Festplatte</summary>

Nimm einen größeren Server. Mindestens nötig sind 8 GB Arbeitsspeicher und 40 GB Festplatte.

</details>

<details>
<summary>„Hier läuft schon eine Installation“</summary>

Die von vorhin läuft weiter. Im Terminal zeigt derselbe Befehl sie dir.

</details>

<details>
<summary>„did not start“</summary>

Die Meldung nennt den Dienst und den Grund. Führe den Befehl noch einmal aus. Er wartet, solange weitere Dienste starten.

</details>

<details>
<summary>„IPv6 is switched off“</summary>

Schalte es ein, wie die Meldung sagt, oder installiere ohne:

```bash
curl -fsSL https://get.eigen-platform.com | CELL_IPV6=0 bash
```

</details>

## Von deinem Computer aus

<details>
<summary>„lässt … nicht hinein“</summary>

Benutzer oder Passwort stimmen nicht, oder der Server nimmt nur Schlüssel. Nenne deinen mit `--identity ~/.ssh/mein-key`.

</details>

<details>
<summary>„hat einen anderen Fingerabdruck“</summary>

Unter dieser Adresse antwortet eine andere Maschine, oder der Server wurde neu aufgesetzt. Vergleiche mit dem, was dein Hoster anzeigt, bevor du weitermachst.

</details>

<details>
<summary>„antwortet nicht auf Port 22“</summary>

Die Adresse stimmt nicht, der Server ist aus, oder eine Firewall lässt SSH nicht durch.

</details>

## Konto

<details>
<summary>Der Link ist weg oder abgelaufen</summary>

Führe die Installation noch einmal aus. Solange noch niemand ein Konto hat, zeigt sie einen neuen.

</details>

<details>
<summary>Niemand kann sich mehr anmelden</summary>

Über das Konto `admin` kommst du wieder hinein. Das zeigt auf dem Server sein Einmalpasswort:

```bash
sudo k3s kubectl -n cell-system get secret identity-admin -o jsonpath='{.data.password}' | base64 -d
```

</details>

## Noch einmal von vorn

Eine fehlgeschlagene Installation braucht das nicht: Führe denselben Befehl noch einmal aus. Das hier entfernt alles endgültig vom Server, auch die Daten. Sieh vorher mit `hostname -I` nach, ob du auf dem richtigen bist:

```bash
sudo cell-remove --purge
```

## Es klappt immer noch nicht

Gib deiner KI die letzten Zeilen des Protokolls und diese Seite, oder [melde es auf GitHub](https://github.com/eigen-hq/eigen-platform/issues). Lies die Zeilen vorher durch und nimm Privates heraus.
