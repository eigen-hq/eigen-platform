# The console in German

The console is written in English and built once more in German (E-1133). The words stand here, one file per source file: `src/pages/backups/Backups.svelte` has its words in `i18n/de/pages/backups/Backups.svelte.txt`. How a file reads is at the top of [`words.ts`](words.ts).

- You changed a text: `npm run words` writes what is missing as `?` into these files. Put the German there. `make check` fails while one is missing.
- See it: `CELL_LANG=de make console-mock`.
- The words are source: keep every `{name}`, `${name}` and tag, put them where German wants them, and choose forms with the same code: `${n === 1 ? "App ist" : "Apps sind"}`.
- Names from the API, from people and from apps never go through here. Do not compare a text people read in the code (`day(x) === "Today"`): in German it is another one. The check finds it within a file.
- Where grammar needs more than words, a module gets a German one beside its words: `i18n/de/lib/deed.ts` stands in for `src/lib/deed.ts` and exports the same.

## How the console talks German

Like a colleague who knows IT, takes care of it and tells you about it. Read it aloud: would you say it like that across a desk? The person runs a small company, has no time and is no technician.

- **Du**, always. The platform speaks as **ich**, as in English.
- Say what the sentence means, not its words. Leave out what German does not need. Whole sentences, short ones, with a verb. No "bitte beachten", no "erfolgreich", no "durchführen", no noun where a verb does it ("Ich prüfe das", not "Die Prüfung wird durchgeführt").
- No exclamation marks, no dashes as punctuation (make two sentences), no "·". Quotes are „so“. No blame, no "leider", no "ups".
- Short, where it stands in little room: a button up to about 22 letters, a tab up to 14. One English word is one German word if there is one. German runs longer: cut a filler before you break a layout.
- Buttons and links are what one does: „Zurückholen“, „Jetzt sichern“, „Alle ansehen“. A yes says to what: „Ja, abmelden“.
- People without a gender: „Admin“, „alle im Team“, „wer angemeldet ist“, „die Person“. No „Nutzer“, no star, no colon, no „er/sie“.
- A title without a full stop stays without one, a sentence keeps it.
- Numbers, dates and times come from the code in the German form. With a time of day comes „Uhr“: `um ${clock(t)} Uhr`.
- ` Details: ` in a message stands before its technical part and stays exactly so: the code looks for it.
- Technical words stay where the English has them on purpose (TLS, DNS, SMTP, Kubernetes names, commands, file names).
- What somebody asks an agent (`ask.open("…")`, `suggest`) is said by the person: „Schau nach, warum das Backup fehlt.“
- What a failure was about (`doing="reading the notes"`) is a noun with its article that fits before „hat nicht geklappt“: „das Laden der Notizen“, „das Update von {title}“.

### The same word everywhere

| English | German |
|---|---|
| cell | Plattform (never „Zelle“); „hier“ where that is all it means; „alles hier“, „die ganze Plattform“ |
| app, your own app, catalog | App, eigene App, Katalog |
| machine (it runs the cell) | Server |
| device, computer (of a person) | Gerät, Computer |
| storage, room, memory of a machine | Speicher, Platz, Arbeitsspeicher |
| memory, note (of the agents) | Gedächtnis, Notiz |
| backup, back up, backed up | Backup, sichern, gesichert |
| bring back, restore | zurückholen |
| restore test, trial run | Probelauf |
| copy of the backups, place, target | Kopie, Ort, Ziel |
| emergency sheet | Notfallblatt |
| update, version, take back, undo | Update, Version, zurücknehmen, rückgängig machen |
| change, approve, approval, decline | Änderung, freigeben (or „Ja sagen“), Freigabe, ablehnen |
| request | Anfrage |
| sign in, sign-in, sign out, account | anmelden, Anmeldung, abmelden, Konto |
| password, one-time password, second factor, passkey | Passwort, Einmalpasswort, zweiter Faktor, Passkey |
| invite, link | Einladung, Link |
| team, department, group, role, right, access | Team, Abteilung, Gruppe, Rolle, Recht, Zugriff |
| admin, manager, auditor, viewer | Admin, Leitung, Prüfung, Einblick |
| guest, someone from outside | Gast, jemand von außen |
| agent, assistant, task, conversation | Agent, Assistent, Aufgabe, Gespräch |
| AI, model, provider, budget, spend | KI, Modell, Anbieter, Budget, Ausgaben |
| security, attack, protection | Sicherheit, Angriff, Schutz |
| vulnerability, finding, malware, quarantine | Sicherheitslücke, Fund, Schadsoftware, Quarantäne |
| in and out | Rein und raus |
| audit log, evidence | Protokoll, Nachweise |
| address, domain, record, certificate | Adresse, Domain, Eintrag, Zertifikat |
| mail, mailbox, sender | Mail, Postfach, Absender |
| settings, guide, knowledge, overview, map | Einstellungen, Anleitung, Wissen, Überblick, Karte |
| the company's IT | deine IT |
| provider of the cell, plan | Hosting, Tarif |

### Small words

Save Speichern · Cancel Abbrechen · Close Schließen · Copy Kopieren · Copied Kopiert · Add Hinzufügen · Remove Entfernen · Delete Löschen · Edit Bearbeiten · Change Ändern · Open Öffnen · Back Zurück · Download Herunterladen · Try again Noch einmal versuchen · Not now Jetzt nicht · Later Später · Done Fertig · See all Alle ansehen · Look Ansehen · Look into it Nachsehen · Fix it with me Bring es mit mir in Ordnung · One moment … Einen Moment … · Details Details · Yes Ja · No Nein · Keep it Behalten · just now gerade eben · never nie · nobody niemand
