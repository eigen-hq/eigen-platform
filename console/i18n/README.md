# The console in German

The console is written in English and built once more in German (E-1133). The words stand here, one file per source file: `src/pages/backups/Backups.svelte` has its words in `i18n/de/pages/backups/Backups.svelte.txt`. How a file reads is at the top of [`words.ts`](words.ts).

- You changed a text: `npm run words` writes what is missing as `?` into these files. Put the German there. `make check` fails while one is missing. Another language starts with `ready: false` in [`files.ts`](files.ts): nobody gets it yet, and the check only counts what it lacks.
- See it: `CELL_LANG=de make console-mock`. `CELL_LANG=de make a11y` looks at its pages, without what opens over them.
- The words are source: keep every `{name}`, `${name}` and tag, put them where German wants them, and choose forms with the same code: `${n === 1 ? "App ist" : "Apps sind"}`. Code that uses a name the file does not know is refused.
- `plural(n, "app")` puts an s behind the noun in English. In German both forms stand there: `App|Apps`, in the dative `${plural(n, "Server|Servern")}`.
- A text that starts with a comma may lose it: `, and ${n} more` becomes ` und ${n} weitere`.
- A word that several files use stands once in [`de/common.txt`](de/common.txt). A file's own words come first, where the shared one does not fit.
- A lone word may be a text or a name of the code: with a `[place] Word` before it, it waits for your decision, and `=` leaves it as it is.
- Names from the API, from people and from apps never go through here. Do not compare a text people read in the code (`day(x) === "Today"`): in German it is another one. The check finds it within a file.
- Where grammar needs more than words, a module gets a German one beside its words: `i18n/de/lib/deed.ts` stands in for `src/lib/deed.ts` and exports the same.

## How the console talks German

Like a colleague who knows IT, takes care of it and tells you about it. Read it aloud: would you say it like that across a desk? The person runs a small company, has no time and is no technician.

- **Du**, always. The platform speaks as **ich**, as in English.
- Say what the sentence means, not its words. Leave out what German does not need. Whole sentences, short ones, with a verb. No "bitte beachten", no "erfolgreich", no "durchführen", no noun where a verb does it ("Ich prüfe das", not "Die Prüfung wird durchgeführt").
- No sentence without a gain (E-1147, the rule is in `CLAUDE.md`, "Every message is a moment of the product"). It holds in both languages: when the German sounds like filler, the English is too, so delete it there. What one can read but need not is called „Details“, or by what it is („Fehlermeldung“, „Aufgabe“), without a sentence around it.
- No exclamation marks, no dashes as punctuation (make two sentences). Quotes are „so“. No blame, no "leider", no "ups".
- "·" stays where the English has it: between two short facts of a line („1,5 GB · 3 Kerne“). A comma there reads like a decimal one. Never in a sentence.
- Short, where it stands in little room: a button up to about 22 letters, a tab up to 14. One English word is one German word if there is one. German runs longer: cut a filler before you break a layout.
- Buttons and links are what one does: „Wiederherstellen“, „Jetzt sichern“, „Alle anzeigen“. A yes says to what: „Ja, abmelden“.
- **Name a thing as the products people know name it** (E-1145): Google Workspace, Microsoft 365, Slack, Apple, Synology, Bitwarden, Nextcloud. Look it up in their German interface or help before you make up a word. No pictures for functions: no „Tor“, „Tür“, „Haus“, „Wächter“, „Rundgang“.
- Ask with the e, as those products do: „Klicke auf“, „Tippe auf“, „Prüfe“, „Füge“, „Trage“, „Suche“, „Lege“, „Lösche“, „Versuche es erneut“. „Sag“, „Mach“, „Geh“, „Zeig“, „Schau“, „Frag“ and „Lass“ stay as spoken.
- People without a gender: „Admin“, „alle im Team“, „wer angemeldet ist“, „die Person“. No „Nutzer“, no star, no colon, no „er/sie“.
- A title without a full stop stays without one, a sentence keeps it.
- Numbers, dates and times come from the code in the German form. With a time of day comes „Uhr“: `um ${clock(t)} Uhr`.
- ` Details: ` in a message stands before its technical part and stays exactly so: the code looks for it.
- What is read out only (`aria-label`, `title`, `say("…")`) is a text like any other and makes sense when heard alone. The word on a button also stands, letter for letter, in its `aria-label` (`make a11y` looks).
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
| restore (never "bring back") | wiederherstellen |
| restore test | Wiederherstellungstest |
| copy of the backups, place, target | Kopie, Speicherort, Ziel |
| emergency sheet | Notfallblatt |
| update, version, undo (never "take back") | Update, Version, rückgängig machen |
| revoke (a right, a key), withdraw (a request) | widerrufen, zurückziehen |
| change, approve, approval, decline (never "a yes") | Änderung, genehmigen, Genehmigung, ablehnen; „Wartet auf Genehmigung“ |
| release (mail or a file held back), trusted machine | freigeben, freigegebener Server |
| create (never "make" for an account, a key, a group) | erstellen, never „anlegen“ |
| action required, failed (as a state) | Aktion erforderlich, Fehlgeschlagen; a sentence stays „Das hat nicht geklappt“ |
| request | Anfrage |
| sign in, sign-in, sign out, account | anmelden, Anmeldung, abmelden, Konto |
| password, one-time password, passkey | Passwort, Einmalpasswort, Passkey |
| two-factor sign-in (the feature, as a label), code from the phone (what one types, in a sentence) | Zwei-Faktor-Anmeldung; „Code vom Handy“, „das Handy verbinden“ |
| cloud storage (bucket, access key and secret key only beside the provider's own buttons, each with what it is) | Cloud-Speicher |
| my list is old | „Ich hole eine neuere Liste“, nie „veraltet“, wo die Plattform es selbst erledigt |
| invite, link | Einladung, Link |
| team, department, group, role, right, access | Team, Abteilung, Gruppe, Rolle, Recht, Zugriff |
| admin, manager, auditor, viewer | Admin, Manager, Auditor, Betrachter |
| guest, someone from outside | Gast, jemand von außen |
| agent, assistant, task, conversation | Agent, Assistent, Aufgabe, Gespräch |
| AI, model, provider, budget, spend | KI, Modell, Anbieter, Budget, Ausgaben |
| security, attack, protection | Sicherheit, Angriff, Schutz |
| vulnerability, finding, malware, quarantine | Sicherheitslücke, Fund, Schadsoftware, Quarantäne |
| network (the page) | Netzwerk |
| audit log, evidence | Aktivitätsprotokoll (its tab, for room: „Aktivitäten“), Nachweise |
| address, domain, record, certificate | Adresse, Domain, Eintrag, Zertifikat |
| mail, mailbox, sender | Mail, Postfach, Absender |
| settings, guide, knowledge, overview, map | Einstellungen, Anleitung, Wissen, Übersicht, Karte |
| the company's IT (what runs); who looks after it | deine IT; „wer sich bei euch um die IT kümmert“, never „deine IT“: our customers have no IT department |
| provider of the cell, plan | Hosting, Tarif |
| disconnected (what the platform did, a state), disconnect it (what a person does) | vom Netz getrennt, vom Netz trennen |
| shared mailbox, mailing list | geteiltes Postfach, Verteiler |
| share (of the network drive) | Freigabe |
| personal app | persönliche App |
| the cell's network | Firmennetz; „Netz der Plattform“ only where both stand side by side |
| update window, quiet hours | Zeitfenster für Updates, Ruhezeiten |
| layers of protection, gap | Schutzschichten, Lücke |
| blocklist, sensor, protection | Sperrliste, Überwachung, Schutzfunktion |
| requests (web), calls (phone) | Aufrufe, Anrufe |
| check, manifest, snapshot | Prüfung, Manifest, Schnappschuss |
| safety backup | eigenes Backup |
| behind, late | nicht aktuell, überfällig |
| retention, kept for good | Aufbewahrung, bleibt dauerhaft |
| processor (the part), what it gives, core, how busy | Prozessor, Rechenleistung, Kern, Auslastung |
| disk (the part), room on it | Platte, Speicherplatz |
| ticket, case (of the support) | Vorgang |
| put off | verschoben |
| give access (an app's request, the support), block (a visitor) | Zugriff geben, blockieren |
| look after the cell | nach dem Rechten sehen |
| look (of the console) | Stil |
| run the cell (what a person does) | betreuen |
| bring here (a company, a cell, an export) | hierher holen |
| alert, warning | Alarm, Warnung |
| press, tap | Klicke auf, Tippe auf |
| token (what AI is counted in), token (that opens something) | Tokens, das Token |
| hold a version | bleibt auf dieser Version |
| user name of an account here, user name in another program's field | Anmeldename, Benutzername |
| lost (a device or a machine), lock | verloren, als verloren melden; sperren |
| expected (a place an app reaches) | gewollt |
| visitor, rule, limit, draft | Besucher, Regel, Limit, Entwurf |
| refused, caught, kept out, stopped (malware) | abgewiesen, abgewehrt, ausgesperrt, abgefangen |
| looked up (a place on the internet) | aufgerufen |
| vulnerability, its fix, release notes | Sicherheitslücke, Lösung, Versionshinweise |
| site, live (an app at its address) | Standort, erreichbar |
| let a machine go, empty it, clean up, what is left | herausnehmen, leeren, aufräumen, Reste |
| junk, mail password, delivery | Spam, Mail-Passwort, Zustellung |
| deploy, install; Git host | installieren, Installation; Git-Anbieter |
| job of an app, its purpose, a part of it | Aufgabe, Zweck, Bereich |
| my pick | Meine Empfehlung |
| model, models by task | Modell, „Modelle nach Aufgabe“ |
| routine check (of an agent) | Routinecheck |
| person (someone, not an agent) | Person, never „Mensch“ |
| company app, company computer | Firmen-App, Firmencomputer |
| join, leave | dazukommen, die Firma verlassen |
| give access, take it away | Zugriff geben, entziehen |

### Small words

Save Speichern · Cancel Abbrechen · Close Schließen · Copy Kopieren · Copied Kopiert · Add Hinzufügen · Remove Entfernen · Delete Löschen · Edit Bearbeiten · Change Ändern · Open Öffnen · Back Zurück · Download Herunterladen · Try again Erneut versuchen · Not now Jetzt nicht · Later Später · Done Fertig · See all Alle anzeigen · View Ansehen · Look into it Nachsehen · Fix with agent Mit dem Agenten beheben · One moment … Einen Moment … · Details Details · Yes Ja · No Nein · Keep it Behalten · just now gerade eben · never nie · nobody niemand
