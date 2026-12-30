> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Agenten in deinen Apps arbeiten lassen

Bitte Ops oder deinen eigenen Assistenten, in einer App etwas zu erstellen, zu ändern oder zu löschen, in deinem Namen und mit deinen Rechten dort.

Die Agenten arbeiten für dich in den Apps der Plattform: „Leg in Kaneo eine Aufgabe für das Angebot Müller an, fällig Freitag“, „Schließ alle Tickets in Projekt X, die älter als ein Jahr sind“, „Teile den Ordner Angebote mit dem Vertrieb“. Sie arbeiten in deinem Namen, mit deinen Rechten in dieser App: Sie sehen nur, was du dort sehen darfst, und tun nur, was du darfst. Dein eigener Assistent arbeitet genauso.

Bevor du anfängst: Alle, die hier arbeiten, können den Agenten fragen ([Hilfe vom Agenten bekommen](https://get.eigen-platform.com/docs/de/guide/get-help.md)) oder den eigenen Assistenten ([Deinen eigenen Assistenten verbinden](https://get.eigen-platform.com/docs/de/guide/assistant.md)). Ohne die Rolle Admin liest der Agent in den Apps für dich und fügt etwas hinzu. Was ändert oder löscht, machst du in der App selbst oder über deinen eigenen Assistenten. In den Apps ist dafür nichts einzurichten.

## Fragen

1. Frag Ops unter Agenten, `https://console.cloud.example.com/agents`, in deinen eigenen Worten. Nenn die App.
2. Ops liest zuerst, in deinem Namen: was da ist und wie die Aufgabe in der App geht, aus ihren Tools, ihrer eigenen API oder ihrer Kommandozeile.
3. Alles, was ändert oder löscht, kommt als eine Karte, die sagt, was in welcher App passiert, bei mehreren Dingen Schritt für Schritt. Kann die App es selbst sagen, liest du ihre eigenen Worte, etwa „Rechnung 2026-041 an Bäckerei Sommer senden“.
4. Klicke auf **Ja, mach das**.

Ergebnis: Die Schritte laufen in deinem Namen. Ops antwortet mit dem, was die App erstellt oder geändert hat (Nummern, Titel), aus der Antwort der App selbst.

Du musst nicht dabeibleiben. Worum du gebeten hast, geht weiter, wenn du den Browser schließt oder dich abmeldest, eine Woche lang ab deiner letzten Nachricht in der Aufgabe. Um es zu beenden, klicke bei der Aufgabe auf **Stoppen**. Ein neues Passwort oder **Überall abmelden** hält alles an, bis du wieder schreibst, und einen Assistenten abzumelden hält an, worum du über ihn gebeten hast.

Lesen läuft sofort, ebenso Tools einer App, die nur etwas hinzufügen. Nichts, was ändert oder löscht, läuft vor deiner Genehmigung, außer du lässt solche Aufrufe von selbst laufen (siehe unten). Hat Ops eine App in deinem Namen gelesen, gehört die Aufgabe nur dir: Nur du antwortest dort, und nichts davon verlässt die Plattform, außer du bittest darum oder sagst ja dazu.

## Einen Aufruf, den du jede Woche genehmigst, von selbst laufen lassen

Behebt Ops in einer App immer wieder dasselbe, etwa ein Konto freizuschalten, das der Abgleich mit dem Verzeichnis gesperrt hat, musst du es nicht jedes Mal genehmigen. Einstellen können das nur Admins.

1. Kreuze auf der Karte des Plans unter dem Schritt **Einen solchen Aufruf** in der App **ab jetzt ohne Nachfrage ausführen** an. Enthält der Plan mehrere ähnliche, etwa zwei Personen freizuschalten, gilt ein Haken für alle und nennt die Schritte.
2. Der Aufruf erscheint in Teilen. Jeder Teil bleibt genau so, außer du klickst darauf: Dann steht dort **beliebig**, und er darf beim nächsten Mal anders sein. Klicke bei „enable jonas“ auf jonas, dann darf Ops von selbst andere Personen freischalten, aber nie etwas anderes tun. Wo ähnliche Schritte sich unterscheiden, ist dieser Teil schon offen.
3. Lies die drei Zeilen unter den Teilen: was die Regel erlaubt, dass die App vor jedem Lauf gesichert wird, und was sie nie erlaubt. Mit deiner Genehmigung stehst du dafür ein, dass solche Aufrufe niemandem mehr Rechte geben und kein Geld bewegen: Das sieht die Plattform einem Aufruf nicht an.
4. Klicke auf **Ja, mach das**.

Ergebnis: Der Plan läuft, und ab dann läuft so ein Aufruf im Namen der Person, für die die Aufgabe ist, als Änderung: zuerst ein Backup der App, dann der Aufruf, dann die Prüfung, ob die App gesund ist. Jeder steht unter Änderungen, `https://console.cloud.example.com/changes`, mit der Antwort der App und dem Backup von kurz davor, und Ops nennt beides in seiner Antwort. Die Seite der App führt die Regel unter **Was Agenten hier ohne Nachfrage tun** auf (öffne **Technische Details**). Mit **Rückgängig** warten solche Aufrufe wieder auf dich. Setzt du den Haken nicht, wird derselbe Aufruf 30 Tage lang nicht wieder angeboten.

Manche Schritte bieten das nie an und sagen darunter mit **Fragt dich jedes Mal** den Grund: ein Aufruf in einer App ohne Backups, einer, der löscht, einer mit einer Web- oder Mailadresse oder einer, der laut der App etwas außerhalb der Plattform erreicht, ein POST, von dem die App nicht sagt, dass er nur etwas erstellt, und ein Tool der App, das sie nicht als auf die Plattform begrenzt oder das sie als zerstörend kennzeichnet. Diese warten immer auf dich.

Soll eine Zeit lang wieder jeder Aufruf auf dich warten, ohne dass du die Regeln zurücknimmst, stell unter Agenten **In einer App arbeiten** auf **Fragt dich** ([Festlegen, was die Agenten dürfen](https://get.eigen-platform.com/docs/de/guide/crew.md)).

## Wenn eine App einen Schlüssel von dir braucht

Mehrere Apps aus dem Katalog erstellen von selbst einen Schlüssel für dich, wenn ein Agent dort das erste Mal für dich arbeitet, darunter Documenso, ERPNext, Kaneo, listmonk und Paperless. Öffne die App vorher einmal, damit sie dich kennt. Mehr ist nicht zu tun.

Manche Apps nehmen nur Schlüssel, die du selbst darin erstellst: Forgejo etwa oder eine App, die du mitgebracht hast. Dann sagt Ops das und bittet dich einmal je App um einen:

1. Erstelle in der App, in deinen eigenen Einstellungen, einen Schlüssel: ein API-Token, Zugangstoken oder App-Passwort, mit den Rechten, die die Aufgaben brauchen.
2. Die Karte von Ops hat ein Feld dafür: Füge den Schlüssel dort ein und klicke auf **Ja, mach das**. Er geht nur an die App, Ops sieht ihn nie.

Ergebnis: Ab dann arbeiten Agenten und dein eigener Assistent mit diesem Schlüssel in deinem Namen in der App. Löschst du ihn dort, ist es damit vorbei.

## Wenn es nicht klappt

- „Ich brauche ein Wort von ..., bevor ich in ... weitermache“: Deine letzte Nachricht in dieser Aufgabe ist mehr als eine Woche alt, oder du wurdest seitdem überall abgemeldet, hast ein neues Passwort bekommen oder den Assistenten abgemeldet, über den du geschrieben hast. Antworte bei der Aufgabe, dann macht Ops weiter.
- „Von hier aus geht in ... nichts im Namen von ...“: Eine App oder der Agent von jemand anderem hat diese Aufgabe begonnen, oder es geht um einen Alarm. Bitte in einem eigenen Gespräch darum.
- „... erkennt die Anmeldung der Plattform für ... nicht an“: Die App braucht einen Schlüssel von dir (siehe oben).
- Die App kennt dich noch nicht, mit deinem Namen dabei: Öffne sie einmal und frag dann noch einmal.
- Die App hat deinen Schlüssel abgelehnt: Er wurde dort gelöscht, oder ihm fehlt ein Recht. Erstelle einen neuen.
- „... fragt vorher“: Was der Schritt tut, liest sich inzwischen anders, etwa weil jemand die Rechnung geändert hat oder weil ein früherer Schritt des Plans zuerst dran war. Von diesem Schritt ist nichts passiert. Ops zeigt ihn dir noch einmal, wie er jetzt ist.
- Die App lehnt einen Schritt ab: Du hast dort kein Recht dafür. Frag die Person, der die App gehört, oder einen Admin der App.
- Ops findet keinen Weg hinein: Die App hat keine Tools, keine Beschreibung ihrer API und keine Kommandozeile, die Ops lesen kann. Ops sagt, was es versucht hat.

## Details

- Ops findet eine Operation in der Beschreibung, die die App von ihrer API liefert (`findAppApi`), oder in ihrer Dokumentation und ruft sie auf (`callAppApi`). Nur GET und HEAD lesen. Jeder andere Aufruf und jedes Tool einer App, das etwas zerstören kann, ist ein Schritt eines Plans (`runPlan`, Schritt `call` oder `tool`), der im Namen der Person läuft, die ihn genehmigt, außer eine Regel der App erlaubt ihn.
- Was die Plattform verlässt, geht nur dann sofort hinaus, wenn du genannt hast, an wen: eine Adresse oder eine Person von hier mit Namen. „Beantworte die Mail von Müller“ wartet einmal, und die Karte zeigt die Adresse, „Antworte mueller@example.com“ nicht. So kann ein Text in einer App keinen Agenten dazu bringen, deine Daten irgendwohin zu schicken.
- Eine Regel behält den genehmigten Aufruf: dieselbe App, dieselbe Methode und derselbe Pfad, dieselben Header, dieselben Felder im Inhalt, dasselbe Tool mit denselben Argumenten. Ein geöffneter Teil nimmt jeden einfachen Wert derselben Art (ein Wort, einen Namen, eine ganze Zahl), nie einen Pfad, einen Link oder mehrere Wörter mit Sonderzeichen. Beschreibt die App ihre API, öffnen sich im Pfad nur die Teile, die sie dort als Parameter nennt, eine Regel erreicht also immer dieselbe Operation. Sie gilt nur in einer Aufgabe für einen aktiven Admin, die nicht über einen Assistenten begonnen wurde, und nicht, solange eine andere Änderung derselben Aufgabe gescheitert ist, abgelehnt wurde oder noch läuft. Dein eigener Assistent hat nichts von diesen Regeln: Er arbeitet ohnehin in deinem Namen.
- Was zur Regel werden darf, entscheiden Tatsachen: die Methode (PUT und PATCH setzen etwas, ein POST kann alles tun, außer die App sagt, dass er etwas erstellt, ein DELETE entfernt), die Beschreibung der App von ihrer API (Felder für eine Mailadresse oder einen Link, Rückrufe) und wie sie ihre Tools kennzeichnet. Ob ein Aufruf jemandem mehr Rechte gibt oder Geld bewegt, steht in keinem Aufruf und keiner Beschreibung: Dafür stehst du ein.
- Die Änderung zu einem Aufruf nach einer Regel enthält den Aufruf selbst, von der Antwort der App aber nur den Status: Der Rest bleibt in der Aufgabe. Um einen rückgängig zu machen, stelle das Backup wieder her, das die Änderung nennt ([Daten aus einem Backup wiederherstellen](https://get.eigen-platform.com/docs/de/guide/restore.md)). Eine App, die nach dem Aufruf nicht mehr gesund ist, behält ihre Daten, bis du entscheidest, und das Backup ist genannt.
- Eine App, die fragt, bevor sie etwas sendet oder löscht, wird nach ihren Worten gefragt, wenn Ops den Schritt plant, und dein Ja beantwortet sie: ein Ja, kein zweites in der App. So ein Schritt wartet immer auf dich, auch wenn du um die Aufgabe gebeten hast. Kann dein Assistent dir eine Frage stellen, zeigt er dir die der App. Bei jedem anderen wartet der Schritt als Karte in der App.
- Ein Inhalt oder Argumente mit demselben Schlüsselwort zweimal werden abgelehnt: Die App könnte das andere lesen.
- Eine App hinter der Anmeldung der Plattform kennt dich dadurch oder über deinen Schlüssel, wenn du ihr einen gegeben hast. Nextcloud nimmt die Anmeldung der Plattform als deine und erstellt dein Konto dort, wenn du es nie geöffnet hast: Der erste Aufruf dauert dann etwa eine halbe Minute. Andere Apps mit eigener Anmeldung bekommen ein Token von dir nur für diese App, einen Schlüssel, den die App für dich erstellt, oder deinen eigenen. Ein von der App erstellter Schlüssel hat deine Rechte dort und nicht mehr. Die Plattform bewahrt ihn auf, kein Agent oder Assistent sieht ihn je.
- Dein eigener Assistent ruft dieselben Operationen über die MCP-Adresse der Plattform auf, und seine Aufrufe laufen sofort: Er gehört dir. Einen Schlüssel sieht er nie, er gibt dir einen Link, um ihn einzugeben. `listMyAppKeys` listet die Apps mit einem auf, `removeMyAppKey` entfernt einen.
- Nicht möglich ist Arbeit, die eine App für eine andere tut, während niemand angemeldet ist: Es gibt niemanden, in dessen Namen sie liefe.
