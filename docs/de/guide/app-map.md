> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Sehen, was deine Apps tun

Finde heraus, welche Apps dasselbe tun, was weg kann, und ob ihr für etwas schon eine App habt.

In Firmen sammeln sich Apps an: zwei Wikis, drei Orte für Notizen. Jede kostet Arbeitsspeicher, Backups und die Frage „Wo haben wir das aufgeschrieben?“. Die Plattform führt eine Liste der Aufgaben, die eine Firma haben kann, etwa Wiki und Handbuch, Projekte und Aufgaben oder Rechnungen, und zeigt, welche App welche übernimmt.

Bevor du anfängst: Du brauchst die Rolle Admin.

## Apps finden, die du nicht doppelt brauchst

1. Öffne Apps, `https://console.cloud.example.com/apps`, und klicke unter **Mehr** auf **Was sie tun**.
2. Sieh dir zuerst **Mehr als eine App für dieselbe Aufgabe** an. Jede Karte nennt die App, die bleiben sollte, und warum. Die Balken zeigen, wie viele Personen sich in den letzten 30 Tagen bei jeder angemeldet haben.
3. Klicke unter jeder anderen auf **Ops zum Umzug fragen**. Der Agent sieht nach, was darin ist und wer sie nutzt, und nennt dir die Schritte. Er ändert noch nichts.
4. Sind die Daten umgezogen und wissen alle Bescheid, entferne die App ([Eine App entfernen](https://get.eigen-platform.com/docs/de/guide/remove-app.md)).

Ergebnis: eine App pro Aufgabe. Die Seite aktualisiert sich von selbst.

## Sehen, was eine Aufgabe übernimmt oder übernehmen könnte

Klicke unter **Alle Aufgaben** auf eine. Du siehst jede App dafür, wie viele Personen sie nutzen und wer das so eingeordnet hat. Eine Aufgabe ohne App ist ein leerer Platz: Klicke darauf, um zu sehen, was der Katalog dafür hat, oder auf **Such uns eine gute App**. Ein Platz mit gelbem Rand hat mehr als eine.

## Berichtigen, wofür eine App da ist

1. Klicke auf der Seite der App auf **Meine Notizen** und dann auf **Wofür sie da ist**: Dort stehen ihre Aufgaben und woher das stammt. In dieser Übersicht klicke stattdessen bei der App auf **Stimmt nicht?**.
2. Klicke auf **Ändern**. Liegt die Vermutung richtig, klicke auf **Stimmt**. Wenn nicht, klicke auf **Etwas anderes**, wähle, wofür die App geöffnet wird, und klicke auf **Speichern**.

Ergebnis: Ab jetzt gilt dein Wort, auch nach einem Update der App. **Den Agenten entscheiden lassen** nimmt es zurück.

## Dafür habt ihr schon eine App

Bevor du eine App hinzufügst, sagt die Plattform, wenn es für dieselbe Aufgabe schon eine gibt: auf der Karte im Katalog, beim Tippen unter **Eigene App** und auf der Seite einer neuen App vor der Installation. Das ist nur ein Hinweis, installieren kannst du sie trotzdem.

Jede Person kann ihren eigenen Assistenten fragen: „Haben wir etwas für Rechnungen?“ Er nennt nur Apps, die sie öffnen darf ([Deinen eigenen Assistenten verbinden](https://get.eigen-platform.com/docs/de/guide/assistant.md)).

## Wenn es nicht klappt

- Eine App steht unter **Noch nicht eingeordnet**: Niemand hat gesagt, wofür sie da ist. Klicke auf **Zweck festlegen**.
- „Dafür gibt es in der Liste keine Aufgabe“: Die App tut etwas, das die Liste nicht kennt. Sie bleibt dort stehen, damit du sie siehst.
- „Wie viele sie nutzen, ist nicht bekannt“: Bei der App meldet man sich nicht mit dem Firmenkonto an, deshalb kann die Plattform nicht zählen. Frag herum, bevor du sie entfernst.
- Die Empfehlung passt nicht: Die Plattform weiß, wer eine App nutzt, nicht, was darin ist oder warum ihr sie habt. Du entscheidest.

## Details

- Woher eine Aufgabe stammt: bei einer App aus dem Katalog von uns. Bei einer, die du aus ihrem Quellcode mitgebracht hast, von dort, mit der Datei, die es zeigt, gelesen vom Agenten beim Vorbereiten. Bei einer, die als fertiges Image kam, aus ihrer Dokumentation und ihren Labels, weil ein Image keinen Quellcode zeigt. Das Wort eines Admins geht vor und endet, wenn die App entfernt wird.
- Eine Person zählt, wenn sie sich in den letzten 30 Tagen bei der App angemeldet hat. Eine App, die noch keine 30 Tage da ist, gilt nie als ungenutzt.
- Welche App bleiben sollte: die mit den meisten Personen, dann die, die die meisten öffnen dürfen, dann die aus dem Katalog, dann die mit mehr Aufgaben.
- Persönliche Apps, zweite Kopien und Datenbanken stehen nicht dabei.
- Die Liste der Aufgaben ist auf jeder Plattform gleich und ändert sich nur mit einer neuen Version. So lassen sich Apps vergleichen.
- Für Assistenten und Skripte: `getCapabilityMap` gibt dem Assistenten eines Admins das ganze Bild, `listMyApps` mit `for` findet die Apps einer Person für eine Aufgabe in ihren Worten. `setAppCapabilities` und `resetAppCapabilities` sind für Admins in der Console.
