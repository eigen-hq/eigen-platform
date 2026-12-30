> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Deine eigene Mail-Domain nutzen

Bring die Adressen in deinem Team auf die Domain deiner Firma, etwa anna@example.com, und lass Apps von dort senden.

Mailadressen auf der Plattform enden auf ihre technische Domain, etwa `jane@cloud.example.com`. Zieh mit ihnen auf die Domain deiner Firma um, etwa `jane@example.com`. Apps, die Mails verschicken, ziehen mit.

Ist deine Firma heute bei Microsoft 365 oder Google Workspace, fang nicht hier an: [Von Microsoft 365 oder Google Workspace umziehen](https://get.eigen-platform.com/docs/de/guide/move-your-company.md). Dabei kommen auch die Postfächer mit, und die Domain wechselt im richtigen Moment.

Bevor du anfängst: Du brauchst die Rolle Admin, den eigenen Mailserver der Plattform ([Den Mailversand einrichten](https://get.eigen-platform.com/docs/de/guide/mail.md)) und Zugriff auf das DNS deiner Domain. Sag zuerst dem Team Bescheid: Nach dem Wechsel brauchen die Mailprogramme die neue Adresse als Anmeldename.

## Mit der Mail auf deine Domain umziehen

1. Öffne Mail, `https://console.cloud.example.com/mail`, klicke auf **Adresse und Versand** und neben **Deine eigene Domain** auf **Einrichten**.
2. Gib deine Domain ein, etwa `example.com`, und klicke auf **Prüfen**.
3. Trag jeden Eintrag, bei dem **Fehlt** steht, mit dem gezeigten Wert bei deinem Domain-Anbieter ein: DKIM, SPF und DMARC. Klicke wieder auf **Prüfen**, bis die Console sagt, dass die Domain nachweislich dir gehört.
4. Sieh dir die aufgeführten Personen an. Gib allen unter **Mails kämen im falschen Postfach an** eine andere Adresse oder ihr eigenes Postfach: Der Wechsel wartet darauf. Erstelle für alle unter **Noch kein Postfach hier** eines, sonst kommen Mails an sie zurück.
5. Klicke auf **Zu … wechseln**. Die Seite sagt zuerst, was passieren wird. Mail von außen geht noch zum bisherigen Anbieter.
6. Ersetze gleich danach den MX-Eintrag deiner Domain durch den, den die Console zeigt. Lösche die alten, sonst kommt Mail mal hier, mal dort an. Nicht vor dem Wechsel: Bis dahin lehnt die Plattform Mail an diese Domain ab.

Ergebnis: Nach etwa einer Minute sind jedes Postfach, der Absender der Plattform `cell@example.com` und die Adressen der Apps auf `@example.com`. Alle melden sich in ihren Mailprogrammen mit der neuen Adresse und demselben Mail-Passwort an: Sie ändern in jedem Gerät Anmeldename und Adresse oder legen ein neues Konto an. Mail an die alten Adressen wird ab dann abgelehnt. Ein, zwei Tage lang kann noch Mail beim bisherigen Anbieter ankommen, sieh also auch dort nach, bevor du kündigst.

## Zurückgehen

Klicke auf **Adresse und Versand**, neben deiner Domain auf **Ändern** und dann auf **Zurück zu** `cloud.example.com`. Dafür braucht es keinen DNS-Eintrag, und alles zieht genauso zurück.

## Gut zu wissen

- Eine Plattform hat immer eine Mail-Domain: Alle Postfächer ziehen zusammen um, auch geteilte, und eine zweite Domain oder ein Zweitname für eine Person geht nicht. Für eine Adresse, die mehrere beantworten, etwa `contact@`, erstelle ein geteiltes Postfach ([Postfächer einrichten](https://get.eigen-platform.com/docs/de/guide/mailboxes.md)).
- Eine App, die Mails verschickt, etwa ein Wiki mit Benachrichtigungen, bekommt einen eigenen Zugang zum Mailserver der Plattform, du gibst also kein Passwort weiter. Auf ihrer Seite steht unter **Mail**, als wer sie sendet, etwa `wiki@example.com`. Mail an diese Adresse wird abgelehnt. Eine App, die Mails beantwortet, bekommt stattdessen ein geteiltes Postfach ([Postfächer einrichten](https://get.eigen-platform.com/docs/de/guide/mailboxes.md)).

Tipp: Bitte die Agenten „Zieh mit unserer Mail auf example.com um“. Sie sagen dir, welche Einträge fehlen, und schlagen den Wechsel vor, sobald die Domain nachgewiesen ist und keine Mail im falschen Postfach ankäme. Du genehmigst ihn und trägst die DNS-Einträge selbst ein.

## Wenn es nicht klappt

- **Zu … wechseln** ist gesperrt: Die Domain ist noch nicht nachgewiesen (der DKIM-Eintrag antwortet nicht, oder das DNS hat ihn noch nicht verteilt: Warte und klicke wieder auf **Prüfen**), oder Mails von jemandem kämen im falschen Postfach an.
- Der Wechsel scheitert, weil zuerst der TXT-Eintrag fehlt: Die Plattform sieht den DKIM-Eintrag noch nicht.
- Mail an die Domain kommt nach dem Wechsel nicht an: MX ist nicht gesetzt oder nennt noch den alten Anbieter, oder die Ports 25, 465 und 993 sind geschlossen ([Postfächer einrichten](https://get.eigen-platform.com/docs/de/guide/mailboxes.md)).
- Mails der Plattform landen im Spam: SPF, DKIM oder DMARC der neuen Domain fehlt, **Zustellung** sagt, welcher. In einem älteren SPF-Eintrag fehlt vielleicht die Adresse der Plattform.
- Mailprogramme können sich nach dem Wechsel nicht anmelden: Sie nutzen noch die alte Adresse als Anmeldenamen. Ändere sie auf die neue.
- Eine Warnung, dass die MTA-STS-Richtlinie deiner Domain andere Server nennt: Die des alten Anbieters ist noch veröffentlicht. Ändere ihre `mx`-Zeilen oder entferne sie, sonst lehnen Absender, die sich daran halten, die Mail ab.
- Die Mail einer App kommt nicht an: Öffne auf ihrer Seite **Mail**. Bei einem gescheiterten Zugang steht dort, welcher Schritt es war und dass die Plattform es wieder versucht. Prüfe unter **Zustellung**, ob der Mailserver gesund ist.

## Details

- Die Domain: ein Name mit Punkt, in Kleinbuchstaben, keine Adresse. **Nicht geprüft** heißt, das DNS hat nicht geantwortet.
- DKIM: TXT bei `<selector>._domainkey.example.com` mit dem öffentlichen Schlüssel der Plattform. Er weist nach, dass die Domain dir gehört, und ist der eine Eintrag, auf den der Wechsel wartet. Bis er antwortet, bittet dich die Console, ihn zuerst einzutragen.
- SPF: TXT bei `example.com`, `v=spf1 ip4:<the server's address> -all`. Viele Domains haben schon einen: Ergänze darin `ip4:<address>`, ein zweiter macht beide ungültig.
- DMARC: TXT bei `_dmarc.example.com`, `v=DMARC1; p=quarantine`.
- MX: bei `example.com`, `10 mail.cloud.example.com`. Bis er gesetzt ist, sagt die Console, dass Mails „woandershin gehen, bis der MX-Eintrag mail.cloud.example.com nennt“.
- Der Server heißt weiter `mail.cloud.example.com`, seine A- und PTR-Einträge und sein Zertifikat ändern sich also nicht.
- **Mails kämen im falschen Postfach an**: Der Wechsel würde Mails von jemandem in ein fremdes Postfach legen, etwa `anna@example.com` der Person `anna.smith`, während das Postfach `anna` einer anderen gehört, oder es ist eine Adresse, von der eine App sendet. Eine App bekommt nie die Adresse einer Person.
- Mit umziehen auch die Zugänge der Mailprogramme und die Listen `postmaster@` und `abuse@`. Einladungen und die Prüfung der Zustellung folgen der neuen Domain.
- Eine App verlangt Mail mit `needs.mail` in ihrem Manifest und bekommt den Zugang `<app>@` der Mail-Domain. **Anmeldename** auf ihrer Seite zeigt den Server (nur innerhalb der Plattform), den Benutzer und wo das Passwort liegt.
- Der Absender einer App muss genau ihre eigene Adresse sein. Ihre Mails werden mit DKIM für die Mail-Domain signiert oder gehen über den anderen Server, wenn einer festgelegt ist.
- Bis eine App einen Zugang hat, wartet sie und sagt, warum (**Wartet**), etwa ohne den eigenen Mailserver, oder wenn ein Postfach oder ein reservierter Name wie `postmaster` ihren Namen hat. Persönliche Apps und Kopien starten, verschicken aber nichts („Verschickt keine Mails“). Entfernst du die App oder `needs.mail`, verschwinden ihr Konto und ihre Mails.
- Agenten lesen den Stand der Domain mit `getMailDomain`, schlagen den Wechsel mit `setMailDomain` vor, den eine Person genehmigt, und bestätigen ihn mit `getMail`. DNS-Einträge können sie nicht hinzufügen.
