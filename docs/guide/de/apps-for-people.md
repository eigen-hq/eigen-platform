---
title: "Sehen, was eine App im Namen von Personen tut"
summary: "Manche Apps handeln als die Person, die sie nutzt: ihre Tools über deren eigenen Assistenten und Anfragen an die Plattform für die angemeldete Person. Sieh dir beides an und grenze es ein."
english: 9e3caad51618
---

Eine App kann als die Person handeln, die sie nutzt, mit deren Rechten und nicht mehr. Dafür gibt es zwei Wege, und die Seite einer App zeigt beide unter **Handelt im Namen von Personen**:

- Ihre Tools, über die eigenen Assistenten: Eine Person bittet ihren Assistenten (Claude, ChatGPT, ...), etwas in der App zu tun, etwa eine Präsentation zu kommentieren. Das MCP-Gateway gibt der App ein signiertes Token dieser Person, die App prüft also selbst, wer es ist. Die Agenten der Plattform arbeiten genauso darin, für die Person, die sie gebeten hat, und nie für jemand anderen.
- Anfragen an die Plattform für die angemeldete Person: Die App fragt die Plattform im Namen der Person, die gerade angemeldet ist, etwa nach der Liste der Apps, die sie öffnen darf, um sie anzuzeigen. Sie darf nur fragen, was ihr Manifest nennt. Alles andere verweigert die Plattform, und zusätzlich gelten die Rechte der Person: Mehr als sie bekommt eine App nie.

Eine App, in der das Team um Software bittet, erfährt auch, wenn sich eine Anfrage ändert: nur, dass sie sich geändert hat und wem sie gehört. Den Rest liest sie als diese Person.

Eine App kann auch die Tools einer anderen für die angemeldete Person nutzen, für die Gruppen, die ein Admin gewählt hat. Derselbe Abschnitt zeigt diesen Weg, und bei der anderen App, wer sie nutzt (Anleitung: Eine App die Daten einer anderen nutzen lassen).

Bevor du anfängst: Um die Liste zu ändern, brauchst du die Rolle Admin.

## Vor einer Installation

Eine App, die ein Agent oder jemand aus dem Team vorschlägt, wartet unter Änderungen, `https://console.{{domain}}/changes`, auf einen Admin. Der Plan sagt in einfachen Worten, was sie bekommt, darunter, was sie die Plattform im Namen der angemeldeten Person fragt. Genehmige sie nur, wenn das zu ihrem Zweck passt. Ein Wiki, das am Rand „deine Apps“ zeigt, braucht `listMyApps`. Den Änderungsverlauf zu lesen, hat es keinen Grund.

## Die Liste ansehen und eingrenzen

1. Öffne unter Apps, `https://console.{{domain}}/apps`, die Seite der App und klicke unter **So kommt man hinein** auf **Handelt im Namen von Personen**.
2. Alles, was die App die Plattform fragt, hat eine Zeile in einfachen Worten. Der Aufruf selbst steht unter **Technische Details**.
3. Um etwas wegzunehmen, klicke daneben auf **Entziehen**. Ist die Änderung durch, verweigert die Plattform der App diesen Aufruf.

Ergebnis: Für alles andere funktioniert die App weiter. Brauchte sie den Aufruf, zeigt sie dort ihren eigenen Fehler. Frag dann, wer die App entwickelt, ob sie ihn noch braucht.

## Für alle, die eine App entwickeln

Was in dem Token steht, das die App vom Gateway bekommt, öffnet sich auf ihrer Seite unter **Handelt im Namen von Personen**. Die ganze Vereinbarung mit den Claims des Tokens, dem Tausch und dem Manifestfeld `access.platformApi` steht in der Referenz zum App-Manifest im Repository der Plattform.
