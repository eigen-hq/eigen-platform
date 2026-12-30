> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Grenzen, die die Plattform schützen

Wie oft Personen, Agenten und Assistenten etwas tun dürfen und was darüber hinaus passiert.

Die Plattform zählt, wie oft jedes Konto etwas tut. So kann ein fehlerhaftes Skript, ein Assistent in einer Schleife oder eine Flut aus dem Internet sie nicht für alle ausbremsen und keine Mails im Namen deiner Firma verschicken. Die Limits liegen weit über dem, was Personen und Agenten an einem Arbeitstag tun. An eines stößt du nur, wenn etwas aus dem Ruder läuft.

Was zählt und wie oft es geht:

- Jede Anfrage einer Person, eines Agenten, einer App oder eines Assistenten, pro Konto: 20 pro Sekunde, 200 auf einmal.
- Anfragen ohne Konto, nach der Adresse, von der sie kommen: 10 pro Sekunde, 50 auf einmal.
- Jede Anfrage von einer Internetadresse, egal wonach sie fragt: 200 pro Sekunde, 1000 auf einmal. Ein ganzes Büro teilt sich eine Adresse, das hält also nur eine Flut auf.
- Mails an Personen (Einladungen, der Test eines Kanals für Warnungen): 300 am Tag pro Konto, bei Bedarf alle auf einmal. So kannst du die ganze Firma in einem Zug einladen.
- Bauen von Apps: 60 pro Stunde und Konto, 20 auf einmal.
- Von Hand gestartete Backups und Wiederherstellungen: 30 pro Stunde und Konto, 10 auf einmal.
- Aufgaben für Agenten: 120 pro Stunde und Konto, 30 auf einmal. Nachfragen zum Stand zählen nicht. Was Agenten ausgeben dürfen, legen Budgets fest.
- Spracheingabe und Vorlesen: 600 pro Stunde und Konto.
- Aufrufe von Diensten außerhalb der Plattform (deren MCP-Tools, entfernte Agenten): 1200 pro Stunde und Konto.
- Registrierungen von Assistenten: 30 pro Stunde und Internetadresse, 10 auf einmal.
- Mails, die ein Absender verschickt: 100 pro Stunde und 500 am Tag. Der Rest wartet in der Warteschlange und geht später raus. Verloren geht nichts.
- Modell-Tokens, die eine App am Tag mit ihrem eigenen Schlüssel verbraucht: 10.000.000. Danach antworten die KI-Funktionen der App bis zum nächsten Tag, dass das Limit erreicht ist.
- Was eine App hinausschickt: 50 Mbit/s.

Über einem Limit lehnt die Plattform die Anfrage ab und sagt, welches es war und wann es wieder geht, zum Beispiel „Zu viele neue Apps und Versionen. Mehr als 60 pro Stunde nimmt die Plattform nicht an.“ Von einer kurzen Pause merkst du nichts: Die Console und die Agenten warten sie ab und machen von selbst weiter. Bei einer längeren zeigt die Console diesen Satz dort, wo die Aktion hängen blieb. Verloren geht nichts, versuche es danach einfach erneut. Auch ein Assistent zeigt den Satz und kann es noch einmal versuchen.

Stößt du bei normaler Arbeit an ein Limit, sag es denen, die eure Plattform betreuen. Dann ist das Limit zu eng und soll sich ändern, nicht deine Arbeit.

Die Anmeldung hat ihren eigenen Schutz: Nach mehreren falschen Passwörtern pausiert sie für das Konto eine Weile.

Außerdem sperrt die Plattform Adressen, die sie angreifen, und kann begrenzen, was ein einzelner Besucher auf der Seite einer App tut ([Wie sich die Plattform schützt](https://get.eigen-platform.com/docs/de/guide/protection.md)).
