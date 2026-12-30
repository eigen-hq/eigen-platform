> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Von außen auf die Datenbank einer App zugreifen

Sieh, wie groß jede Datenbank ist und wie schnell sie wächst, gib einem Auswertungsprogramm, einem Laptop oder einem anderen Server einen eigenen Zugang, und betreibe eine Datenbank, die sich mehrere Apps teilen.

Ein Auswertungsprogramm wie Metabase, Power BI oder Excel, ein Datenbankprogramm auf dem Laptop oder ein anderer Server deiner Firma muss vielleicht die Daten einer App lesen. Gib jedem einen eigenen Zugang. Die Plattform betreibt die Datenbank (PostgreSQL, MariaDB oder MySQL) und hält sie zu, bis ein Admin sie für ein Programm öffnet.

## Sehen, wie groß jede Datenbank ist

Admins öffnen Datenbanken, `https://console.cloud.example.com/databases`: Jede ist ein Fass auf dem Server, auf dem sie liegt, so groß wie ihr Platz und so voll, wie sie ist, alle im selben Maßstab. Der Deckel zeigt die App, zu der sie gehört. Die Liste darunter nennt die anderen Apps und die Programme mit einem eigenen Zugang. Bei einem gestrichelten Fass misst die Plattform die Größe nicht. **Wachstum** zeigt die, die am meisten wachsen. Klicke auf eine für Art, Größe und Wachstum. Oder frag Ops im Fragefeld, etwa „Welche Datenbank wächst am schnellsten?“: Es antwortet mit denselben Zahlen aus den Messungen der Plattform.

Hinweis: Die Größe einer PostgreSQL-Datenbank liest die Plattform einmal pro Stunde, Wachstum gibt es, sobald zwei Tage einen Messwert haben. MariaDB und MySQL zeigen ihren Platz, aber noch keine Größe. Agenten und Skripte nutzen `listDatabases`.

## Einem Programm Zugriff geben

1. Öffne Datenbanken, `https://console.cloud.example.com/databases`, und tippe auf die Datenbank der App.
2. Klicke unter **Programme von außen** auf **Einem Programm Zugriff geben**. Die gleichnamige Karte auf der Seite hat denselben Knopf und fragt, welche Datenbank.
3. Benenne es nach dem, was sich verbindet, etwa `power-bi`.
4. Ab Werk liest es nur. Setz den Haken bei **Darf Daten ändern**, damit es schreiben kann.
5. Verbindet es sich von außerhalb des Netzes der Plattform, setz den Haken bei **Aus dem Internet**.
6. Klicke auf **Zugang erstellen**. Wähle den Reiter deines Programms und kopiere, was dort steht. Kopiere das Passwort jetzt, es wird nie wieder gezeigt.
7. Klicke auf **Fertig**.

Ergebnis: Das Programm steht unter **Programme von außen**, mit seiner App, dem, was es darf, und wie man es erreicht.

Hinweis: Mit einem Zugang aus dem Internet erreichen alle die Datenbank, die das Passwort haben. Lass es nur lesen, wo das geht, und entferne es, wenn es niemand mehr braucht.

## Einen Zugang entfernen

1. Klicke unter Datenbanken bei **Programme von außen** neben dem Programm auf **Entfernen** und dann auf **Zugang beenden**. Er ist sofort weg, und mit dem letzten schließt sich die Datenbank wieder.

## Eine Datenbank für mehrere Apps

Mehrere Apps können sich eine teilen, etwa ein Shop und sein Auswertungsprogramm.

1. Öffne Netzwerk, `https://console.cloud.example.com/in-and-out`, klicke auf **Datenbanken und Zugänge** und unter **Eigene Datenbanken der Plattform** auf **Neue Datenbank**.
2. Tippe auf die Art. PostgreSQL ist voreingestellt. Nimm MariaDB oder MySQL nur für eine App, die dafür gemacht ist.
3. Tippe auf die Größe, gib den Namen ein und klicke auf **Hinzufügen**.
4. Nenne sie im Manifest der App: `needs.sharedDatabase: <name>`.

Ergebnis: Sie steht unter Apps und in der Liste, und sobald sie bereit ist, steht dort, dass sie läuft.

## Wenn es nicht klappt

- Datenbanken ist leer: Keine App der Firma hat eine.
- Eine persönliche App fehlt in der Liste: Die Person, der sie gehört, öffnet ihre Datenbank auf der Seite der App, nur für die eigenen Geräte ([Eine App nur für dich nutzen](https://get.eigen-platform.com/docs/de/guide/personal-apps.md)).
- „Access denied“ (MariaDB), „Authentication requires secure connection“ (MySQL) oder „SSL required“ (PostgreSQL): Das Programm hat sich ohne Verschlüsselung verbunden. Schalte SSL oder Verschlüsselung ein, ohne das Zertifikat zu prüfen.
- „Authentication plugin 'caching_sha2_password' cannot be loaded“: Der MySQL-Treiber des Programms ist älter als 8.0. Aktualisiere ihn.
- Es verbindet sich sonst nicht: Prüfe Adresse und Port, ob bei einem aus dem Internet der Haken dafür gesetzt ist, und ob die Firewall deines Anbieters den Port durchlässt ([Einen Port für eine App öffnen](https://get.eigen-platform.com/docs/de/guide/ports.md)). Bei einer gehosteten Plattform geschieht das innerhalb weniger Minuten von selbst.
- „Access denied“ oder „login rejected“ beim Zugang der App selbst oder des Administrators: An diesem Port gelten nur die Zugänge für Programme. Gib dem Programm einen und nutze ihn.
- Der Name wird bei MySQL abgelehnt: Dort sind höchstens 24 Zeichen erlaubt.
- Das Passwort ist weg: Entferne den Zugang und erstelle ihn neu.
- **Neue Datenbank** lehnt den Namen ab: MariaDB und MySQL behalten `mysql`, `sys`, `information_schema` und `performance_schema` für sich. Nimm einen anderen, etwa `mysql-data`.

## Details

- **Zugänge für Geräte und Programme** auf der Seite Netzwerk zeichnet alles, was ein Laptop, ein anderer Server oder ein Auswertungsprogramm nutzen kann (Anmeldung, Modelle, Mail, Datenbanken), jeweils zu oder offen und für wie viele. **Datenbanken und Zugänge** führt dort die Programme mit einem Zugang auf. Erstellt wird er unter Datenbanken.
- Eine Datenbank bekommt von selbst mehr Platz, bevor sie vollläuft. Bleibt eine trotzdem voll stehen, etwa bei einem großen Import, bekommt sie Platz und startet von selbst wieder, solange auf den Festplatten welcher ist. Ist keiner mehr da, sagt es die Seite der App.
- Der Name eines Programms besteht aus Kleinbuchstaben, Ziffern und Bindestrichen, beginnt mit einem Buchstaben und hat höchstens 30 Zeichen (bei MySQL 24). Der Zugang heißt `outside_<name>`. Er liest alles in der Datenbank der App. Darf er schreiben, fügt er Zeilen hinzu, ändert und löscht sie. Tabellen ändert er nie, und Rechte je Tabelle gibt es nicht.
- Die Reiter: Power BI und Excel (Server als Adresse und Port, etwa `cell.mesh.internal:3306`; für MariaDB nimm die Quelle MySQL); DBeaver und Metabase, eine JDBC-URL (`jdbc:postgresql://...?sslmode=require`, `jdbc:mariadb://...?sslMode=trust`, `jdbc:mysql://...?sslMode=REQUIRED`); ein Link für Code (`postgresql://<user>:<password>@<address>:<port>/<database>?sslmode=require`, `mysql://...?ssl-mode=REQUIRED`); die Kommandozeile (`psql`, `mariadb ... --ssl`, `mysql ... --ssl-mode=REQUIRED`).
- Verbindungen gibt es nur verschlüsselt (TLS). Programme dürfen das Zertifikat nicht prüfen: Jede Datenbank hat ihr eigenes, das nicht von der Zertifizierungsstelle der Plattform signiert ist.
- An diesem Port gelten nur die Zugänge der Programme. Der Zugang der App selbst und der des Administrators werden abgewiesen, ein Passwort aus den Einstellungen einer App öffnet die Datenbank von außen also nicht. Apps auf der Plattform verbinden sich wie bisher.
- Die Datenbank bekommt innerhalb einer Minute nach dem ersten Zugang einen eigenen Port, den ersten freien ab 5432 bei PostgreSQL und ab 3306 bei MariaDB und MySQL. Aus dem Netz der Plattform verbindet man sich mit `cell.mesh.internal:<port>`, aus dem Internet mit `<cell address>:<port>`. Geräte treten dem Netz mit dem Programm Tailscale bei, eingestellt auf `mesh.cloud.example.com`, und mit einem Konto in der Gruppe `cell-mesh` oder `cell-admins`. In der Console verwaltest du sie nicht.
- Entfernst du einen Zugang, enden bei MariaDB und MySQL seine offenen Verbindungen. Mit dem letzten schließen sich Port und Adresse. Entfernst du eine App, sind ihre Zugänge weg, und eine neu installierte mit dem Namen bleibt zu, bis ein Admin sie öffnet. Agenten haben dafür kein Tool.
- Eine geteilte Datenbank: Eine App, die sie nutzt, bekommt dieselben Einstellungen wie für eine eigene (bei MariaDB und MySQL das Schema `mysql`, Port 3306). Alle Apps nutzen einen Zugang als Eigentümer, sie lesen und ändern also gegenseitig ihre Tabellen. Sie wird für sich gesichert, wiederhergestellt und zurückgerollt, nicht mit einer App, und aktualisiert sich mit dem Image der Plattform für ihre Art. Größen sind 1, 5, 20 oder 100 GB, MariaDB und MySQL behalten die gewählte. Ihr Name hat höchstens 40 Zeichen. Eine App, die sie nutzt, läuft dort, wo die Daten liegen, oder wartet und sagt, warum. Zwischen eigener und geteilter Datenbank kann eine App nicht wechseln, und persönliche Apps und Kopien können keine teilen. Solange eine App sie nutzt, lässt sie sich nicht entfernen, und wird eine App entfernt, bleiben die Daten. Programme von außen erreichen sie wie die Datenbank einer App. Ops kann im Fragefeld auch eine vorschlagen.
