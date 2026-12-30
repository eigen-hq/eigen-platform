> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Festlegen, wer eine App öffnen darf

Begrenze eine App auf Gruppen, Abteilungen oder einzelne Personen, öffne sie wieder für alle, die hier arbeiten, oder wähle, von wo sie sich öffnet: für alle, nur für Angemeldete oder nur aus deinem Firmennetz.

Jede App hat eine Liste, wer sie öffnen darf. Am Anfang sind das alle, die hier arbeiten. Grenze sie auf Gruppen oder einzelne Personen ein, wenn eine App nur für einige ist. Um jemandem, der nicht hier arbeitet, eine einzelne App zu geben, etwa der Steuerberatung, siehe [Jemanden von außen einladen](https://get.eigen-platform.com/docs/de/guide/guests.md).

Bevor du anfängst: Du brauchst die Rolle Admin. Für eine ganze Abteilung oder ein Team erstelle zuerst die Gruppe ([Personen in Gruppen ordnen](https://get.eigen-platform.com/docs/de/guide/groups.md)), eine einzelne Person braucht keine.

## Eine App auf Gruppen oder einzelne Personen begrenzen

1. Öffne unter Apps, `https://console.cloud.example.com/apps`, die Seite der App und finde die Karte **Personen**.
2. Klicke auf **Zugriff ändern**.
3. Wähle unter **Wer** die Gruppen oder **Alle, die hier arbeiten**. Die Gesichter darunter zeigen, wer dann hineindarf. Eine Gruppe kann eine einfache Gruppe, eine Abteilung oder ein Team sein.
4. Für eine einzelne Person wähle unter **+ Person** den Namen. Er steht dann neben den Gruppen. Klicke darauf, um die Person wieder herauszunehmen.
5. Klicke auf **Speichern**.

Ergebnis: Der neue Zugriff gilt ab der nächsten Anmeldung. Einzelne Personen kommen und gehen sofort, wenn die App schon welche hat. Wen die Regel abweist, sieht eine Seite der Plattform und erreicht die App nie.

Um die App wieder für alle zu öffnen, klicke auf **Alle, die hier arbeiten** und speichere.

## Wählen, von wo sich eine App öffnet

Jede App öffnet sich von einem von drei Orten. So bleibt die Lohn-App im Büro, wird ein Wiki öffentlich, oder eine App ohne eigene Anmeldung bekommt die der Plattform davor.

1. Öffne unter Apps, `https://console.cloud.example.com/apps`, die Seite der App. **Von wo** unter **So kommt man hinein** sagt, von wo sie sich jetzt öffnet.
2. Klicke unter **Personen** auf **Zugriff ändern**.
3. Wähle unter **Von wo sie sich öffnen lässt** eines:
   - **Alle**: alle, die die Adresse erreichen, auch aus dem Internet. Hat die App eine eigene Anmeldung, fragt diese weiter. Ohne ist sie dann für alle mit dem Link offen.
   - **Nur wer hier angemeldet ist**: Die Anmeldung der Plattform steht davor, und die gewählten Gruppen entscheiden.
   - **Nur aus deinem Firmennetz**: Nur Geräte im Netz eures Büros und Geräte im Netz der Plattform kommen durch, alle anderen werden abgewiesen. Die Anmeldung der App bleibt.
4. Klicke auf **Speichern**.

Ergebnis: Ist die Änderung durch, antwortet die App nur noch von dort. Sie läuft dabei weiter, und ihre Daten bleiben. Um zurückzugehen, wähle genauso das Frühere.

Reichen diese drei nicht, etwa für einzelne Länder, eure Büros oder einen Teil der App, klicke dort auf **Genauer: Länder, Orte, Bereiche** ([Festlegen, wer eine App erreicht und womit sie sich verbindet](https://get.eigen-platform.com/docs/de/guide/reach-rules.md)).

Dieselbe Auswahl steht auf der Seite Netzwerk unter **Wie man sie erreicht** ([Sehen, wer hereinkommt und was hinausgeht](https://get.eigen-platform.com/docs/de/guide/in-and-out.md)).

## Die Regel lesen

Die Karte **Personen** auf der Seite der App nennt die Regel und wer von diesen Personen in den letzten 30 Tagen da war:

- „Alle, die hier arbeiten“: Es ist keine Gruppe gesetzt. Dazu gehören auch die, die keine Rolle auf der Plattform haben, also die meisten im Team, nicht aber Personen von außen.
- Namen von Gruppen und Personen: nur die Mitglieder dieser Gruppen und diese Personen.
- **Von außen**: Personen von außen, die für diese App eingeladen sind, egal welche Gruppen sie hat.
- Nur ein einzelner Name: eine persönliche App dieser Person ([Eine App nur für dich nutzen](https://get.eigen-platform.com/docs/de/guide/personal-apps.md)).
- „Alle mit der Adresse“: eine offene App. Sie lässt sich nicht auf Gruppen begrenzen, deshalb gibt es keine zur Auswahl. Dafür lass sie zuerst nur Angemeldete öffnen.

## Gut zu wissen

- Die Mitglieder der Teams einer Abteilung bekommen auch die Apps der Abteilung. Ein Team bekommt seine eigenen.
- Wer schon bei einer App angemeldet ist, behält die Sitzung, bis sie abläuft. Soll jemand sofort draußen sein, sperre das Konto und beende die Sitzungen ([Eine Person entfernen oder wiederherstellen](https://get.eigen-platform.com/docs/de/guide/remove-person.md)).
- Jede App hat einen von drei Wegen hinein, zu sehen auf ihrer Seite und ihrer Kachel im Katalog: hinter der Anmeldung der Plattform, mit eigener Anmeldung über das Firmenkonto oder offen für alle mit dem Link. Was privat bleiben muss, braucht die Anmeldung der Plattform oder eine eigene der App.

## Wenn es nicht klappt

- Eine Person sieht die Seite der Plattform statt der App: Sie ist in keiner gewählten Gruppe und auch nicht selbst ausgewählt. Klicke auf **Zugriff ändern** und wähle sie unter **+ Person**, oder ordne sie einer Gruppe zu, die die App öffnet. Personen von außen öffnen nur die Apps, die auf ihrem Blatt ausgewählt sind.
- Die neue Regel gilt nicht, und alle öffnen die App weiter: Die Änderung läuft noch oder hat nicht geklappt. Öffne sie unter Änderungen, `https://console.cloud.example.com/changes`.
- Jemand ist hier angemeldet und kommt nicht in eine App mit eigener Anmeldung über das Firmenkonto: Bitte die Person, sich in der App ab- und wieder anzumelden.
- Bei einer App nur aus deinem Firmennetz steht nur „Forbidden“: Das Gerät ist weder im Netz des Büros noch in dem der Plattform. Die Person tritt dem Netz mit der Tailscale-App unter `mesh.cloud.example.com` bei oder öffnet die App im Büro. Das Netz schläft, solange kein Gerät darin ist, das erste wartet bis zu einer Minute.
- Die App ist „aus dem Internet auch an der Webadresse vorbei erreichbar“: Sie hat eigene Ports, Adressen oder Anrufe. Die Begrenzung auf das Firmennetz gilt nur für das Web, deshalb lehnt die Plattform sie ab. Nimm sie der App zuerst in ihren Einstellungen weg, oder lass sie nur Angemeldete öffnen.
- Die Anmeldung der Plattform geht bei dieser App nicht: Ihre Programme auf Handy und Computer melden sich selbst an und kämen daran nicht vorbei. Öffne sie stattdessen nur aus deinem Firmennetz.

## Details

- Wer entscheidet: Admins über alles. Manager entscheiden über Updates, Neustarts und Wiederherstellungen einer App, die nur für ihre Abteilungen und deren Teams offen ist, und über ihre Gruppen, solange alle davor und danach zu ihren Abteilungen gehören. Eine App für alle gehört keiner Abteilung. Manager entscheiden auch, wenn so eine App enger wird. Von wo sie sich weiter öffnen soll, wartet auf einen Admin. Installationen, Entfernen, Ports, weitere Adressen und neue eigene Apps warten auf einen Admin. Manager sehen so eine Änderung als „Wartet auf einen Admin“ und können sie nur lesen. Auditoren und Betrachter sehen die Regel und entscheiden nichts.
- Von wo sie sich öffnet: gilt für jede App mit Webadresse. Eine persönliche behält immer die Anmeldung der Plattform. Ein Agent schlägt es mit `setReach` vor (Ops tut es, wenn du sagst: „Mach das CRM nur aus dem Firmennetz erreichbar“). Eine Änderung, die niemand Neues hineinlässt, etwa **Nur aus deinem Firmennetz**, gilt von selbst. Eine, die eine App weiter öffnet, wartet immer auf eine Person.
- Dein Firmennetz: jedes Gerät im Netz der Plattform. Läuft sie auf eigenen Servern in eurem Büro, zählen auch die privaten Adressen dort dazu (10.x, 172.16 bis 172.31, 192.168.x und die entsprechenden IPv6-Adressen) und das IPv6-Netz der Server. Hat sie eine öffentliche Adresse, etwa wenn wir sie hosten, kommen Geräte im Büro über das Netz der Plattform hinein.
- **Alle** bei einer App hinter der Anmeldung der Plattform, die auf Gruppen begrenzt ist, lässt alle hinein: Die Änderung entfernt ihre Gruppen und sagt es.
- Der Assistent oder das Skript eines Admins setzt die Regel mit `setAccess`, und sie gilt sofort: `groups` ist die ganze Liste, `people` lässt einzelne Personen hinein oder nimmt sie heraus und ändert bei allen anderen nichts. Die Plattform führt diese Personen in einer eigenen Gruppe der App, die nirgends als Gruppe erscheint. Bittest du einen Agenten darum und nennst die Gruppe, öffnet er eine App sofort. Eigene Ideen warten auf dich.
- Mit der Anmeldung der Plattform davor: eine Seite unter `auth.cloud.example.com` vor der App, mit Name und Passwort des Kontos und dem Code vom Handy, wenn die Regeln ihn verlangen. Die Sitzung gilt 24 Stunden. Das passt für Apps ohne eigene Konten und ist bei persönlichen Apps der einzige Weg.
- Mit eigener Anmeldung über das Firmenkonto: Die App hat ihre eigene Anmeldeseite mit einem Knopf für das Konto der Plattform und behält ihre eigenen Rollen. Diesen Weg nutzen Apps mit Programmen für Handy und Computer ([Apps auf Handy und Computer nutzen](https://get.eigen-platform.com/docs/de/guide/phones.md)).
- Offen: alle mit dem Link, etwa für eine öffentliche Seite oder ein Formular. Wer in einer App mit eigenen Benutzern was darf, stellst du in der App ein.
- Offene Ports und weitere Adressen umgehen die Anmeldung der Plattform, weil sie für Geräte und Programme sind, die sich nicht im Browser anmelden können. Deshalb genehmigt ein Admin jeden einzelnen ([Einen Port für eine App öffnen](https://get.eigen-platform.com/docs/de/guide/ports.md)). Eine App hinter der Anmeldung der Plattform kann keine weitere Adresse haben.
- Regeln für die Anmeldung, der Code vom Handy und App-Passwörter: [Wie die Anmeldung funktioniert](https://get.eigen-platform.com/docs/de/guide/sign-in.md).

Reicht das nicht, etwa für nur eure Büros, einen Pfad für alle oder den Server eines Partners an einem Port, siehe [Festlegen, wer eine App erreicht und womit sie sich verbindet](https://get.eigen-platform.com/docs/de/guide/reach-rules.md).
