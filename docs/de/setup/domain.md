> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Domain verbinden

Ein DNS-Eintrag führt jede App zu deinem Server.

## Adresse wählen

| | |
|---|---|
| `cloud.example.com` | Ein Teil deiner Domain. Website und Mail bleiben, wie sie sind. Die sichere Wahl |
| `example.com` | Die ganze Domain, für kürzere Adressen. Gut, wenn sie sonst nichts nutzt |

Später ändern geht nur mit einem Umzug. Mailadressen können in beiden Fällen auf `@example.com` enden.

**Ich will die ganze Domain, und Website oder Mail nutzen sie**

`*.example.com` gilt für jeden Namen ohne eigenen Eintrag. Gib `www` und den anderen vorher eigene Einträge. `example.com` selbst bleibt unberührt. [Alle Einträge im Einzelnen](https://get.eigen-platform.com/docs/de/setup/website.md).

`mail.example.com` muss zum neuen Server führen, wenn Eigen eure Postfächer hostet. Nutzt dein Mailanbieter diesen Namen heute schon? Dann nimm `cloud.example.com`.

## Eintrag hinzufügen

Trag das dort ein, wo du deine Domain verwaltest. Öffne dort die Domain und dann DNS, und lass die anderen Einträge, wie sie sind:

| Typ | Name | Wert |
|---|---|---|
| A | `*.cloud.example.com` | `203.0.113.10` |

Der Stern steht für jede App, die du installierst.

**Ich finde nicht, wo**

Welche Firma es ist, steht auf der jährlichen Rechnung für die Domain. Dort heißt es **DNS-Einstellungen**, **DNS-Einträge**, **Zone** oder **Nameserver-Einstellungen**.

**Mein Formular sieht anders aus**

- Es hängt die Domain selbst an: Trag nur `*.cloud` ein, bei der ganzen Domain nur `*`.
- Es hat einen Schalter **Proxy** oder **CDN**: Schalte ihn aus. Der Name muss direkt zu deinem Server führen.
- Es verlangt eine TTL: Lass stehen, was dort steht, oder nimm 300 bis 3600.

**Mein Server hat auch eine IPv6-Adresse**

Dann kannst du denselben Namen auch als AAAA eintragen. Ein falscher verhindert die Zertifikate, lass ihn also weg, wenn du unsicher bist.

## Prüfen

Auf deinem Computer:

```bash
nslookup console.cloud.example.com
```

Die Antwort nennt die Adresse deines Servers, meist nach ein paar Minuten, höchstens nach einem Tag. Warten musst du nicht: Die Installation macht weiter, sobald der Eintrag da ist.

**Dort steht etwas anderes**

- Unter Windows sind die ersten zwei Zeilen dein eigener Router. Sieh darunter bei `Name:` nach.
- Deine Domain steht doppelt da, wie `example.com.example.com`: Lösche sie aus dem Namen des Eintrags.

## Weiter

Eigene Postfächer, jetzt oder später? [Mail vorbereiten](https://get.eigen-platform.com/docs/de/setup/mail.md). Sonst [installieren](https://get.eigen-platform.com/docs/de/setup/install.md).
