> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Eine App die Daten einer anderen nutzen lassen

Lass eine App in einer anderen lesen und schreiben, als die Person, die sie nutzt, und nur für die Gruppen, die du wählst: Die Rechnungs-App liest die Kunden im CRM, nur für den Vertrieb.

Von selbst erreichen Apps einander nicht. Du kannst eine App eine andere nutzen lassen, so wie es der eigene Assistent einer Person tut: als die angemeldete Person, mit deren Rechten in der anderen App, und nur für die Gruppen, die du wählst. Ein Beispiel: Die Rechnungs-App darf die Kunden im CRM lesen, nur für den Vertrieb. Arbeitet jemand aus dem Vertrieb darin, liest sie das CRM als diese Person und sieht nur, was sie dort sehen darf. Für alle anderen bekommt die Rechnungs-App nichts aus dem CRM. Die Plattform selbst liest die Daten nie.

Bevor du anfängst: Du brauchst die Rolle Admin. Die App, die die andere nutzt, braucht ihre eigene Anmeldung mit dem Firmenkonto, und die andere muss Assistenten Tools anbieten (MCP). Fehlt eines davon, sagt es die Seite der App.

## Eine App eine andere nutzen lassen

1. Öffne unter Apps, `https://console.cloud.example.com/apps`, die App, die die andere nutzen soll, und klicke unter **So kommt man hinein** auf **Handelt im Namen von Personen**.
2. Klicke auf **Weitere App nutzen lassen**.
3. Wähle die App und die Gruppen, für die es gilt. Eine Abteilung bringt ihre Teams mit. Wählst du keine Gruppe, gilt es für alle, die beide Apps öffnen dürfen.
4. Klicke auf **Speichern**. Die Änderung unter Änderungen, `https://console.cloud.example.com/changes`, sagt, welche App sie nutzt und für wen.

Ergebnis: Ist die Änderung durch, erreicht die App die andere für diese Personen. Ihre Seite führt sie unter **Andere Apps, im Namen der Person** auf, die Seite der anderen, wer sie nutzt.

Manche Apps aus dem Katalog nennen selbst, mit welchen sie zusammenarbeiten, etwa Eigen ERP mit einem CRM. Auf ihrer Seite steht dann **Noch nicht installiert**, bis du die andere installierst. Ab dann arbeiten beide ohne dein Zutun zusammen.

Du kannst auch auf der Seite der App, die die andere nutzen soll, Ops in deinen Worten bitten, etwa „Lass diese App die Kunden im CRM lesen, nur für den Vertrieb“. Ops macht das mit `setAppTools`, weil du darum gebeten hast. Schlägt es selbst so etwas vor, genehmigst du es.

## Sehen, wer die Daten einer App erreicht

- Klicke auf der Seite Netzwerk, `https://console.cloud.example.com/in-and-out`, auf die App. Unter **Wer sie öffnen darf** steht jede App, die sie für Personen erreicht, mit den Gruppen.
- Auf der Seite der App selbst führt **Handelt im Namen von Personen** die Apps auf, die sie nutzen.

## Wieder wegnehmen

1. Öffne die Seite der App, die die andere nutzt, und dort unter **So kommt man hinein** den Punkt **Handelt im Namen von Personen**.
2. Klicke neben der anderen App auf **Entziehen**.

Ergebnis: Sobald die Änderung läuft, verweigert die Plattform der App jeden Aufruf der anderen. Beide Apps lassen sich weiter nutzen wie bisher.

## Wenn es nicht klappt

- Die App „kann die Werkzeuge anderer Apps nicht nutzen“: Sie meldet Personen über die Anmeldung der Plattform davor an und hat deshalb kein Token von ihnen zum Weitergeben. Bitte den Hersteller um eine Anmeldung mit dem Firmenkonto (OpenID Connect).
- Die App „bietet anderen Apps keine Werkzeuge an“: Sie hat keinen MCP-Server, es gibt also nichts aufzurufen. Frag Ops, ob es einen für sie gibt.
- Die App findet für jemanden nichts in der anderen: Die Person darf die andere App nicht öffnen oder ist in keiner der gewählten Gruppen. Prüfe auf der Seite Netzwerk **Wer sie öffnen darf** für beide.
- Die App braucht die andere, während niemand angemeldet ist, etwa für einen nächtlichen Abgleich: Das geht so nicht. Sie handelt nur für eine angemeldete Person.

## Für alle, die eine App entwickeln

Das Manifestfeld `access.appTools`, der Tausch der Tokens und die Adresse der Tools stehen in der Referenz zum App-Manifest im Repository der Plattform.
