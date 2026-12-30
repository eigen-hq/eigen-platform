> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Website und Mail behalten

Welche DNS-Einträge bleiben, wenn Eigen unter der Domain läuft, die auch Website und Mail nutzen.

Du nimmst einen Teil deiner Domain, etwa `cloud.example.com`? Dann bleiben Website und Mail, wie sie sind. Eins betrifft dich später: Ziehen eure Mailadressen zu Eigen, lies [Zwei Server verschicken Mail](#zwei-server-verschicken-mail).

Bei der ganzen Domain führt `*.example.com` zu Eigen, und damit jeder Name ohne eigenen Eintrag. Geh deine DNS-Einstellungen durch, bevor du den Stern anlegst:

| Eintrag | Was zu tun ist |
|---|---|
| `example.com` | Bleibt. Der Stern gilt nicht dafür |
| `www` | Braucht einen eigenen Eintrag zu deiner Website. Leg ihn an, falls er fehlt |
| Andere Namen, die du nutzt, etwa `shop` | Genauso |
| `mail` | Bleibt, solange deine Mail beim Anbieter bleibt. Zu Eigen führt er nur, wenn Eigen eure Postfächer hostet |
| MX | Bleibt, solange deine Mail beim Anbieter bleibt |

Ein eigener Eintrag geht dem Stern immer vor. Deshalb hält auch ein alter Eintrag `console` oder `auth` diese Seiten von Eigen fern: Lösche ihn oder richte ihn auf deinen Server.

## Zwei Server verschicken Mail

Deine Website verschickt Mail von deiner Domain, und Eigen auch? Dann gehören beide in deinen SPF-Eintrag. Davon gibt es immer nur einen, ergänze also den vorhandenen:

```text
v=spf1 ip4:203.0.113.10 ip4:198.51.100.7 -all
```

Nimm eine Adresse heraus, sobald ihr Server nichts mehr verschickt.

## Die Website später zu Eigen holen

Sie kann bleiben, wo sie ist, so lange du willst. So ziehst du sie um:

1. [Installiere sie als App](https://get.eigen-platform.com/docs/de/guide/own-apps.md) und sieh sie dir unter der Adresse an, die Eigen ihr gibt.
2. [Gib der App deine Domain](https://get.eigen-platform.com/docs/de/guide/app-domain.md), `example.com` und `www.example.com`. Eigen zeigt, welche Einträge du änderst.
3. Kündige das alte Hosting, wenn die neue Website ein paar Tage läuft. Sieh vorher nach, ob dort inzwischen noch Bestellungen oder Nachrichten angekommen sind.
