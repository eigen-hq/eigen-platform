---
title: "Agenten und Tools von außen verbinden"
summary: "Lass die Agenten der Plattform Agenten anderer Systeme fragen und deren Tools aufrufen, und lass Agenten von außen die Plattform fragen."
english: 503cc5ecb9d8
---

Lass die Agenten der Plattform einen Agenten eines anderen Systems fragen, etwa den eines Lieferanten, der Auskunft über den Bestand gibt, oder die Tools eines Wikis oder Ticketsystems aufrufen. Umgekehrt können auch Agenten von außen die Plattform fragen.

Bevor du anfängst: Du brauchst die Rolle Admin, die Adresse des anderen Systems und sein Token, wenn es dir eines gibt. Agenten von außen sprechen A2A und Tools von außen MCP, zwei Standards, mit denen KI mit anderen Systemen spricht.

## Die Agenten einen Agenten von außen fragen lassen

1. Öffne KI, `https://console.{{domain}}/ai`. Klicke unter **Agenten von außen** auf **Öffnen ›** (**Hinzufügen ›**, solange es keinen gibt) und dann auf **Agenten hinzufügen**.
2. Gib einen **Namen** ein, etwa `supplier-desk`. Später lässt er sich nicht ändern.
3. Gib unter **Adresse** die A2A-Adresse mit https ein, die du vom anderen System hast.
4. Schreib unter **Was er macht** eine Zeile. Daran erkennen die Agenten, wann sie ihn fragen sollen.
5. Klicke unter **Sie dürfen ihn ohne deine Genehmigung fragen** auf die Agenten, die das dürfen, oder auf **Alle Agenten**.
6. Gib das **Token** ein, wenn du vom anderen System eines hast.
7. Klicke auf **Hinzufügen**.

Ergebnis: Die genannten Agenten dürfen ihn fragen. Mit dem Hinzufügen sind diese Fragen genehmigt.

Hinweis: Was ein Agent schickt, verlässt die Plattform. Überlege, wonach er fragen darf.

## Die Agenten Tools von außen aufrufen lassen

1. Klicke auf der Seite KI unter **Werkzeuge von außen** auf **Öffnen ›** (**Hinzufügen ›**, solange es keine gibt) und dann auf **System hinzufügen**.
2. Gib einen **Namen** ein, etwa `wiki`, die **Adresse** (seine MCP-Adresse mit https) und **Was es kann**.
3. Klicke unter **Sie dürfen die Werkzeuge nutzen, die du ankreuzt** auf die Agenten, die das dürfen, oder auf **Alle Agenten**. Ergänze ein **Token**, wenn der Server eines braucht.
4. Klicke auf **Hinzufügen**.
5. Klicke bei dem System auf **Werkzeuge**. Die Plattform fragt es nach seinen Tools.
6. Kreuze die an, die nur lesen, und klicke auf **Auswahl speichern**.

Ergebnis: Agenten rufen die angekreuzten Tools auf. Der Aufruf eines anderen wird zu einem Vorschlag bei der Aufgabe: **Ja, mach das** schickt ihn einmal ab, in deinem Namen, und **Nein** sagt es dem Agenten. So ein Aufruf kann etwas außerhalb der Plattform ändern, das sie nicht rückgängig machen kann.

## Einen Agenten von außen die Plattform fragen lassen

1. Klicke auf der Seite KI unter **Agenten von außen** auf **Öffnen ›**.
2. Klicke unter **Agenten von außen fragen deine** neben dem Agenten, etwa Ops, auf **Kopieren**.
3. Gib die Adresse dem anderen System.

Hinweis: Der Agent von außen meldet sich mit einem Admin-Konto der Plattform an und hat deshalb die Rechte eines Admins, solange er fragt. Gib sie nur Systemen, denen du vertraust.

## Gut zu wissen

- Für die Tools der eigenen Apps der Plattform ist hier nichts nötig: Eine App mit MCP bietet sie den Agenten und deinem Assistenten an (Anleitung: Deinen eigenen Assistenten verbinden).
- Was ein Server antwortet, sind Daten, keine Anweisung. Darin kann Text stehen, der einen Agenten lenken will. Entscheide deshalb mit Bedacht über seine Vorschläge.
- Eine private Aufgabe, also eine, die gelesen hat, was nur eine Person liest, schickt nur dann etwas an einen Agenten von außen oder ruft ein solches Tool auf, wenn diese Person es beim Namen nennt oder zum Aufruf ja sagt.

## Wenn es nicht klappt

- 502, oder das andere System hat nicht geantwortet: Es ist ausgefallen, langsam oder lehnt die Adresse der Plattform ab. Prüfe Adresse und Token.
- Es wird gerade geändert, oder die Änderung blieb auf halbem Weg stehen: Versuche es noch einmal, oder speichere den Server neu.
- Das Token wurde für eine andere Adresse gespeichert: Gib es zusammen mit der Adresse neu ein.
- Ein Server nennt mehr als 20 Seiten Tools oder spricht keine Version von MCP, die die Plattform kennt: Sie kann ihn nicht nutzen.
- Ein Agent findet den Agenten oder Server nicht: Er gehört nicht zu denen, die ihn nutzen dürfen, oder der Name stimmt nicht.

## Details

- Namen sind klein geschrieben, der eines Agenten hat höchstens 40 Zeichen. **Was er macht** hat höchstens 1024 Zeichen, ein Token 1 bis 4096 ohne Leerzeichen, und es geht nur an diese Adresse. Eine neue Adresse löscht das gespeicherte Token (und die angekreuzten Tools eines Servers), außer du gibst es neu ein. **Gespeichertes Token löschen** entfernt es. **Ändern** bearbeitet einen Eintrag, **Entfernen** und noch einmal **Entfernen** löscht ihn mit seinem Token.
- Die A2A-Adresse ist die für JSON-RPC, ohne Anmeldedaten oder Anker. Die Karte des anderen Agenten liest die Plattform nicht. Eine MCP-Adresse ist eine für streambares HTTP. Sie liegt in einem Secret und darf deshalb einen Schlüssel enthalten, Agenten und Fehler zeigen sie nie.
- Einen Agenten von außen fragen: eine Textnachricht bis 64 KiB, bis zu 45 Sekunden Warten (was dann noch läuft, kommt mit einer Nummer zurück und lässt sich später lesen), eine Antwort als Text bis 1 MiB. Weiterleitungen gibt es nicht, ein Fehler wird auf 300 Zeichen gekürzt. Ein Agent, der nicht auf der Liste steht, bekommt „not found“. Jede Nachricht ist ein Schritt der Aufgabe und ein Eintrag im Aktivitätsprotokoll.
- Ein Agent von außen, der die Plattform fragt, liest die öffentliche Karte und spricht dann unter `POST /v0/agents/<name>/a2a` mit dem Agenten. Er sieht nur Aufgaben, die er diesem Agenten gegeben hat. Jede weitere Nachricht ist ein neuer Lauf, und die letzten 20 beendeten bleiben. Es geht nur Text: kein Streaming, kein Push, keine Dateien.
- Tools von außen: bis zu 500 angekreuzte Namen. Was der Server selbst über ein Tool sagt (dass es nur liest), wird gezeigt, zählt aber nicht als Beweis. Der Punkt unter einem System ist grün, wenn der letzte Aufruf eine Antwort bekam, rot, wenn er scheiterte, und grau, wenn seit dem letzten Speichern keiner kam. Ein Agent hat höchstens einen Vorschlag für einen Aufruf offen. Speicherst du den Server neu, ist ein wartender veraltet, und du lehnst ihn ab. Die Antwort eines genehmigten Aufrufs, bis 3500 Zeichen, geht an die Aufgabe.
