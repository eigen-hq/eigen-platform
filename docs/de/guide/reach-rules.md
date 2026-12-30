> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Festlegen, wer eine App erreicht und womit sie sich verbindet

Regeln in deinen Worten: eine App nur aus euren Büros öffnen, den Server eines Partners an einen Port lassen, eine App auf die wenigen nötigen Dienste begrenzen, ein Land aussperren, einen Pfad nur für bestimmte Orte öffnen.

Für jede App ist festgelegt, von wo sie sich öffnet ([Festlegen, wer eine App öffnen darf](https://get.eigen-platform.com/docs/de/guide/access.md)), und sie erreicht, was sie braucht. Reicht das nicht, gib der App eine eigene Tür: Wähle, wer hineinkommt, oder sag es in deinen Worten, und ein Agent macht Regeln daraus, an die sich die Plattform hält. Ohne Regeln funktioniert eine App wie bisher.

Bevor du anfängst: Du brauchst die Rolle Admin. Für Orte wie eure Büros halte deren Internetadressen bereit (sie stehen im Vertrag eures Internetanbieters oder im Router).

## Gib deinen Orten zuerst Namen

Ein Ort ist ein Name für eine Liste von Adressen: „Büro Berlin“, „Steuerberatung“, „Partner Acme“. Regeln nennen Orte. Wechselt ein Büro den Anbieter, änderst du den Ort einmal, und jede App folgt.

1. Öffne unter Apps, `https://console.cloud.example.com/apps`, die Seite einer App. Klicke unter **So kommt man hinein** auf **Von wo** und dann auf **Orte**.
2. Klicke auf **Ort hinzufügen**, gib ihm einen Namen und seine Adressen, eine pro Zeile.
3. Klicke auf **Speichern**.

Ergebnis: Die Regeln jeder App können ihn nennen. Bei jedem Ort steht, welche Apps es tun. Einer, den eine Regel nennt, lässt sich nicht entfernen. Oder bitte einen Agenten: „Leg den Ort Büro Berlin mit 203.0.113.0/28 an.“ Er schlägt den Ort vor, und du genehmigst ihn in der Aufgabe.

## Die Tür ansehen und ändern

1. Öffne die Seite der App und klicke unter **So kommt man hinein** auf **Von wo**. Das Bild zeigt, woher Besucher kommen, jeden Ort, jedes Land und den Rest der Welt, und an der Mauer, ob sie hineinkommen, sich erst anmelden oder draußen bleiben. Eine App mit Ports oder Regeln für einen Teil hat dafür je ein eigenes Bild.
2. Wähle unter **Zugriff testen** eine Person und einen Ort: Käme Lea aus Frankreich hinein? Die Plattform antwortet mit Ja oder Nein, und **Warum?** zeigt die Regel, die entscheidet. An die App wird nichts geschickt.
3. Wähle, was du ändern willst, etwa nur aus bestimmten Ländern, nur für bestimmte Personen, nur aus einem Büro oder **Jemanden blockieren**, und klicke auf **Regel speichern**. Wohin sich die App selbst verbindet, regeln **Nur zu bestimmten Servern** und **Nie zu bestimmten Zielen**.
4. Das Bild zeigt jetzt als Entwurf, wie es wäre. Teste noch einmal und klicke dann auf **Speichern** oder auf **Abbrechen**.

Ergebnis: Die neuen Regeln gelten sofort. Machst du die Änderung unter Änderungen, `https://console.cloud.example.com/changes`, rückgängig, ist die Tür wieder wie zuvor.

Auditoren sehen die Tür und dürfen sie testen, ändern können sie nur Admins. Eine persönliche App hat keine: Nur die Person, der sie gehört, öffnet sie.

## In deinen Worten

Schreib es unter das Bild und klicke auf **Regeln daraus machen**, oder sag es irgendwo einem Agenten. Einige Beispiele und was dann passiert:

- „Die Lohn-App öffnet sich nur aus unserem Büro und dem der Steuerberatung.“ Alle anderen werden abgewiesen, bevor die App antwortet.
- „Der Server unseres Partners erreicht den API-Port des CRM, sonst niemand.“ Der Port nimmt nur Verbindungen von den Adressen des Partners an. Die App läuft dann auf dem ersten Server, denn der sieht, wer sich verbindet.
- „Das CRM darf nur mit seinem Mailanbieter und seinem Zahlungsanbieter sprechen.“ Es erreicht deren Adressen auf ihren Ports und sonst nichts im Internet und in den anderen Apps. Dienste der Plattform, die es braucht, bleiben.
- „Mach das Wiki für alle zu außer für unsere zwei Büros, und lass /public für alle offen.“ Der Agent schreibt die Regeln, prüft jeden Fall mit der Plattform (käme jemand aus einem Café an /docs? und an /public?), zeigt dir die Antworten und wendet sie an.
- „Wer nicht im Büro ist, meldet sich zuerst an.“ Aus dem Büro geht es direkt hinein, alle anderen sehen die Anmeldung der Plattform.
- „Höchstens 20 Anfragen pro Minute für Besucher außerhalb unserer Büros.“ Danach lesen sie, dass sie warten sollen.
- „Sperr alle aus Land X, außer unseren Partner dort.“ Besucher mit Adressen, die in X registriert sind, lesen, dass die Seite aus ihrem Land nicht erreichbar ist. Der Partner kommt hinein.
- „Der Shop öffnet sich nur für Besucher aus Deutschland, Österreich und der Schweiz.“
- „Das CRM darf nur mit api.stripe.com und smtp.example.com von unserem Mailanbieter sprechen.“ Es erreicht diese Server und sonst nichts außerhalb.

Eine Regel, die nur aussperrt oder eine App von Zielen fernhält, gilt von selbst, wenn ein Agent sie setzt. Eine, die mehr Personen hineinlässt oder eine App mehr erreichen lässt, wartet unter Änderungen, `https://console.cloud.example.com/changes`, auf einen Admin. „Nur aus dem Büro“ bei einer App hinter der Anmeldung der Plattform ist so eine Regel: Aus dem Büro geht es dann ohne Anmeldung hinein. Soll die Anmeldung bleiben, sag „nur aus dem Büro, angemeldet“, das gilt von selbst. Jede Änderung steht im Änderungsverlauf und lässt sich rückgängig machen wie jede andere.

## Begrenzen, wie viel

Unter **Von wo** stehen bei **Wie viel** zwei Dinge für die App:

- Was ein Besucher darf: Klicke auf **Limit hinzufügen** und gib an, für welchen Teil (`/` ist die ganze App), wie viele Anfragen pro Minute oder Tag und wie groß ein Upload sein darf. Klicke auf **Hinzufügen** und dann auf **Speichern**.
- Wie schnell sie ins Internet sendet, alle Besucher zusammen. Eine Auswahl ist eine Änderung, die auf Genehmigung wartet.

## Wenn es zu viel wird

Kommen viel zu viele Besucher oder Crawler auf einmal, öffne unter **Von wo** den Punkt **Wenn es zu viel wird**, wähle, wie lange, und klicke auf **Alle Besucher prüfen**. Jeder Browser löst dann eine kleine Rechenaufgabe, bevor er hineinkommt, was man kaum bemerkt. Es gilt sofort und endet von selbst, mit **Prüfung beenden** früher. Solange es läuft, steht es auf der Seite der App. Bei einer Flut schaltet die Plattform es selbst ein ([Wie sich die Plattform schützt](https://get.eigen-platform.com/docs/de/guide/protection.md)).

## Wie die Regeln entscheiden

1. Eine Regel, die jemanden aussperrt, gewinnt immer, auch für jeden Pfad unter ihrem eigenen. Eine Regel für /admin gilt auch für /Admin und jede andere Schreibweise.
2. Von den Regeln, die hineinlassen, zählen nur die des genauesten Pfads oder Ports: Für /public entscheidet die Regel für /public, für den Rest die für das ganze Wiki. Passt eine davon, kommt der Besucher hinein, passt keine, bleibt er draußen.
3. Ohne Regeln, die hineinlassen, entscheidet, von wo sich die App öffnet, und nach außen, was sie braucht.
4. Limits und Besucherprüfung kommen dazu.

Eine Regel nach Land gilt für die Adressen, die dort registriert sind: „nur aus Deutschland“ heißt nur Adressen, die in Deutschland registriert sind. Das ist der Ort, an dem das Netz der Adresse registriert ist, nicht der, an dem die Person sitzt. Jemand im Ausland mit VPN oder der Server einer deutschen Firma bei einem Cloud-Anbieter, der in einem anderen Land registriert ist, zählt zu diesem Land. Die Plattform schlägt Adressen in freien Daten nach (IPtoASN), die sie nur holt, solange eine Regel ein Land nennt, und einmal am Tag prüft. Das steht auch auf der Seite, die ein nach Land abgewiesener Besucher liest. Eine Adresse ohne bekanntes Land bleibt bei „nur aus Deutschland“ draußen und kommt bei „alle außer Land X“ hinein. Ein Land lässt hinein oder sperrt aus. Wie jemand hineinkommt (Anmeldung, Gruppen, Limits), entscheiden Ort, Adresse oder Gruppe.

Eine App mit Regeln nach Servernamen bekommt ein eigenes kleines Relay: Fragt sie nach so einem Namen, wird sie zum Relay geschickt, und das reicht die Verbindung nur an die genannten Server weiter. Das geht bei Verbindungen, die verschlüsselt beginnen (HTTPS, IMAPS auf 993, SMTPS auf 465), nicht bei solchen, die im Klartext beginnen (SMTP auf 587, IMAP auf 143). Nenne dafür die Adressen des Anbieters oder seinen verschlüsselten Port.

Was zur Plattform selbst gehört, gilt als an jedem Ort und passiert jede Sperre und jedes Limit: ihre eigenen Prüfungen und die Geräte in ihrem Netz, die über ihren eigenen Router kommen. Anmelden müssen sie sich trotzdem, wo eine Regel es verlangt. Weitere Adressen der App sind von den Regeln noch nicht erfasst und behalten, was sie hatten. Öffnen die Regeln eine App nur danach, wo jemand ist, ohne Anmeldung, arbeiten Agenten über die Plattform nicht in ihr, denn die Plattform erreicht sie von innen.

## Was die Plattform ablehnt und warum

Sie prüft jede Regel, bevor etwas gespeichert wird, und sagt, was stattdessen ginge:

- Ein Port sieht Adressen, keine Personen: keine Anmeldung, kein Limit und keine Besucherprüfung vor einem Port.
- Die Anmeldung lässt Personen hinein, sie sperrt nie einige aus („alle außer den Praktikanten“).
- Eine Regel, die für niemanden gilt, eine, die durch eine Sperre sinnlos wird, oder Regeln, die alle aussperren würden, auch die Admins.
- Ein Land kann nicht den Weg hinein bestimmen („aus X mit Anmeldung, aus Y direkt“ für denselben Teil), und ein Port sieht keine Länder.
- Den Namen eines Servers kannst du nur durchlassen, nie aussperren („alles außer example.com“): Sperre einen Server über seine Adressen. Namen innerhalb der Plattform und UDP gehen nicht.

## Details

- In Worten: `getReachRules` nennt die Regeln einer App so, wie die Plattform sie hält, jede Zeile mit den Regeln, aus denen sie stammt, und einen Schritt tiefer die Adressen und Schritte, die sie setzt.
- Käme das durch: `checkReach` sagt für einen Besucher (eine Adresse, eine Person oder das Netz der Plattform, und das Land, aus dem er kommt; ohne Angabe schlägt es die Adresse nach und nennt das Land, in dem sie registriert ist) an einem Pfad oder Port, oder für einen Server oder Ort, mit dem sich die App verbindet, welche Regel entscheidet und was davorsteht (die Sperre bis zur Einrichtung, ein Angriff, die Sperren). Es nimmt auch Regeln zum Ausprobieren, bevor sie gesetzt sind.
- Setzen: `setReachRules`. Eine Regel hat einen Namen in Worten, hinein oder hinaus, eine Wirkung (allow, deny, signIn, limit, check), einen Pfad oder Port und Bedingungen: angemeldet, Gruppen (Teams einer Abteilung zählen mit), Personen, das Firmennetz, das Netz der Plattform, Orte, Adressen und Länder; nach außen das Internet, die anderen Apps, Orte, Adressen und Servernamen mit ihren Ports.
- Orte: `listPlaces`, `setPlace` (der Aufruf eines Agenten ist ein Vorschlag), `removePlace` (nur, wenn keine Regel ihn nennt).
- Darunter: Regeln fürs Web werden zu Routen des Ingress, die jeden Besucher nach der Adresse seiner Verbindung nehmen, Ports und Regeln nach außen zu den Netzwerkregeln der Plattform. Ein Land wird zu einer Prüfung der Adresse durch die Plattform, bevor die Route durchlässt, ein Servername zum Relay der App.
