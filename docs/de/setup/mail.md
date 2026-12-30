> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Mail vorbereiten

Reverse DNS und Port 25: was das ist, ob du es brauchst und wo du es bei deinem Anbieter findest.

## Brauchst du das?

| Was du willst | |
|---|---|
| Postfächer wie `anna@example.com` auf dem eigenen Server | Ja, mach beide Schritte |
| Mail bleibt bei Microsoft, Google oder einem anderen Anbieter | Nein. [Weiter mit der Domain](https://get.eigen-platform.com/docs/de/setup/domain.md) |
| Noch unklar | Überspring es. Du kannst es jederzeit nachholen |

Alles andere geht auch ohne: Apps, Anmeldung, Zertifikate. Einladungen und Warnungen kann Eigen über ein Postfach verschicken, das du schon hast.

## Warum Mail mehr braucht als eine Website

Jeder kann einen Server mieten und in deinem Namen Mails verschicken. Deshalb prüfen Gmail und Outlook, wer da sendet, bevor sie eine Mail annehmen:

1. Dein Server verbindet sich und sagt: „Ich bin `mail.cloud.example.com`.“
2. Die Gegenseite schlägt seine Adresse nach. Welcher Name gehört zu `203.0.113.10`?
3. Passt der Name, kommt die Mail an. Passt er nicht, landet sie im Spam oder wird abgelehnt.

Normales DNS führt vom Namen zur Adresse. Diese Abfrage geht andersherum, von der Adresse zum Namen. Daher heißt sie **Reverse DNS** (auch rDNS oder PTR-Eintrag). Dort steht der Name des Mailservers, weil nur Mailserver so geprüft werden. Browser fragen das nie ab.

Die Adresse gehört deinem Serveranbieter. Deshalb trägst du das dort ein, **nicht da, wo du die Domain gekauft hast**.

## 1. Reverse DNS setzen

Setze beim Serveranbieter den Reverse DNS der **IPv4-Adresse** auf:

```text
mail.cloud.example.com
```

Das ist `mail.` und die Domain, unter der du Eigen installierst. IPv6 braucht keinen.

| Anbieter | Wo |
|---|---|
| Hetzner Cloud | Dein Server, **Networking**, die IPv4-Adresse ([Hilfe](https://docs.hetzner.com/de/cloud/servers/cloud-server-rdns)) |
| netcup | [Server Control Panel](https://www.servercontrolpanel.de), dein Server, **Netzwerk**, **Reverse-DNS** bei der IPv4-Adresse, dann speichern ([Hilfe](https://www.netcup.com/de/helpcenter/dokumentation/server/netzwerk)) |
| IONOS | Cloud Panel, **Öffentliche IP**, die Adresse, der Stift neben **Reverse DNS** ([Hilfe](https://www.ionos.de/hilfe/server-cloud-infrastructure/ip-adressen/uebersicht-oeffentliche-ip/)) |
| OVHcloud | **Network**, **Öffentliche IP-Adressen**, die Adresse, **Reverse DNS**. [Verbinde zuerst die Domain](https://get.eigen-platform.com/docs/de/setup/domain.md), OVH prüft sie ([Hilfe](https://docs.ovhcloud.com/de/guides/bare-metal-cloud/virtual-private-servers/configuring-reverse-dns)) |
| Contabo | Kundenbereich, **Reverse DNS Management**, der Stift neben der Adresse ([Hilfe](https://contabo.freshdesk.com/en/support/solutions/articles/103000336144-dns-and-rdns-managment-with-contabo)) |
| Andere | Such bei der IP-Adresse nach „Reverse DNS“, „rDNS“ oder „PTR“, oder frag den Support |

Prüfe es auf deinem Computer. Bis der neue Name erscheint, kann es etwas dauern:

```bash
nslookup 203.0.113.10
```

Die Antwort nennt `mail.cloud.example.com`.

## 2. Port 25 öffnen

Mailserver sprechen über Port 25 miteinander. Viele Anbieter sperren ihn für ausgehende Mail, bis du fragst. So halten sie Spammer fern.

| Anbieter | Was zu tun ist |
|---|---|
| Hetzner Cloud | Gesperrt. Beantragen kannst du ihn nach einem Monat und der ersten bezahlten Rechnung ([Hilfe](https://docs.hetzner.com/cloud/servers/faq/#why-can-i-not-send-any-mails-from-my-server)) |
| netcup | Server Control Panel, **Firewall**, die Policy **netcup Mail block** löschen, speichern ([Hilfe](https://www.netcup.com/de/helpcenter/dokumentation/server/firewall)) |
| IONOS | Gesperrt. Ruf den Support an. Er will vorher Reverse DNS und einen SPF-Eintrag sehen ([Hilfe](https://www.ionos.de/hilfe/server-cloud-infrastructure/firewall-richtlinien/port-25-fuer-den-e-mail-versand-freischalten/)) |
| Andere | Führe die Prüfung unten aus. Steht dort closed, frag den Support |

Prüfe es auf dem Server:

```bash
timeout 5 bash -c '</dev/tcp/gmail-smtp-in.l.google.com/25' 2>/dev/null && echo open || echo closed
```

Noch gesperrt? Installiere trotzdem. Bis er offen ist, kann Eigen über ein Postfach verschicken, das du schon hast.

## Später in der Console

SPF, DKIM, DMARC und MX kommen nach der Installation. Die Console zeigt jeden Eintrag mit seinem genauen Wert: [Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md).
