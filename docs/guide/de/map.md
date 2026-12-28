---
title: "Sehen, wie deine Apps zusammenhängen"
summary: "Ein Bild der ganzen Plattform: was sie von außen erreicht, die Anmeldung, deine Apps, die Dienste, die sie sich teilen, welche App welche nutzt und wie viel über jede Linie ging."
english: 2fc0ff1b5d80
---

Die Karte, `https://console.{{domain}}/map`, zeigt die ganze Plattform auf einer Seite. Oben ist die Welt: das Internet, das Netz deiner Firma, die KI-Anbieter, die Mailwelt und der Ort, an den deine Backups gehen, soweit ihr sie nutzt. Darunter die Anmeldung, durch die alle kommen, dann deine Apps, und unten die Dienste, die sie sich teilen: Datenbanken, Speicher, Mail, KI, Wissen und die Tools für Agenten und Assistenten.

Bevor du anfängst: Du brauchst die Rolle Admin.

## Sehen, was zusammengehört

1. Öffne die Karte. Jede Linie ist etwas, das die Plattform weiß: was das Manifest einer App verlangt, was sie gemessen hat, wie Personen hineinkommen.
2. Zeig auf eine App, einen Dienst oder etwas aus der Welt, oder klicke darauf (im Bild, oder auf einen Dienst in der Zeile darüber). Womit es verbunden ist, leuchtet auf, der Rest tritt zurück. Nach einem Klick steht unter dem Bild, womit, jeweils mit Logo und dem, was dort lief: die Dienste, die eine App nutzt, die Apps, die sie aufruft, was sie außerhalb erreicht.
3. Öffne von dort die Seite (die der App oder die des Dienstes: Datenbanken, Speicher, KI), oder klicke auf **Dazu fragen**, um einen Agenten zu fragen, was davon abhängt. Ein Doppelklick im Bild öffnet die Seite sofort.
4. Klicke auf **Alles**, um wieder alles zu sehen.

Auf jeder Verbindung, die funktioniert, laufen kleine Punkte, du siehst also sofort, dass alles lebt. Sie sagen, dass zwei Dinge verbunden sind, nicht, wie viel fließt. Das zeigt unten **Datenfluss**. Die Linien weichen deinem Zeiger aus, und die darunter sagt, was sie verbindet und wie viel die Plattform dort gemessen hat. Eine ausgefallene App ist blass, mit unterbrochenen roten Linien zu dem, was sie nutzt.

Damit das Bild ruhig bleibt, erscheinen Linien von außen direkt zu einer App und Bögen zwischen Apps, auf denen nichts gemessen wurde, nur, solange du auf ein Ende zeigst oder klickst. Ein Bogen über den Apps heißt, dass eine die andere nutzt: Sie ruft sie auf, teilt ihre Datenbank oder nutzt ihre Tools für die angemeldete Person. Eine App ohne Linie zur Anmeldung ist ohne sie offen, die Leiste der Anmeldung sagt, wie viele es sind. Unter jeder App steht, wofür sie da ist, oder ihr Name, wenn zwei dasselbe tun.

## Sehen, wie viel wohin fließt

Klicke auf **Datenfluss**. Jede Linie ist so dick wie das, was die Plattform in den letzten 24 Stunden darauf gemessen hat. Nur diese laufen, und unter dem Bild stehen die mit dem meisten Verkehr. Aufrufe, Tool-Aufrufe, Tokens und die Arbeitsminuten einer Datenbank werden nur mit ihresgleichen verglichen. **Verbindungen** zeigt die Linien wieder ohne Zahlen.

## Gut zu wissen

- Die Zahlen stammen aus den Verbindungen, `getWiring`, und wer hineinkommt und was hinausgeht, aus `getBoundary`. Nicht gemessen werden die eigene Datenbank einer App, geteilte MariaDB- und MySQL-Datenbanken und was eine App einer anderen schickt, ohne durch den Eingang der Plattform zu gehen.
- Antwortet eine Quelle nicht, fehlt ihr Teil, und eine Zeile unter dem Bild nennt sie. **Erneut versuchen** liest alles neu.
- Auf dem Handy lässt sich das Bild seitlich scrollen.
- Eine einzelne App genauer zeigt ihre Seite unter Apps (Anleitung: Sehen, was eine App nutzt). Wofür jede da ist, steht in Anleitung: Sehen, was deine Apps tun.
