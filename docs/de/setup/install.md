> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Installieren

Ein Befehl, eine Frage, etwa 5 Minuten.

[Öffne das Fenster für Befehle](https://get.eigen-platform.com/docs/de/setup/server.md#fenster-für-befehle-öffnen) und melde dich auf dem Server an:

```bash
ssh root@203.0.113.10
```

Füge das ein:

```bash
curl -fsSL https://get.eigen-platform.com | bash
```

Du wirst nach deiner Domain gefragt. Tippe `cloud.example.com` und drücke Enter.

```text
  Unter welcher Domain soll deine Plattform laufen?

  > cloud.example.com

  Trage das bei deinem Domain-Anbieter ein:

    Typ     Name                  Wert
    A       *.cloud               203.0.113.10

  ✓ Domain
  ✓ Server
  ✓ Speicher und Datenbanken
  ✓ Sicherheit und Anmeldung
  ✓ Apps und Agenten
  ✓ Alles startet
  ✓ Abschluss

  ✓ Deine Plattform ist bereit

  Öffne diesen Link und erstelle dein Konto:

  https://console.cloud.example.com/welcome#…
```

Steht das bei dir auf Englisch, ist dein Terminal auf Englisch eingestellt. Der Ablauf ist derselbe.

Fehlt der DNS-Eintrag noch, zeigt ihn der Befehl und wartet bis zu einer Stunde darauf. Den Namen zeigt er so, wie ihn die meisten Anbieter wollen, ohne deine Domain am Ende. Deiner will ihn vollständig? Dann trag `*.cloud.example.com` ein.

> [!WARNING]
> Wer den Link zuerst öffnet, verwaltet deine Installation. Gib ihn nicht weiter. Er gilt 7 Tage.

Öffne danach den Link und [richte alles ein](https://get.eigen-platform.com/docs/de/setup/first-day.md).

## Es ist stehen geblieben

Führe denselben Befehl noch einmal aus. Er macht dort weiter, wo er aufgehört hat. Der Grund steht auf dem Bildschirm, und [hier steht, was jeweils hilft](https://get.eigen-platform.com/docs/de/setup/trouble.md).

Deine Verbindung ist abgebrochen? Die Installation läuft ohne dich weiter. So siehst du zu:

```bash
sudo tail -f /var/log/cell-install.log
```
