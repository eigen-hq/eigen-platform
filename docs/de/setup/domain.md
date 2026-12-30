> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Domain verbinden

Ein DNS-Eintrag führt die Console und jede App zu deinem Server.

## Adresse wählen

Eigen legt alle Apps unter eine Domain: `console.cloud.example.com`, `files.cloud.example.com` und so weiter.

| | |
|---|---|
| **Ein Teil deiner Domain**, etwa `cloud.example.com` | Die sichere Wahl. Website und Mail bleiben, wie sie sind |
| **Die ganze Domain**, `example.com` | Kürzer: `console.example.com`. Gut für eine Domain, die sonst nichts nutzt |

Überleg es dir gut: Später ändern heißt, in eine neue Installation umzuziehen. Mailadressen können in beiden Fällen auf `@example.com` enden. Noch unsicher? [Erst ausprobieren](https://get.eigen-platform.com/docs/de/setup/try-first.md).

## Eintrag hinzufügen

Melde dich an, wo du deine Domain verwaltest, öffne die DNS-Einstellungen und trage ein:

| Typ | Name | Wert |
|---|---|---|
| A | `*.cloud.example.com` | `203.0.113.10` |

Der Stern steht für jede App, die du installierst.

- Manche Anbieter hängen die Domain selbst an. Dann ist der Name nur `*.cloud`, bei der ganzen Domain nur `*`.
- Stell den Eintrag bei Cloudflare auf **Nur DNS** (graue Wolke).
- Hat dein Server eine IPv6-Adresse? Dann kannst du denselben Namen auch als AAAA eintragen. Ein falscher AAAA-Eintrag verhindert die Zertifikate, lass ihn also weg, wenn du unsicher bist.

> [!WARNING]
> Du nimmst die ganze Domain? `*.example.com` gilt auch für jeden Namen ohne eigenen Eintrag. Laufen dort schon Website oder Mail, gib `www` und den anderen vorher eigene Einträge. `example.com` selbst bleibt unberührt. [Alle Einträge im Einzelnen](https://get.eigen-platform.com/docs/de/setup/website.md).
>
> `mail` ist besonders. Soll Eigen eure Postfächer hosten, muss `mail.example.com` zum neuen Server führen. Nutzt dein Mailanbieter diesen Namen heute schon? Dann nimm `cloud.example.com`.

## Prüfen

```bash
nslookup console.cloud.example.com
```

Die Antwort nennt die Adresse deines Servers, meist nach wenigen Minuten. Warten musst du nicht: Die Installation zeigt den Eintrag noch einmal und macht weiter, sobald er da ist.
