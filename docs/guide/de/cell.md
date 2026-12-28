---
title: "Was die Plattform ist"
summary: "Der eigene Ort deiner Firma für ihre Apps: was dazugehört, wer dort arbeitet und was die Plattform für dich übernimmt."
english: 73e1ae66eb34
---

Die Plattform ist die eigene IT deiner Firma an einem Ort: die Apps, die ihr nutzt, die Konten zum Anmelden, die Backups eurer Daten und die Server, auf denen alles läuft. Sie gehört nur euch, keine andere Firma teilt sie mit euch. Den Betrieb übernimmt sie selbst, eine IT-Abteilung brauchst du nicht.

## Was dazugehört

- Apps: die Software, die deine Firma ausgesucht hat, aus dem Katalog oder eigene. Jede hat ihre eigene Adresse, zum Beispiel `wiki.{{domain}}`.
- Personen: ein Konto pro Person, für alle Apps. Man meldet sich einmal auf der Anmeldeseite an, `https://auth.{{domain}}`, und braucht kein weiteres Passwort pro App (Anleitung: Wie die Anmeldung funktioniert).
- Server: Darauf läuft alles, gemietet oder bei euch im Büro. Mehr Server geben den Apps mehr Platz (Anleitung: Einen Server hinzufügen).
- Backups: Kopien der Daten jeder App, außerhalb der Plattform aufbewahrt (Anleitung: Wie Backups deine Daten schützen).
- Agenten: Sie arbeiten hier für dich. Ops kümmert sich um die Apps und beantwortet deine Fragen, Packer verpackt deine eigenen Apps (Anleitung: Die Agenten fragen).

## Was die Plattform für dich übernimmt

- Jede App bekommt eine Adresse mit einem Zertifikat, das sich von selbst erneuert, die gemeinsame Anmeldung, einen abgegrenzten Bereich und was sie sonst braucht, etwa eine Datenbank oder Mail.
- Sie prüft, ob jede App antwortet, startet neu, was hängt, und macht ein Update rückgängig, das einer App schadet.
- Sie sichert jede App mit Daten und prüft laufend, ob die Backups funktionieren.
- Sie hält die Apps nachts aktuell (Anleitung: Apps aktuell halten).
- Geht etwas schief, sieht Ops nach, behebt, was sich rückgängig machen lässt, und fragt dich beim Rest (Anleitung: Wie Änderungen ablaufen).

## Was bei dir bleibt

Du entscheidest, was deine Firma nutzt und wer es öffnen darf: welche Apps, welche Personen, wer was tun darf (Anleitung: Wer was darf). Du genehmigst, was sich nicht rückgängig machen lässt, was nach außen geht und was Geld kostet. Die Console zeigt dir alles und fragt, wenn sie dich braucht: `https://console.{{domain}}`.
