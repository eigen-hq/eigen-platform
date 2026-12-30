> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Installieren

Ein Befehl, eine Frage, etwa 5 Minuten.

[Melde dich auf dem Server an](https://get.eigen-platform.com/docs/de/setup/server.md#anmelden):

```bash
ssh root@203.0.113.10
```

Füge das ein:

```bash
curl -fsSL https://get.eigen-platform.com | bash
```

Du wirst nach deiner Domain gefragt. Tippe `cloud.example.com` und drücke Enter.

```text
  ✓  Dieser Server                  Ubuntu 24.04, 16 GB RAM, 150 GB frei
  ✓  Domain                         cloud.example.com
  ✓  DNS-Eintrag                    18s

  ✓  System                         41s
  ⠸  Speicher und Datenbanken       12s  Longhorn: 3 von 8 bereit
     Hier liegen deine Daten, auf deinem eigenen Server.
  ·  Sicherheit und Anmeldung
  ·  Apps und Agenten
  ·  Alles startet
  ·  Abschluss

  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━  18 %  noch etwa 3 Min.
```

Am Ende steht ein Link. Öffne ihn und [richte alles ein](https://get.eigen-platform.com/docs/de/setup/first-day.md).

> [!WARNING]
> Wer den Link zuerst öffnet, verwaltet deine Installation. Gib ihn nicht weiter. Er gilt 7 Tage.

**Der DNS-Eintrag fehlt noch**

Der Befehl zeigt ihn und wartet bis zu einer Stunde darauf. Mit `?` erklärt er ihn. Manche Anbieter hängen deine Domain selbst an, dann ist der Name nur `*.cloud`.

**Bei mir steht alles auf Englisch**

Dein Terminal ist auf Englisch eingestellt. Der Ablauf ist derselbe.

## Es ist stehen geblieben

Führe denselben Befehl noch einmal aus. Er macht dort weiter, wo er aufgehört hat. Der Grund steht auf dem Bildschirm, und [hier steht, was jeweils hilft](https://get.eigen-platform.com/docs/de/setup/trouble.md).

Fenster geschlossen oder Verbindung abgebrochen? Die Installation läuft weiter, und derselbe Befehl zeigt sie dir wieder.

**Von deinem Computer aus**

Statt dich vorher anzumelden, kannst du den Befehl auf deinem Mac oder Linux-Rechner ausführen und deinen Server nennen:

```bash
curl -fsSL https://get.eigen-platform.com | bash -s -- --on root@203.0.113.10
```

Er meldet sich mit deinem SSH-Schlüssel an oder fragt nach dem Passwort. Beim ersten Mal zeigt er den Fingerabdruck des Servers. Vergleiche ihn mit dem, den dein Hoster anzeigt. Danach läuft alles wie oben, auch wenn die Verbindung zwischendurch abbricht.

Unter Windows, in PowerShell:

```powershell
ssh -t root@203.0.113.10 "curl -fsSL https://get.eigen-platform.com | bash"
```

Ganz ohne Fragen, für Skripte und KI-Agenten: [alle Parameter](https://github.com/eigen-hq/eigen-platform/blob/main/docs/installation.md#the-command-and-its-options).

