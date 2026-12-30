> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Sehen, wie voll der Speicher ist

Sieh, was Platz braucht, was weg kann, wie lange der Platz reicht, und was die Plattform empfiehlt, wenn es eng wird.

Die Apps speichern ihre Daten auf den Festplatten der Server. Sind sie voll, lässt sich nichts mehr speichern, und Backups scheitern. Deshalb sagt es dir die Plattform früh.

Die Seite Speicher sehen alle, die die Plattform lesen dürfen. Eine Kopie zu entfernen oder zu löschen, was eine entfernte App hinterlassen hat, ist Sache der Admins.

## Die Seite lesen

1. Öffne Speicher, `https://console.cloud.example.com/storage`. Die Überschrift sagt, wie lange der Platz beim jetzigen Wachstum reicht oder dass er knapp wird.
2. **Was den Platz belegt** zeigt die Festplatte jedes Servers im selben Maßstab und so voll, wie sie ist: Eine doppelt so große Festplatte ist doppelt so groß gezeichnet. Von links liegen darin das System und die Programme, dann die Apps mit ihrem Logo, jede so groß wie ihr Platz; der Rest ist frei. Was die persönlichen Assistenten aufbewahren, ist ein eigener Teil. Eine Festplatte mit orangem Rand wird knapp, und **Platz schaffen** darunter zeigt die Wege. Unter jeder Festplatte steht dasselbe als Liste. Drück auf eine App, um ihre Dateien und ihre Datenbank zu sehen und sie zu öffnen, auf **System und Programme** oder auf den Namen des Servers. Ein gestrichelter Umriss gehört zu einem Server, der nicht antwortet. Backups liegen außerhalb der Plattform und belegen hier keinen Platz.
3. **Technische Details** führt die Festplatte jedes Servers auf und wie schnell sie voll wird. Der Tab **Server** zeigt deren Zustand, der Tab **Datenbanken** die Datenbanken.
4. **Wachstum** zeigt, wie voll die Platten heute sind, wie viel jeden Tag dazukommt und wann sie bei diesem Tempo voll sind. **Die letzte Woche** zeigt den Verlauf.

## Platz für Dateien

Manche Apps speichern Dokumente, Uploads und Aufnahmen in einem gemeinsamen Speicher. **Platz für Dateien** zeigt, wie viel davon belegt und wie viel frei ist. Die Größe ergibt sich von selbst: die halbe Festplatte, oder was dein Hosting enthält. Belegt wird der Platz erst, wenn Dateien kommen, und ein Teil der Platte bleibt immer für Datenbanken und System frei.

Ein Admin kann eine andere Größe festlegen:

1. Klicke auf **Platz für Dateien** und dann auf **Ändern**. Dort steht auch, welche Apps wie viel speichern.
2. Klicke noch einmal auf **Ändern**, wähle **Eigene** und leg die Größe fest. Die Zeile darunter sagt, was frei bleibt. **Automatisch** kehrt zur Größe zurück, die die Plattform wählt.
3. Klicke auf **Speichern**. Es gilt innerhalb einer Minute, nichts startet neu.

Eine kleinere Größe löscht nichts. Speichern die Apps schon mehr, können sie Dateien lesen und löschen, aber nichts Neues speichern, bis es wieder passt.

Ab 90 Prozent warnt die Plattform die Admins. Gib den Dateien hier mehr Platz, oder lösche Dateien in den Apps.

## Aufräumen

**Aufräumen** zeigt, was niemand mehr nutzt, jeweils mit dem Platz, der frei wird:

- Kopien, die aus Backups geöffnet wurden: **Entfernen** und dann **Kopie entfernen** löschen eine Kopie und ihre Daten sofort. Die ursprüngliche App bleibt, wie sie ist.
- Daten, die eine entfernte App hinterlassen hat: Wird sie entfernt und behält ihre Daten, bleiben Dateien und Datenbank für eine neue Installation auf der Plattform. Jede Kachel sagt, ob sie in einem Backup sind. **Löschen** und dann **Daten löschen** löscht sie endgültig. Ihre Backups bleiben, die App kann also aus dem neuesten zurückkommen.

Images von Programmen und erledigte Jobs räumen die Server selbst auf.

## Wenn es eng wird

Reicht der Platz weniger als zwei Wochen, oder sind die Platten zu 85 Prozent voll, empfiehlt die Plattform oben eine Sache, und auch die Seite Start sagt es:

- Reicht es, was entfernte Apps hinterlassen haben, und enthält ein Backup es noch, empfiehlt sie, das zu löschen. Sie sagt, welche Apps, wie viel frei wird und wie lange der Platz danach reicht. Klicke auf **Löschen** mit der Größe, dann sind die Daten weg, ihre Backups bleiben. **Andere Wege** zeigt den Rest.
- Wird es nur auf einem Server eng und andere haben Platz, empfiehlt sie, die App umzuziehen, die dort am meisten braucht. **Umziehen lassen** übergibt das einem Agenten.
- Sonst empfiehlt sie einen weiteren Server.

Schon früher, wenn jeder Server zu 75 Prozent voll ist, passt keine neue App mehr, was läuft, behält seinen Platz. **Platz für eine neue App** sagt dann, was wieder Platz schafft: aufräumen, wo das reicht, sonst ein weiterer Server.

Bevor es eng wird, öffnet **Mehr Platz** unter **Wachstum** die Wege dorthin. Sie stehen nebeneinander, jeder mit seinen Kosten und, solange die Platten voller werden, mit **Der Platz reicht dann**:

- **Noch ein Server**: Seine Festplatte kommt zu denen der Plattform dazu. Im Hosting stehen dort der Preis im Monat und die Größe der Platte laut deinem Hoster, und **Tarif öffnen** führt zur Seite deines Tarifs. Nennt der Hoster keinen Preis, sagt die Plattform, dass sie keinen kennt. Sonst führt **Server hinzufügen** zur Seite Server ([Einen Server hinzufügen](https://get.eigen-platform.com/docs/de/guide/machines.md)).
- **Aufräumen**: kostet nichts und macht frei, was unter **Aufräumen** steht. **Anzeigen** führt dorthin. Ist nichts aufzuräumen, fragt **Nachsehen lassen** einen Agenten, was niemand mehr braucht, und er fragt dich, bevor etwas verschwindet.

## Details

- Wie voll die Platten sind und wie schnell sie voller werden, misst die Plattform selbst, über die letzten 7 Tage. Ein Datum nennt die Seite nur, wenn sie gleichmäßig voller werden.
- Was jede App braucht, ist das, was ihre Volumes auf den Platten belegen, gemessen vom Speicher der Plattform. Ohne diesen Speicher misst eine Plattform keine App, und die Seite zeigt stattdessen den Platz, den jede reserviert hat.
- Was jemand in einer App löscht, gibt den Platz auf der Festplatte in der Nacht danach frei, nicht sofort.
- Der Platz für Dateien liegt auf der Festplatte eines Servers, ein zweiter vergrößert ihn nicht. Eine Plattform ohne eigenen Festplattenspeicher zeigt keinen Platz für Dateien.
- Agenten und Skripte nutzen `capacity`, `nodeUsage`, `getStorage`, `setFileRoom` und `removeLeftover`.
