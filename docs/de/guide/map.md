> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Sehen, wie deine Apps zusammenhängen

Ein Bild der ganzen Plattform: welche App auf welchem Server läuft, was sie braucht, was von außen hereinkommt, was mit einem Server ausfällt und wie viel über jede Linie ging.

Die Karte, `https://console.cloud.example.com/map`, zeigt die ganze Plattform, wie sie steht. Hinten ist die Anmeldung, durch die alle kommen. Davor stehen deine Server, jeder so breit wie sein Arbeitsspeicher, mit den Apps, die darauf laufen, und den Assistenten und eigenen Apps der Menschen als je einer Kachel pro Server. Vorn sind die Dienste, die sich die Apps teilen: Datenbanken, Wissen, die Tools für Agenten und Assistenten, Speicher, Mail und KI, soweit eine App sie nutzt. Außerhalb steht, womit die Plattform spricht: das Internet, das Netz deiner Firma, die KI-Anbieter, die Mailwelt und der Ort, an den deine Backups gehen.

Bevor du anfängst: Du brauchst die Rolle Admin.

## Sehen, was zusammengehört

1. Öffne die Karte. Ein roter Punkt ist eine App, die ausgefallen ist, ein gestrichelter Server antwortet nicht.
2. Zeig auf eine App, einen Dienst oder etwas außerhalb, oder klicke darauf. Ihre Wege leuchten auf, der Rest tritt zurück. Nach einem Klick steht unter dem Bild, womit sie verbunden ist und was dort lief: die Dienste, die sie nutzt, die Apps, die sie aufruft, was sie außerhalb erreicht.
3. Öffne von dort die Seite (die der App oder die des Dienstes: Datenbanken, Speicher, KI), oder klicke auf **Dazu fragen**, um einen Agenten zu fragen, was davon abhängt. Ein Doppelklick im Bild öffnet die Seite sofort.
4. Klicke auf **Alle anzeigen**, um wieder alles zu sehen. Unter dem Bild stehen dann dieselben Server, Apps und Dienste zum Anklicken.

Jede Linie ist etwas, das die Plattform weiß: was das Manifest einer App verlangt, was sie gemessen hat, wie Personen hineinkommen. Sie sagt, dass zwei Dinge verbunden sind, nicht, wie viel fließt. Das zeigt unten **Datenfluss**. Die Linie unter deinem Zeiger sagt, was sie verbindet und wie viel die Plattform dort gemessen hat. Eine Linie von App zu App heißt, dass eine die andere nutzt: Sie ruft sie auf, teilt ihre Datenbank oder nutzt ihre Tools für die angemeldete Person. Eine App ohne Linie zur Anmeldung ist ohne sie offen.

## Sehen, was mit einem Server ausfällt

Klicke auf den Namen eines Servers. Seine Apps leuchten auf, und die auf anderen Servern, die eine davon brauchen. **Wenn er ausfällt** sagt, was aus jeder App wird: Sie startet auf einem anderen Server neu, kommt aus dem neuesten Backup zurück oder findet keinen Platz. Eine App steht dort, wo sie selbst läuft; läuft ein Teil von ihr auf diesem Server, etwa ihre Datenbank, fällt sie auch aus. Solange der erste Server weg ist, kann niemand eine App öffnen, denn Anmeldung und Console laufen auf ihm.

## Sehen, wie viel wohin fließt

Klicke auf **Datenfluss**. Jede Linie ist so dick wie das, was die Plattform in den letzten 24 Stunden darauf gemessen hat. Nur diese laufen, und unter dem Bild stehen die mit dem meisten Verkehr. Aufrufe, Tool-Aufrufe, Tokens und die Arbeitsminuten einer Datenbank werden nur mit ihresgleichen verglichen. **Verbindungen** zeigt die Linien wieder ohne Zahlen.

## Gut zu wissen

- Die Zahlen stammen aus den Verbindungen, `getWiring`, und wer hineinkommt und was hinausgeht, aus `getBoundary`. Nicht gemessen werden die eigene Datenbank einer App, geteilte MariaDB- und MySQL-Datenbanken und was eine App einer anderen schickt, ohne durch den Eingang der Plattform zu gehen.
- Antwortet eine Quelle nicht, fehlt ihr Teil, und eine Zeile unter dem Bild nennt sie. **Erneut versuchen** liest alles neu.
- Eine einzelne App genauer zeigt ihre Seite unter Apps ([Sehen, was eine App nutzt](https://get.eigen-platform.com/docs/de/guide/app-wiring.md)). Wofür jede da ist, steht in [Sehen, was deine Apps tun](https://get.eigen-platform.com/docs/de/guide/app-map.md).
