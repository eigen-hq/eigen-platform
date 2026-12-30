> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Warnungen per Mail oder Chat bekommen

Leg fest, wer von Problemen erfährt und auf welchem Weg, und lass die Plattform von außen überwachen.

Braucht etwas einen Menschen, sagt es die Plattform den Admins einmal je Vorfall, nie als Flut, und wieder nur, wenn es schlimmer wird oder Wochen dauert: per Mail, und im Chat, wenn du einen Kanal hinzufügst. Nimm auch einen Dienst dazu, der von außen überwacht, denn eine ausgefallene Plattform kann dich nicht warnen.

## Warnungen per Mail bekommen

1. Richte die Mail der Plattform ein ([Den Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md)).
2. Sorge dafür, dass jeder Admin unter Team eine Mailadresse hat. Die eigene ändert jeder in den Einstellungen unter **Wo ich dich erreiche** ([Den Agenten sagen, wie du es magst](https://get.eigen-platform.com/docs/de/guide/agents-and-you.md)). Hat ein Admin ein Postfach auf der Plattform und keine andere Adresse, kommen die Warnungen dorthin.

Ergebnis: Jeder Admin mit einer Mailadresse bekommt eine Mail, wenn eine App oder die Plattform Aufmerksamkeit braucht, eine Änderung gescheitert ist, eine Warnung einen Menschen braucht, ein Server sich selbst neu gestartet hat oder etwas Sicherheitsrelevantes geschah, etwa ein Admin dazukam oder ging.

Jede Mail und Nachricht ist gleich aufgebaut: was passiert ist, was es für dein Team heißt, was die Plattform schon getan hat und was dir bleibt, mit einem Knopf zur richtigen Seite. Was nur für die Technik wichtig ist, steht klein am Ende.

## Warnungen in den Chat schicken

1. Öffne die Einstellungen, `https://console.cloud.example.com/me`, klicke auf **Wo ich dich erreiche** und dann auf **Kanäle**.
2. Klicke auf **Kanal hinzufügen**.
3. Gib ihm einen **Namen** aus Kleinbuchstaben, Ziffern und Bindestrichen, etwa `ops-chat`.
4. Füge die Adresse des Dienstes unter **Webhook oder Adresse des Dienstes** ein: bei Slack, Discord, Google Chat, Microsoft Teams (ein Workflow) und ntfy.sh die Webhook-Adresse genau so, wie der Dienst sie nennt. Andere Dienste stehen unter Details.
5. Klicke auf **Testen und speichern**.

Ergebnis: Die Plattform schickt zuerst eine Testnachricht und speichert den Kanal nur, wenn sie ankommt. Ab dann gehen dieselben Warnungen in den Kanal wie an die Mail der Admins.

## Die Plattform von außen überwachen

Eine Seite auf der Plattform kann dir nicht sagen, dass die Plattform ausgefallen ist.

Sie ruft jede Minute einen Dienst außerhalb auf, und der warnt dich, wenn die Aufrufe ausbleiben:

1. Leg in einem Dienst wie healthchecks.io oder Better Stack, oder in einem Uptime Kuma auf einem Computer außerhalb dieser Plattform, eine Prüfung an, die auf einen Aufruf wartet (dort heißt sie Check, Heartbeat oder Push-Monitor). Lass sie 15 Minuten warten, weil es bei einem Update der Plattform eine Weile still ist. Kopiere ihre Adresse.
2. Öffne die Einstellungen, `https://console.cloud.example.com/me`, klicke auf **Wo ich dich erreiche** und dann auf **Kanäle**.
3. Klicke unter **Wenn ich verstumme** auf **Ping-Adresse hinzufügen** und füge sie ein.
4. Klicke auf **Einmal aufrufen und speichern**.

Ergebnis: Der Dienst warnt dich, wenn Strom, Server oder Internet der Plattform weg sind oder sie sich nicht mehr selbst prüft. Außer dem Aufruf schickt sie nichts.

Oder umgekehrt, der Dienst fragt die Plattform. Das geht nur, wenn sie aus dem Internet erreichbar ist:

1. Leg in einem Dienst zur Überwachung (UptimeRobot, Better Stack oder ein eigenes Skript) eine Prüfung von `https://api.cloud.example.com/v0/health/public` an.
2. Lass dich bei HTTP 503 oder ohne Antwort warnen.

Ergebnis: Der Dienst warnt dich, wenn die Plattform ausgefallen ist und es selbst nicht kann. Die Adresse braucht keine Anmeldung und antwortet mit einem Wort, sie darf also öffentlich bleiben.

## Gut zu wissen

- Ein Agent sieht sich jede Warnung zuerst an. Eine Mail bekommst du, wenn er dich etwas fragt oder um ein Recht bittet, dir ein To-do oder eine Änderung zum Genehmigen hinlegt oder nicht weiterkommt, wenn die App nicht mehr antwortet, wenn nach einer Stunde kein Agent fertig war (macht dein eigener Assistent die Arbeit der Agenten: bei seinem nächsten Besuch, höchstens nach einem Tag), und wenn die Warnung einen Tag später noch da ist. Was er selbst gelöst hat, steht auf Start, nicht in deinen Mails.
- Was anhält, kommt einmal in der Woche wieder, tagsüber und in einer Mail, solange deine Daten oder der Weg zur Plattform gefährdet sind: Backups oder ein Backup-Ziel, die nicht funktionieren, ein Zertifikat, das niemand erneuert, eine Adresse, die der Namensdienst nicht übernimmt, eine Festplatte über 75 Prozent. Dabei steht, seit wann. Was schlimmer wird und einige Minuten so bleibt, wartet nicht darauf: ein abgelaufenes Zertifikat, eine Festplatte über 75 oder 90 Prozent, kein Platz mehr für Dateien der Apps, ein Backup-Ziel, das so lange ausfällt, dass die Plattform nicht mehr jede Änderung dafür sammelt. Nachts kommt nur, was Daten gefährdet.
- „Deine Plattform kümmert sich nicht mehr um sich selbst“: Der Teil, der prüft, repariert, sichert und aktualisiert, hat 12 Minuten lang keine Prüfung abgeschlossen. Deine Apps laufen weiter. Starte den ersten Server der Plattform neu, das hilft am häufigsten. Du hörst noch einmal davon, wenn es zehn Minuten lang wieder geklappt hat. Ein Update der Plattform oder geplante Wartung an einem Server löst diese Mail nicht aus.
- Einmal am Tag bekommen die Admins eine Mail mit den Änderungen, die Agenten selbst gemacht haben. An einem ruhigen Tag kommt keine.
- In der Ruhezeit eines Admins (18:00 bis 08:00, wenn in den Einstellungen nichts anderes steht) wartet eine Warnung, die warten kann, in der Console statt per Mail. Ein Notfall kommt zu jeder Stunde: Die Plattform selbst braucht Aufmerksamkeit, ein Server fällt aus, Schadsoftware wird gefunden, oder eine App verstößt gegen ihre Regeln ([Den Agenten sagen, wie du es magst](https://get.eigen-platform.com/docs/de/guide/agents-and-you.md)).
- Über eine App, die wegen eines schädlichen Pakets vom Netz getrennt wurde, kommt sofort eine Mail, mit dem, was zu tun ist ([Was bei einem schädlichen Paket zu tun ist](https://get.eigen-platform.com/docs/de/guide/malware.md)).
- Mails zu Budgets gehen an die Person, die es betrifft ([Budgets für KI festlegen](https://get.eigen-platform.com/docs/de/guide/budget.md)).
- Mail und jeder Kanal stehen für sich: Fällt einer aus, sagen es dir die anderen, und er bekommt das Verpasste nach, sobald er wieder geht, bis zu einer Woche lang. Die Plattform versucht es nach einer Minute wieder, dann immer seltener, mindestens einmal am Tag. **Test senden** bei einem Kanal, oder die Mail-Einstellungen zu speichern, bringt es innerhalb einer Minute. Was spät kommt, sagt es, und mehrere Nachrichten kommen als eine Liste. Die Adressen der Admins merkt sich die Plattform, sie erreicht dich also auch, während die Anmeldung ausgefallen ist. Niemand bekommt dieselbe Warnung zweimal auf demselben Weg.
- Ohne Mail und ohne Kanal bleibt dir nur die Console. Richtest du etwas davon ein, während etwas nicht stimmt, erfährst du auch das.

## Wenn es nicht klappt

- Eine Warnung erreicht dich nicht: Prüfe der Reihe nach, ob das Konto eine Mailadresse hat (Team), ob gerade deine Ruhezeit ist (Einstellungen), ob der Mailserver funktioniert (Mail, **Versand** und **Zustellung**), ob **Test senden** beim Kanal ankommt, und was die Zeile unter dem Befund dazu sagt, wer Bescheid bekam.
- „kein Admin hat eine Mailadresse“ unter einem Befund: Gib mindestens einem Admin eine Mailadresse oder ein Postfach.
- „Ein Admin bekommt keine Mails von der Plattform“: Der Mailserver lehnt die Adresse dieser Person ab oder hat sie einen Tag lang vertröstet, etwa bei einer vertippten Domain. Die anderen Admins haben die Mail bekommen, diese Person nicht. Berichtige die Adresse unter Team. Die Warnung verschwindet, sobald eine Mail durchkommt oder die Adresse eine andere ist.
- „Der Kanal ... nimmt keine Nachrichten der Plattform an“ oder „Der Mailserver nimmt keine Mails der Plattform an“: Dort kam einen Tag lang nichts durch. Die anderen Wege haben es dir gesagt. Schick dem Kanal einen Test, oder füge ihn mit einer neuen Adresse des Dienstes neu hinzu. Beim Mailserver sieh dir unter Mail Zugang und Adresse an. Was gewartet hat, kommt danach innerhalb einer Minute.
- Warnungen gehen an eine alte oder private Adresse: Ändere sie in den Einstellungen unter **Wo ich dich erreiche**.
- Der Kanal wird nicht gespeichert: Die Testnachricht kam nicht an. Prüfe die Adresse. Ein Kanal erreicht nur Dienste im Internet, nie einen auf der Plattform.

## Details

- Andere Dienste: Jeder mit einem Webhook nimmt seine https-Adresse und bekommt Titel und Nachricht als JSON. Telegram: `telegram://BOT_TOKEN@telegram?chats=@channel`. Matrix: `matrix://USER:PASSWORD@HOST?rooms=!ROOM:HOST`. Mattermost: `mattermost://HOST/WEBHOOK_TOKEN`. ntfy auf dem eigenen Server: `ntfy://HOST/TOPIC`. Gotify: `gotify://HOST/APP_TOKEN`. Pushover: `pushover://shoutrrr:API_TOKEN@USER_KEY/`. PagerDuty: `pagerduty:///INTEGRATION_KEY`. Auch dabei: Rocket.Chat, Zulip, Pushbullet, Signal, Opsgenie, IFTTT.
- Die Adresse enthält das Token des Dienstes. Die Plattform behält sie deshalb als Geheimnis und zeigt sie nie wieder. **Test senden** probiert einen Kanal später aus, **Entfernen** löscht ihn. Skripte nutzen `listChannels`, `setChannel`, `testChannel` und `removeChannel`.
- Eine Mail zur Sicherheit nennt, wer es war, eine Person oder ein Agent. Auch ein zurückgesetzter zweiter Faktor zählt. Was du selbst getan hast, kommt nicht als Mail an dich, und was mit deinem eigenen Konto geschah, spricht dich direkt an. Über jeden Neustart, den ein Server selbst auslöst, kommt eine Mail. Ohne Mailserver gehen Warnungen nur in die Kanäle.
- Die Ping-Adresse bleibt ein Geheimnis und wird nie wieder gezeigt: Wer sie kennt, könnte eine ausgefallene Plattform lebendig aussehen lassen. Die Plattform ruft sie nach jeder Prüfung ihrer selbst mit einem einfachen GET auf, und nur im Internet, nie im eigenen Netz. Die Seite sagt, wann der Dienst zuletzt von ihr gehört hat, und was zurückkam, wenn nicht. Beende nach **Entfernen** die Prüfung auch beim Dienst. Skripte nutzen `getPingAddress`, `setPingAddress` und `removePingAddress`.
- Die tägliche Mail führt jede Änderung auf: was mit welcher App geschah, durch welchen Agenten, wann und warum und wie es ausging, mit einem Link zu allen. Sie kommt nur per Mail, nie in einen Kanal.
- Die öffentliche Adresse antwortet mit `ok` (gesund), `planned` (geplante Wartung an einem Server erklärt einen Fehler, der erst nach ihrem Ende zählt; [Wartung an einem Server planen](https://get.eigen-platform.com/docs/de/guide/planned-work.md)) oder `degraded` (unter den Apps ist ein Problem bestätigt), alle drei mit HTTP 200, oder mit `down` und HTTP 503, wenn die Plattform sich nicht mehr selbst prüft. Gar keine Antwort heißt, dass sie, ihre Adresse oder das Netz dorthin ausgefallen ist: Werte es als Ausfall. Der Aufruf heißt `publicHealth`.
