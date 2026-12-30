> Verzeichnis aller Seiten: https://get.eigen-platform.com/docs/de/llms.txt

# Einer App Zugriff auf ein Gerät im Büro geben

Lass eine App mit einem Drucker, einem NAS oder einem anderen Gerät im Büronetz sprechen, und mit nichts sonst dort.

Eine App erreicht das Internet, aber nichts im Netz deiner Firma, bis ein Admin es erlaubt. Das ist sinnvoll, wenn die Plattform auf eigenen Servern neben dem Gerät steht: Die Dokumenten-App legt Scans auf dem NAS im Büro ab, das Wiki meldet Personen über das Verzeichnis im Büro an, eine Überwachung prüft die Drucker.

## Sehen, was eine App erreicht

1. Öffne Apps, `https://console.cloud.example.com/apps`, und klicke auf die App.
2. Klicke unter **Schutz** auf **Internet**: zuerst „Das Internet“, dann eine Zeile für jedes Gerät, das sie erreichen darf, etwa „Dateiserver im Büro“ mit seinem Port. Die Adressen stehen unter **Technische Details**.

## Ein Gerät erreichen lassen

Bevor du anfängst: Du brauchst die IPv4-Adresse des Geräts, etwa 192.168.1.20, oder seinen vollen Namen in deinem Netz, etwa nas.office.lan.

1. Klicke auf der Seite der App unter **Schutz** auf **Internet** und dann auf **Gerät hinzufügen**.
2. Wähle die Art: Dateiserver, Verzeichnis (LDAPS), Drucker oder NFS-Freigabe. Oder gib den Port ein und wähle TCP oder UDP.
3. Schreib unter **Was es ist** in deinen Worten, etwa „Dateiserver im Büro“, und gib **Adresse oder Name** ein. Klicke auf „Zur Liste hinzufügen“.
4. Klicke auf **Speichern**. Das kann nur ein Admin, auch bei einer persönlichen App.

Ergebnis: Die Zeile steht auf angefragt und, sobald die Änderung durch ist, auf „Firmennetz“.

Tipp: Oder bitte Ops im Fragefeld, etwa „Die Scan-App erreicht unser NAS nicht“. Ops liest das Log der App, findet die Adresse, die nicht antwortet, und schlägt dieselbe Änderung vor.

## Wieder beenden

1. Klicke auf der Seite der App unter **Schutz** auf **Internet** und dann auf **Gerät hinzufügen**, um die Liste wieder zu öffnen.
2. Klicke beim Gerät auf **Entfernen** und dann auf **Speichern**.

## Wenn es nicht klappt

- Die Console lehnt die Adresse ab: Sie liegt nicht in einem Firmennetz oder gehört zur Plattform selbst. Die Console sagt, was davon und warum. Hinzufügen lassen sich nur Adressen in 10.x, 172.16 bis 172.31 und 192.168.x und, sobald die Server IPv6 haben, die IPv6-Adressen deines Netzes.
- Ein Server im Internet ist nicht erreichbar: Er braucht keinen Eintrag als Gerät, nur seinen Port. Frag Ops: Steht im Log einer App eine Verbindung ins Internet mit Zeitüberschreitung, schlägt ein Agent den fehlenden vor.
- Ein Name wird nicht angenommen: Gib den vollen an, etwa nas.office.lan, nicht „nas“. Einen Namen mit .local am Ende gibt sich das Gerät selbst, und den hört die Plattform nicht. Nimm die Adresse oder den Namen, den dein Router dem Gerät gibt.
- Ein Name funktioniert nicht: Der DNS-Server in deinem Netz, den die Server der Plattform fragen, kennt ihn nicht. Gib stattdessen die Adresse an.
- Es ist „ein öffentlicher Name“: Auch das öffentliche DNS führt ihn zum Gerät. Wer dieses DNS verwaltet, könnte ihn später auf ein anderes Gerät in deinem Büro zeigen lassen. Nimm den Namen, den Router oder Verzeichnis dem Gerät geben, etwa nas.fritz.box oder nas.lan, oder gib seine Adresse an und reserviere sie im Router (DHCP-Reservierung), damit sie sich nie ändert.
- Das öffentliche DNS ließ sich nicht fragen: Die Plattform prüft jeden Namen dort, und dein Netz lässt solche Fragen nicht hinaus. Versuch es noch einmal, oder gib die Adresse mit DHCP-Reservierung an.
- Eine IPv6-Adresse wird abgelehnt: Die Server der Plattform haben noch keine. Gib die IPv4-Adresse des Geräts oder seinen Namen an. Bekommt ein Server IPv6 aus deinem Netz, übernimmt die Plattform es innerhalb von Minuten, ohne neue Installation. Eine nur mit IPv4 installierte Plattform lehnt weiter ab.
- In der Zeile steht orange, dass ein Name nicht mehr aufgelöst wird: Die App erreicht weiter die letzte Adresse. Bitte die Person, die euer Netz betreut, das zu beheben, oder gib die Adresse an.
- Eine Kopie einer App erreicht kein Gerät, egal was das Original erreicht.

## Details

- Arten und ihre Ports: Dateiserver 445, Verzeichnis (LDAPS) 636, Drucker 631, NFS-Freigabe 2049. „Alle Ports“ öffnet jeden Port und Ping zu dieser Adresse, für eine Überwachung.
- **Adresse** nimmt eine IPv4-Adresse, einen Bereich ab seiner ersten Adresse, etwa 192.168.1.0/24, für mehrere Geräte, oder den vollen Namen eines Geräts in deinem Netz. Haben die Server IPv6, geht auch eine IPv6-Adresse, etwa fd00::20, oder ein Bereich von /48 oder kleiner, etwa das /64 deines Büronetzes. Ein Bereich öffnet nie die Server der Plattform selbst: Bei IPv6 lässt er das ganze /64 jedes Servers aus, und einer innerhalb davon wird abgelehnt. Gib diese Geräte einzeln an. **Technische Details** unter der Liste zeigt Bereich, Ports und Protokoll jeder Zeile.
- Die Plattform schlägt einen Namen beim Vorschlag nach und dann jede halbe Minute, die App folgt dem Gerät also, wenn sich seine Adresse ändert. Sie folgt nur Namen, die das DNS eures Büros selbst beantwortet: Wechselt ein Name auf eine Adresse, die ihm auch das öffentliche DNS gibt, behält die App die letzte, und die Zeile sagt, warum. Dort steht auch, wohin der Name gerade zeigt, etwa „nas.office.lan (192.168.1.20)“, mit IPv6 auch diese Adressen. Jede davon wird geprüft wie eine eingetippte.
- In der Genehmigung steht: „Erreicht Dateiserver im Büro in deinem Netz: 192.168.1.20, Port 445“.
- Immer zu: Loopback, Link-Local-Adressen samt der Metadaten-Adresse der Cloud 169.254.169.254, das eigene Netz der Plattform (10.42.0.0/16, 10.43.0.0/16) und ihre Server. Ein Bereich, in dem ein Server liegt, öffnet sich ohne ihn, auch bei einem, der später dazukommt.
- Nach außen erreicht eine App das Internet auf den Ports 80 und 443 und die Ports, die sie angibt, auch über IPv6, sobald die Server es haben, dazu die Dienste der Plattform, um die sie gebeten hat: Datenbank, Mail, Modelle und den TURN-Server. Über IPv6 bleibt das Netz der Server (ihr /48) außen vor, in dem auch deine eigenen Geräte Adressen aus dem Internet haben: Dort erreicht sie nur die Geräte, die du hier hinzufügst.
