> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Wer was darf

Was Admin, Manager, Auditor, Betrachter und eine Person ohne Rolle sehen und tun dürfen, und wie du jemandem eine Rolle gibst.

Eine Rolle sagt, was eine Person in der Console und der API tun darf. Welche Apps sie öffnet, kommt dagegen aus ihren Gruppen ([Personen in Gruppen ordnen](https://get.eigen-platform.com/docs/de/guide/groups.md)). Die meisten in deinem Team brauchen keine Rolle: Die Console zeigt ihnen ihre Apps. Gib eine den wenigen, die die Plattform betreuen, prüfen oder lesen, und zwar die kleinste, die genügt.

Deine eigene Rolle steht unter deinem Namen am Ende der Einstellungen.

## Admin

Betreut die Plattform: Personen, Gruppen, Rollen, Regeln für die Anmeldung, Apps und Katalog, Server, Backups, Mail, Modelle und Budgets, Agenten, Agenten und Tools von außen und jede Entscheidung über eine Änderung. Nur Admins sehen die Agenten, den Katalog, Agenten und Tools von außen und die Nachweise für eine Prüfung. Team, Zugriff, Aktivitätsprotokoll und Netzwerk sehen sie gemeinsam mit den Auditoren. Mach nur wenige zu Admins.

## Manager

Sieht die Plattform wie ein Betrachter und genehmigt unter Änderungen Updates, Neustarts und Wiederherstellungen von Apps, die nur für die eigenen Abteilungen und deren Teams offen sind, oder lehnt sie ab. Alles andere wartet auf einen Admin. Um jemanden zum Manager einer Abteilung zu machen, nimm die Person in die Gruppe der Abteilung auf, nicht nur in ein Team davon, und gib ihr die Rolle Manager.

## Auditor

Liest die Plattform und das Protokoll und ändert nichts. Sieht, was ein Betrachter sieht, dazu Team und Zugriff: Personen, Gruppen, wer auffällt, die Regeln für die Anmeldung, Dienste von außen und Konten für den Support, das Aktivitätsprotokoll samt Export und das Netzwerk: wer hereinkommt und was zu KI-Anbietern, ins Internet, in Backups und in Mails hinausgeht ([Sehen, wer hereinkommt und was hinausgeht](https://get.eigen-platform.com/docs/de/guide/in-and-out.md)). Über die API sind auch die Anmeldungen pro Tag lesbar (`getSignIns`). Einstellungen wie Mail, Modelle und die Schlüssel der Backups bleiben verborgen, ebenso die Agenten und was in den Apps läuft.

## Betrachter

Liest den Zustand der Plattform: Übersicht, Apps und ihre Seiten, Server und ihre Auslastung, Backups und wohin sie gehen, Änderungen, wann Updates laufen und welche Gruppen eine App öffnen dürfen. Entscheidet nichts und sieht keine Logs, keine Gespräche außer den eigenen, keine Personen, keine Gruppen und kein Aktivitätsprotokoll.

## Keine Rolle

Sieht die Apps aus den eigenen Gruppen, das Wissen, in dem alle Anleitungen, Regeln und Links teilen, und diese Anleitung. Bittet den Agenten um Hilfe ([Hilfe vom Agenten bekommen](https://get.eigen-platform.com/docs/de/guide/get-help.md)) und nutzt den eigenen Assistenten über die Einstellungen. Übersicht, Apps, Team und Zugriff fehlen.

## Jemandem eine Rolle geben

1. Öffne **Team und Zugriff**, `https://console.cloud.example.com/team`, und klicke auf die Person.
2. Unten auf ihrem Blatt steht zu jeder Rolle, was sie darf. Tippe auf Betrachter, Auditor, Manager oder Admin, oder auf **Keine Rolle**, um sie zu entziehen.
3. Bitte die Person, sich neu anzumelden.

Unter Zugriff zeigt **Rollen in der Console** dasselbe als Treppe: Je höher die Stufe, desto mehr darf man, und auf jeder stehen die Personen mit dieser Rolle. Klicke auf eine Stufe, um Personen hinzuzufügen oder herauszunehmen.

Ergebnis: Die Rolle gilt sofort, die Tabs der Console folgen beim nächsten Laden. Ändert sich etwas bei den Admins, bekommen die anderen Admins eine Mail, und wer keiner mehr ist, auch ([Das Aktivitätsprotokoll lesen](https://get.eigen-platform.com/docs/de/guide/audit.md)).

## Details

- Kurz gesagt: Personen, Gruppen, Regeln für die Anmeldung, Single Sign-on und Zugriff für den Support ändern Admins, Auditoren lesen sie. Über eine Änderung entscheidet ein Admin, bei den Apps der eigenen Abteilungen auch ein Manager. Aktivitätsprotokoll und Netzwerk lesen Admins und Auditoren. Apps, Änderungen, Backups und Server liest jede Rolle. Logs und Container lesen Admins. Die eigenen Gespräche mit den Agenten liest jede Person selbst, Admins lesen die von allen, außer der Agent hat darin etwas geöffnet, das nur diese Person lesen darf. Von denen sehen sie, dass es sie gibt und ob sie fertig sind. Das Wissen ist für alle mit einem Konto.
- Für Programme und Assistenten ist jede Rolle eine eigene Gruppe der Plattform: `cell-admins`, `cell-managers`, `cell-auditors` und `cell-viewers`. Wer in keiner ist, hat keine Rolle. Wer in mehreren ist, hat die mit den meisten Rechten: Admin, dann Manager, Auditor, Betrachter. In der Console stehen sie als Admins, Manager, Auditoren und Betrachter.
- Unterhalb von Admin fehlen die Knöpfe, die etwas ändern, und eine Zeile unter den Tabs sagt, was du nicht kannst.
- Was auch bei der Abteilung eines Managers auf einen Admin wartet: eine neue App, mehr Zugriff, ein Port oder eine Adresse, die eine App über die Abteilungen hinaus öffnet, der Austausch der Einrichtung einer App und alles zu Personen, Gruppen, Einstellungen, Backups oder Servern. Die Änderungen, über die ein Manager entscheiden darf, sieht er vollständig.
- Ein Betrachter sieht Namen und Trends im Katalog, die Einstellungen zum Zugriff einer App, aber keine anderen, und eine Änderung ohne ihren technischen Teil. Ereignisse aus Apps und Containern sind für Admins.
- Admins können sich nicht selbst sperren, entfernen oder überall abmelden. Das macht ein anderer Admin. **Rollen in der Console** unter Zugriff nennt jedes Konto, das alles ändern kann.
- Die eigene Rolle lässt sich in der Console nicht ändern, das macht ein anderer Admin. Ein neuer Admin, ein entfernter Admin und eine geänderte Admin-Rolle sind Sicherheitsereignisse.
- Konten für Skripte bekommen die Rolle ihrer Gruppen ([Eine Person hinzufügen](https://get.eigen-platform.com/docs/de/guide/people.md)). Die Konten der Agenten (`cell-agents`) gehören der Plattform und haben eine eigene Rolle. Nimm dort keine Personen auf. Ein Konto für den Support hat keine eigene Rolle, sein Zugriff gibt ihm eine auf Zeit ([Support von außen Zugriff geben](https://get.eigen-platform.com/docs/de/guide/support.md)).
- Die Meldung, dass etwas nur für die ist, die sich hier um die IT kümmern, kommt, wenn jemand eine Seite oder einen Aufruf versucht hat, für den die Rolle nicht reicht. Sie nennt die nötige Rolle, die eigene und wer sie geben kann. Ein Manager liest sie bei allem, was nur für Admins ist, und bei einer App, die für mehr als die eigenen Abteilungen offen ist.
- Eine geänderte Rolle zeigt sich nicht: Warte eine halbe Minute und melde dich neu an.
