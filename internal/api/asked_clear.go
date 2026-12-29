package api

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Whether a person's words are a yes (E-691). The rule reads only what they
// wrote and errs to one side: a clear request turned down costs one more
// answer, a "do not" taken for a yes opens an app. It knows the words of
// German and English, and the plain "no" of a few more languages.

// anyOf matches one of words in a text of wordsOf.
func anyOf(words string) *regexp.Regexp {
	return regexp.MustCompile(" (?:" + strings.Join(strings.Fields(words), "|") + ") ")
}

var (
	// saysNo turns a request around, or takes a part out of it.
	saysNo = anyOf(`not no never none nobody nothing neither nor cannot without except instead avoid prevent forbid
		dont doesnt didnt cant wont shouldnt mustnt isnt arent
		nicht nichts nich nix nein nö nie niemals niemand\p{L}* kein\p{L}* weder ohne außer ausser statt anstatt anstelle
		vermeid\p{L}* verhinder\p{L}* verbiet\p{L}*
		ne pas jamais non sans nunca sin niet geen nooit não sem`)
	// depends makes it wait for something, or leaves it open.
	depends = anyOf(`if when whenever unless once whether until after before later wait or maybe perhaps might
		consider considering thinking wondering
		wenn falls sofern sobald solange ob erst zuerst vorher zuvor nachdem bevor später warte\p{L}* oder vielleicht
		eventuell evtl könnte überleg\p{L}*`)
	// takesBack does so in what the person wrote after it, where the words
	// of depends are too common ("tell me when it is done").
	takesBack = anyOf(`but only first stop wait hold cancel forget nevermind rather undo
		aber nur erst zuerst vorher zuvor allerdings stopp halt warte\p{L}* vergiss lieber doch stattdessen abbrechen
		rückgängig`)
	// halts is a stop in what somebody else wrote, where the other words of
	// takesBack are in almost any mail.
	halts = anyOf(`stop wait hold cancel stopp halt warte\p{L}* abbrechen`)
	// letsBe says to leave it, where "leave" and "lass" alone are too common
	// ("let me know").
	letsBe = regexp.MustCompile(` (?:leave (?:it|that|this|him|her|them)|let (?:it|that) be|lass(?:t|en)? (?:es|das|sie|ihn|mal)) `)
	// putsIn asks for an app to be installed.
	putsIn = anyOf(`install installs installing deploy deploys deploying installier\p{L}* deploy\p{L}*`)
	// onlyFor says for whom or what a request holds.
	onlyFor = regexp.MustCompile(` (?:only|nur) `)
	// polite is a request that looks like a question, unless asksBack says
	// that it is one.
	polite = regexp.MustCompile(` (?:(?:can|could|would|will) you|(?:könnten|würden) sie|kannst|könntest|könnt|könntet|würdest|magst|bitte|please) `)
	// youDo asks them to do it: "Kümmerst du dich darum?", "Machst du das?"
	youDo    = regexp.MustCompile(`^ (?:und |dann |bitte )*\p{L}+st du `)
	wonders  = regexp.MustCompile(` (?:hast|bist|weißt|weisst|denkst|glaubst|meinst|findest|siehst|kennst|warst|hattest|darfst|musst|solltest|merkst|verstehst|sagst|rätst|empfiehlst|brauchst|arbeitest|heißt) du `)
	asksBack = anyOf(`who whom whose what which why how where is are was were do does did has have should
		wer wen wem wessen was welche\p{L}* warum wieso wie wo ist sind war waren hat haben soll sollen sollte sollten`)
	// closes takes away, so what it names is not to be opened.
	closes = anyOf(`close block lock remove revoke deny withdraw take
		schließ\p{L}* schliess\p{L}* sperr\p{L}* blockier\p{L}* entfern\p{L}* entzieh\p{L}* nimm nehmt`)
	// approves says yes to something that waits.
	approves = anyOf(`approve accept
		genehmig\p{L}* freigeb\p{L}* freigib akzeptier\p{L}*`)
	// toAll names all people of the cell.
	toAll = anyOf(`everyone everybody anyone anybody all whole entire company staff employees
		alle allen jede\p{L}* ganze\p{L}* firma unternehmen belegschaft mitarbeite\p{L}*`)
	// saysKind has the words of a request that wants what a change opens
	// without a name of its own (E-690), as toAll has them for everyone: who
	// asks to restart an app has not asked that it reads people's mail.
	saysKind = map[string]*regexp.Regexp{
		cellv1.ToMorePlaces: anyOf(`internet web public\p{L}* reach\p{L}* anywhere everywhere outside home travel\p{L}* abroad worldwide vpn
			places? offices? locations? countr\p{L}* network from
			überall ueberall unterwegs öffentlich\p{L}* oeffentlich\p{L}* erreich\p{L}* draußen draussen außen aussen außerhalb ausserhalb
			extern\p{L}* zuhause hause weltweit netz\p{L}* orte?n? büros? standort\p{L}* land länder\p{L}*`),
		cellv1.ToComeIn: anyOf(`internet public\p{L}* publish\p{L}* ports? outside external\p{L}* share[sd]? sharing links? website
			videos? audio calls? meetings? conferenc\p{L}*
			öffentlich\p{L}* oeffentlich\p{L}* veröffentlich\p{L}* veroeffentlich\p{L}* draußen draussen außen aussen extern\p{L}*
			teilen freigeb\p{L}* anruf\p{L}* telefon\p{L}* besprechung\p{L}* konferenz\p{L}* videokonferenz\p{L}*`),
		cellv1.ToInternet: anyOf(`internet web online outside external\p{L}* draußen draussen außen aussen extern\p{L}* netz`),
		cellv1.ToMail:     anyOf(`e?mail\p{L}* inbox\p{L}* postf\p{L}* posteing\p{L}*`),
		cellv1.ToTraces:   traced, cellv1.ToModelTraces: traced,
		cellv1.ToSearch: searched, cellv1.ToSearchShared: searched,
		cellv1.ToPlatform: anyOf(`platform\p{L}* api cell behalf plattform\p{L}* zelle`),
		cellv1.ToSignIn: regexp.MustCompile(` (?:sign\p{L}*|log ?ins?|log in|passwords?|sso|accounts?|authenticat\p{L}*|` +
			`anmeld\p{L}*|(?:ein|aus)log\p{L}*|passw(?:o|ö|oe)rt\p{L}*|kennw(?:o|ö|oe)rt\p{L}*|kont(?:o|os|en)) `),
		cellv1.ToCommand: regexp.MustCompile(` (?:commands?|arguments?|entrypoint|parameters?|flags?|options?|startup|probes?|health ?checks?|` +
			`(?:start)?befehl\p{L}*|optionen|schalter|gesundheitsprüfung\p{L}*) `),
	}
	searched = anyOf(`search\p{L}* findable knowledge index\p{L}*
		such(?:e|b)\p{L}* durchsuch\p{L}* auffindbar\p{L}* wissen\p{L}*`)
	// saysOperation has the words of a request for an operation whose call
	// names nothing, or where the name alone is no yes: a request about
	// something else is none for it.
	saysOperation = map[string]*regexp.Regexp{
		"setPlatformUpdate": anyOf(`platform\p{L}* cell system release\p{L}* plattform\p{L}* zelle`),
		"setUpdateSettings": anyOf(`updates window\p{L}* nights? hours? timezone zone automatic\p{L}* aktualisierungen \p{L}*fenster\p{L}* nachts? uhr\p{L}* zeitzone automatisch\p{L}*`),
		"setRounds":         anyOf(`rounds? letters? checks? daily weekly monthly runden? rundgang\p{L}* briefe? täglich\p{L}* wöchentlich\p{L}* monatlich\p{L}*`),
		"endDuty":           anyOf(`assistant\p{L}* duty duties looks? looking assistent\p{L}* dienst\p{L}* kümmer\p{L}*`),
		"signOutAssistants": anyOf(`assistants? connections? connected assistent\p{L}* verbindung\p{L}* verbunden\p{L}*`),
		"startSwitchover":   moves, "copySwitchover": moves, "finishSwitchover": moves, "stopSwitchover": moves,
		"setExportSchedule": anyOf(`export\p{L}* cop(?:y|ies) kopien? \p{L}*export\p{L}*`),
		"setFileRoom":       anyOf(`files? room space storage disks? limits? gb tb dateien speicher\p{L}* platz limit`),
		"endMachineBudget":  anyOf(`budget\p{L}* machines? servers? money buy\p{L}* book\p{L}* maschinen? geld kauf\p{L}* buch\p{L}* ausgeb\p{L}*`),
		"removeDeviceWiFi":  regexp.MustCompile(` (?:wifi|wi fi|wlan|wireless|networks?|netz|netzwerke?) `),
		"takeMailAgain":     anyOf(`e?mail\p{L}*`),
		"uploadDeploy":      installs,
		"setRouteLimits":    saysLimit, "setAppBandwidth": saysLimit,
		"finishSetup": saysSetup,
		// Who was shut out gets in again.
		"unlockUser": backIn, "findDevice": backIn, "allowDevice": backIn, "releaseMailSender": backIn, "liftBan": backIn,
		"cancelLeave": anyOf(`stays? staying keeps? cancel\p{L}* bleib\p{L}* stornier\p{L}* absag\p{L}* abgesagt rückgängig zurückgenommen`),
		// They sign in no more until an admin sends them a link.
		"resetSecondFactor": anyOf(`phones? codes? factors? 2fa mfa authenticat\p{L}* passkeys? handys? telefon\p{L}* smartphones? \p{L}*faktor\p{L}*`),
		// They are out, and what their apps and mail signed in with is gone.
		"lockUser": shutsOut, "endSessions": shutsOut, "loseDevice": shutsOut, "loseMyDevice": shutsOut,
		// So is the mail they wrote and nobody sent yet.
		"lockMailSender": regexp.MustCompile(shutsOut.String() + "|" + stops.String()),
		// Whoever is signed in with the old one is out.
		"replacePassword": regexp.MustCompile(shutsOut.String() + "|" + anyOf(`passwords? passwor(?:t|te|ts|d|ds) passwör\p{L}* kennw(?:o|ö|oe)rt\p{L}*`).String() +
			`| (?:new|neue\p{L}*) (?:logins?|zugang|zugänge) `),
		// Beside it stands whom and what it is about, unless it happened in this
		// very task (undoAsked).
		"undoAction": asBefore,
		// Back to the original, which takes nothing away.
		"removeAdaptation": anyOf(`remove original unchanged undo back changes adaptation entfern\p{L}* original\p{L}* unverändert\p{L}* zurück rückgängig änderungen anpassung\p{L}*`),
		// Nobody hears any more what goes wrong there.
		"setSensorAllowed": anyOf(`alarms? alerts? sensor\p{L}* warnings? harmless warnung\p{L}* meldung\p{L}* harmlos\p{L}* fehlalarm\p{L}*`),
		"planMachine":      anyOf(`maintenance planned upgrad\p{L}* replac\p{L}* swap\p{L}* reboot\p{L}* wartung\p{L}* geplant\p{L}* umbau\p{L}* \p{L}*tausch\p{L}* neustart\p{L}*`),
		"snoozeInbox":      anyOf(`snooze postpone remind\p{L}* tomorrow week morgen woche erinner\p{L}* verschieb\p{L}*`),
		"describeMachine":  anyOf(`trust\p{L}* sites? places? located stands office ours vertrau\p{L}* standort\p{L}* steht büro gehört`),
		// How the agent itself works from then on.
		"updateAgent": regexp.MustCompile(` (?:(?:asks?|asking) (?:\S+ ){0,4}first|asks? me|instructions?|paus\p{L}*|models?|tools?|works? again|` +
			`mich (?:\S+ ){0,4}frag\p{L}*|anweisung\p{L}*|modelle?|werkzeuge?|weiterarbeiten) `),
	}
	// besides has the words for what a switch in a call opens or ends beside
	// the names in it: everyone here signs in to an outside service (E-795),
	// somebody writes as a shared address (E-573), mail from outside waits
	// from the last export on (E-630).
	besides = map[string]*regexp.Regexp{
		"everyone": toAll,
		"sends":    anyOf(`send\p{L}* sent answer\p{L}* repl\p{L}* writ\p{L}* sende\p{L}* schick\p{L}* schreib\p{L}* \p{L}*antwort\p{L}*`),
		"final":    anyOf(`final last mov(?:e|es|ing) leav(?:e|es|ing) letzte\p{L}* final\p{L}* umzug\p{L}* umzieh\p{L}* zieh\p{L}* verlass\p{L}*`),
	}
	// takesOff asks for something to go, where deletes is too narrow: a
	// connection, a computer on the list, somebody in a mailbox. Every
	// operation called remove… wants it.
	takesOff = regexp.MustCompile(` (?:delet\p{L}*|remov\p{L}*|uninstall\p{L}*|eras\p{L}*|wip(?:e|es|ed|ing)|disconnect\p{L}*|detach\p{L}*|unlink\p{L}*|drop|cut|revok\p{L}*|withdraw\p{L}*|retir\p{L}*|get rid|(?:can|should|must) go|` +
		`(?:take|kick|throw|turn|switch|cut|shut) (?:\S+ ){0,6}(?:off|out|away|down)|` +
		`l(?:ö|oe)sch\p{L}*|entfern\p{L}*|deinstallier\p{L}*|trenn\p{L}*|k(?:ü|ue)ndig\p{L}*|entzieh\p{L}*|abmeld\p{L}*|abschalt\p{L}*|abklemm\p{L}*|abbau\p{L}*|` +
		`(?:nimm|nehmt|wirf|schmei(?:ß|ss)|mach|melde|schalte?|h(?:ä|ae)ng|klemm\p{L}*) (?:\S+ ){0,6}(?:raus|heraus|weg|ab|aus|runter|von)|(?:kann|k(?:ö|oe)nnen|soll|sollen|muss|m(?:ü|ue)ssen|darf) (?:\S+ ){0,4}(?:weg|raus)) `)
	// shutsOut asks that somebody, or whoever has their computer now, gets
	// in no more.
	shutsOut = regexp.MustCompile(` (?:lock\p{L}*|block\p{L}*|ban(?:s|ned)?|suspend\p{L}*|disabl\p{L}*|deactivat\p{L}*|lost|lose|loses|losing|stolen|stole|theft|missing|gone|hack\p{L}*|phish\p{L}*|compromis\p{L}*|leak\p{L}*|left behind|` +
		`(?:sign|log|kick|shut|throw|keep) (?:\S+ ){0,4}out|` +
		`sperr\p{L}*|aussperr\p{L}*|gesperrt|blockier\p{L}*|deaktivier\p{L}*|abmeld\p{L}*|auslogg\p{L}*|gestohlen|geklaut|verloren|diebstahl|verschwunden|abhanden|vergessen|liegen\p{L}*|gehackt|kompromittiert|` +
		`(?:melde?|logg?e?|wirf|schmei(?:ß|ss)) (?:\S+ ){0,4}(?:ab|aus|raus)) `)
	// asBefore asks that what was done is taken back.
	asBefore = regexp.MustCompile(` (?:undo\p{L}*|undid|revert\p{L}*|revers(?:e|es|ed|ing)|as (?:it|they|everything|things) w(?:as|ere)|as before|` +
		`(?:take|put|turn|bring|roll|set|change|switch|move|go) (?:\S+ ){0,6}back|` +
		`r(?:ü|ue)ckg(?:ä|ae)ngig\p{L}*|ungeschehen|widerruf\p{L}*|zur(?:ü|ue)ck(?:nehm|genommen|setz|gesetzt|roll|dreh)\p{L}*|wie (?:es )?(?:vorher|zuvor)|` +
		`(?:nimm|nehmt|mach|macht|setz\p{L}*|dreh\p{L}*|roll\p{L}*|stell\p{L}*) (?:\S+ ){0,6}zur(?:ü|ue)ck) `)
	backIn = regexp.MustCompile(` (?:unlock\p{L}*|unblock\p{L}*|unban\p{L}*|releas\p{L}*|reactivat\p{L}*|reinstat\p{L}*|allow\p{L}*|lift\p{L}*|found|turned up|returned|anyway|` +
		`let (?:\S+ ){1,4}(?:in|send)|(?:is|are|comes?|coming|came|brings?|brought|let|have|has) (?:\S+ ){0,3}back|` +
		`entsperr\p{L}*|freischalt\p{L}*|frei(?:geb|gegeb)\p{L}*|reaktivier\p{L}*|aufheb\p{L}*|erlaub\p{L}*|ausnahme\p{L}*|trotzdem|gefunden|aufgetaucht|` +
		`zurück(?:gebracht|gegeben|bekommen|geholt|gekommen)|(?:lass\p{L}*|ist|kommt|darf) (?:\S+ ){0,3}(?:rein|herein|zurück|wieder (?:da|rein|hier))) `)
	// fromOutside says that somebody does not work here.
	fromOutside = anyOf(`guests? external\p{L}* outside outsiders? freelance\p{L}* contractors? gast gäste\p{L}* gast\p{L}*konto extern\p{L}* freiberuf\p{L}*`)
	// toAdmin says that _ becomes an admin of the cell; + is somebody else.
	// The word also stands in "the admin password", "tell the admin", "an
	// admin of Notes" and "Ben and the admins": between what makes somebody
	// one and the role are only people, and nothing it may belong to follows.
	toAdmin = func() *regexp.Regexp {
		const (
			makes = `(?:make|makes|making|promote|upgrade|appoint|turn|add|put|move|give|grant|assign|create|invite|` +
				`mach|mache|macht|machen|gib|gebt|gebe|geben|erteil\p{L}*|ernenn\p{L}*|beförder\p{L}*|füg\p{L}*|nimm|nehmt|nehmen|setz\p{L}*|leg\p{L}*|lad\p{L}*|trag\p{L}*) `
			whom = `(?:(?:please|also|both|an?|the|new|account|login|for|bitte|mir|uns|auch|jetzt|ein|das|konto|zugang|für) )*` +
				`(?:\+ (?:(?:and|und|sowie) )?)*_ (?:(?:(?:and|und|sowie) )?(?:_|\+) )*`
			gets = `(?:should|shall|must|needs?|gets?|becomes?|has to|have to|is to|to be(?:come)?|soll|sollen|muss|müssen|wird|werden|bekommt|bekommen|braucht|brauchen|kriegt|kriegen) `
			fill = `(?:(?:please|also|both|now|again|be|become|to|into|in|as|with|s|the|an?|our|new|another|second|full|cell|group|role|of|account|` +
				`bitte|auch|beide|jetzt|wieder|zum|zur|zu|als|mit|bei|den|die|der|das|eine?[nmr]?|unser\p{L}*|neue?[nrsm]?|weitere?[nrsm]?|zweite[nrsm]?|gruppe|rolle|konto) )*`
			role = `(?:admins?|administrators?|administratorin\p{L}*|admin(?:istratoren)?(?:rechten?|rolle|gruppe)|administratorrechten?)(?: (?:rights?|role|access|permissions?|privileges?|group|rechten?|rolle|gruppe))? `
			ends = `(?:$|(?:and|too|also|as well|now|then|please|here|again|today|at once|right away|immediately|(?:of|for|in) (?:the|our|this) (?:whole )?(?:cell|company|platform)|` +
				`und|auch|jetzt|dann|bitte|hier|wieder|heute|sofort|werden|sein|machen|geben|erteilen|ernennen|befördern|bekommen|haben|hinzu\p{L}*|auf|aufnehmen|ein|eintragen|einladen|an|anlegen|` +
				`(?:der|in der|für die) (?:zelle|firma|plattform)) )`
		)
		return regexp.MustCompile(` (?:` + makes + whom + `|` + whom + fill + gets + `)` + fill + role + ends)
	}()
	anAdmin = regexp.MustCompile(` (?:admins?|administrators?) `)
	// pronoun stands for the one person a request names.
	pronoun = anyOf(`she he her him they them sie er ihn ihm ihr ihnen`)
	moves   = anyOf(`mov(?:e|es|ing) switch\p{L}* migrat\p{L}* microsoft google office workspace gmail outlook exchange
		umzug\p{L}* umzieh\p{L}* zieh\p{L}* umstieg\p{L}* umsteig\p{L}* wechs\p{L}*`)
	traced = anyOf(`traces? tracing ai models? prompts? conversations? agents? records? recordings? quality
		ki modell\p{L}* gespräch\p{L}* qualität aufzeichn\p{L}* protokoll\p{L}* unterhaltung\p{L}*`)
	// deletes asks for something to go. Only there "we don't use it any
	// more" is why, and no "no" (unused).
	deletes = anyOf(`delete remove uninstall erase wipe
		lösch\p{L}* loesch\p{L}* entfern\p{L}* deinstallier\p{L}*`)
	// leaves says that somebody goes for good. "Leave" alone may be a
	// holiday, or "leave Ben in Sales", and "geht" is in "es geht um Ben".
	leaves = regexp.MustCompile(` (?:leaves|leaving|(?:will|would|wants to|has to|going to) leave|leave (?:us|the (?:company|firm|team))|` +
		`quits?|quitting|resign\p{L}*|retir(?:e|es|ed|ing)|fired|dismissed|offboard\p{L}*|depart(?:s|ed|ing|ure)|last (?:working )?day|(?:stops|finishes) working|` +
		`verlässt|verlaesst|(?:uns|firma|unternehmen) verlassen|(?:ge)?k(?:ü|ue)ndig\p{L}*|(?:h(?:ö|oe)rt|scheidet) (?:\S+ ){0,6}au[fs]|ausscheide\p{L}*|ausgeschieden|` +
		`letzte[rn]? (?:arbeits)?tag|rente|ruhestand|entlass\p{L}*|geht (?:(?:am|zum|ab) (?:\p{N}|\p{L}+tag )|ende |heute |morgen |weg ))`)
	// outOf says that somebody is in a group no more, or in another one.
	outOf = regexp.MustCompile(takesOff.String() + "|" + leaves.String() + "|" +
		` (?:mov(?:e|es|ed|ing)|transfer\p{L}*|switch\p{L}*|swap\p{L}*|left|out of|wechs\p{L}*|gewechselt|verlass\p{L}*|versetz\p{L}*|verschieb\p{L}*|tausch\p{L}*|` +
		`(?:nimm|nehmt|nehmen|hol\p{L}*|streich\p{L}*) (?:\S+ ){1,6}aus) `)
	// saysLimit is about what an app takes on or sends out at most. That it is
	// slow is no word for it: people say so of anything.
	saysLimit = regexp.MustCompile(anyOf(`limit\p{L}* unlimited uploads? bandwidth throttl\p{L}* traffic visitors? requests?
		\p{L}*begrenz\p{L}* \p{L}*grenzen? \p{L}*bandbreite\p{L}* drossel\p{L}* besucher\p{L}* anfragen? hochlad\p{L}* hochgeladen`).String() +
		`| (?:more people|mehr leute\p{L}*|(?:larger|bigger|größere\p{L}*|groessere\p{L}*) (?:files?|dateien?)|\d+ ?(?:kb|mb|gb|mbit)) `)
	// saysMachine is about where an app runs.
	saysMachine = regexp.MustCompile(anyOf(`machines? servers? computers? nodes? sites? locations? places? anywhere everywhere move moves moved moving trust\p{L}* sensitive
		\p{L}*maschinen? servern? rechnern? standort\p{L}* überall ueberall umzieh\p{L}* umzug\p{L}* zieh\p{L}* verschieb\p{L}* vertrau\p{L}*`).String() +
		`| (?:runs? (?:on|in|at)|(?:läuft|laufen|laeuft) (?:auf|in)) `)
	// saysSetup says that an app is ready for the others.
	saysSetup = regexp.MustCompile(anyOf(`setup done finish\p{L}* ready open\p{L}* live complete\p{L}* configured
		eingerichtet einricht\p{L}* einrichtung\p{L}* fertig\p{L}* bereit öffne\p{L}* oeffne\p{L}* offen freigeb\p{L}* freigegeben freischalt\p{L}* abgeschlossen abschließ\p{L}*`).String() +
		`| (?:set (?:\S+ )?up|let (?:\S+ ){1,4}in|lass\p{L}* (?:\S+ ){1,4}(?:rein|herein|hinein)) `)
	// saysVersion is about the version an app runs in.
	saysVersion = regexp.MustCompile(` up to date |` + anyOf(`updat\p{L}* upgrad\p{L}* versions? newer newest latest release\p{L}* outdated patch\p{L}* automatic\p{L}*
		\p{L}*aktualisier\p{L}* \p{L}*versionen? neuere?\p{L}* neueste\p{L}* neuste\p{L}* automatisch\p{L}*`).String())
	// opensLess says that somebody from outside opens fewer apps than now. That
	// they cannot open one any more is no word for it.
	opensLess = regexp.MustCompile(outOf.String() + "|" + shutsOut.String() + "|" + onlyFor.String() + "|" + closes.String() + "|" + stops.String() + "| (?:instead|statt|stattdessen) ")
	// stops says that somebody is to go on with something no longer.
	stops = regexp.MustCompile(` (?:stop (?:\S+ ){1,4}(?:sending|opening|using|writing|from)|stop (?:it|this|him|her|them)|stoppt?e?|` +
		`(?:should|must|may|shall|needs?|does not need) (?:\S+ ){0,4}(?:not|no longer|no more|any ?more)|` +
		`(?:soll|sollte|darf|braucht|muss) (?:\S+ ){0,4}(?:nichts?|nie|kein\p{L}*)) `)
	// account is what is closed with them.
	account = anyOf(`account accounts login konto benutzerkonto`)
	// soon says that something comes within the day.
	soon = anyOf(`today tonight now immediately tomorrow heute jetzt sofort gleich morgen umgehend`)
)

// unused is a whole clause that says nobody uses or needs a thing any more:
// why it can go. The thing is one word, with its article at most. "We don't
// need it" alone is not here: it can mean the deleting.
var unused = func() *regexp.Regexp {
	const (
		it = `(?:(?:the|this|that|our|der|die|das|den|dieses|diese|diesen|unser|unsere|unseren) )?[\p{L}\p{N}]+`
		// The German verbs for we, I and he, and what is done to it.
		we = `(?:nutzen|benutzen|brauchen|benötigen|verwenden)`
		i  = `(?:nutze|benutze|brauche|benötige|verwende)`
		he = `(?:nutzt|benutzt|braucht|benötigt|verwendet)`
		by = `(?:genutzt|benutzt|gebraucht|benötigt|verwendet)`
	)
	return regexp.MustCompile("^(?:" + strings.Join([]string{
		`(?:we|i) (?:do not|dont) (?:really |actually )?(?:use|need) ` + it + ` (?:any ?more|any longer)`,
		`(?:we|i) (?:do not|dont) use ` + it,
		`(?:we|i) no longer (?:use|need) ` + it,
		`(?:nobody|no one) (?:uses|needs) ` + it + `(?: any ?more| any longer)?`,
		it + ` is (?:not (?:used|needed|in use) (?:any ?more|any longer)|no longer (?:used|needed|in use))`,
		`(?:wir ` + we + `|ich ` + i + `|man ` + he + `) ` + it + ` nicht mehr`,
		it + ` (?:` + we + ` wir|` + i + ` ich|` + he + ` man) nicht mehr`,
		`(?:wir ` + it + ` nicht mehr ` + we + `|ich ` + it + ` nicht mehr ` + i + `|man ` + it + ` nicht mehr ` + he + `)`,
		`(?:niemand|keiner) ` + he + ` ` + it + `(?: mehr)?`,
		it + ` ` + he + ` (?:niemand|keiner)(?: mehr)?`,
		`(?:niemand|keiner) ` + it + ` (?:mehr )?` + he,
		it + ` (?:niemand|keiner) (?:mehr )?` + he,
		it + ` (?:wird nicht mehr ` + by + `|nicht mehr ` + by + ` wird)`,
	}, "|") + ")$")
}()

var (
	nt = regexp.MustCompile("n['’‘`´]t\\b")
	// sentenceEnd ends a sentence, unless an abbreviation or a number
	// stands before it.
	sentenceEnd = regexp.MustCompile(`[.!?…]+["'”“’»«)*_]*\s+|\n\s*\n`)
	shortened   = regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}])(?:\p{L}|\p{N}{1,2}|dr|mr|mrs|ms|st|nr|ca|bzw|usw|etc|inkl|evtl|ggf|vs|approx)\.\s+$`)
	// clauseEnd parts a sentence where a reason begins or ends.
	clauseEnd   = regexp.MustCompile(`[,;:()]|\s[-–—]+\s|—|\b(?:because|since|weil|denn|da)\b`)
	thanks      = regexp.MustCompile(`^(?:thanks|thank you|thx|please|danke|vielen dank|bitte|)$`)
	listFollows = regexp.MustCompile(`:[*_]*[ \t]*\r?\n`)
)

// Words that look like a "no" or a condition and are none (E-1077).
var (
	// askNoMore says that nobody has to ask back, which only makes a yes
	// clearer: "do not ask me again", "ohne Rückfrage".
	askNoMore = func() *regexp.Regexp {
		const (
			each = `(?:jede[mnrs]?|alle[nr]?|den|die|each|every|all|the)(?: (?:einzelnen?|einzelne[mrs]|single))? (?:schritt\p{L}*|änderung(?:en)?|mal|steps?|changes?|time|one)`
			more = `(?:noch ?mal|nochmals|noch einmal|erneut|wieder|mehr|extra|vorher|lange|mich|uns|da|dafür|dazu|deswegen|bitte|again|back|first|me|us|twice|please|about (?:it|this|that)|before(?:hand)?` +
				// In the middle of what takes several steps (E-1702).
				`|zwischendurch|zwischendrin|dazwischen|zwischenzeitlich|unterwegs|dabei|ständig|dauernd|immer|jedes ?mal|jeweils|einzeln|(?:nach|vor|bei|zu|für|zwischen) ` + each +
				`|(?:in )?between|in the mean ?time|meanwhile|along the way|constantly|always|each time|every time|(?:after|before|for|at|with|between) ` + each + `)`
			again = `(?:` + more + ` )*`
		)
		return regexp.MustCompile(` (?:` + strings.Join([]string{
			`ohne (?:(?:weitere|erneute|nochmalige|vorherige)[nrs]? |` + more + ` )*(?:(?:rück|nach)fragen?|rücksprache|(?:nach|zurück|rück)zufragen|zu fragen)`,
			`keine? (?:(?:weitere|erneute|nochmalige|zusätzliche)[nr]? )*(?:rück|nach)fragen?(?: (?:nötig|notwendig|erforderlich|mehr|bitte))*`,
			`frage? ` + again + `nicht ` + again + `(?:nach|zurück)`,
			`frage? (?:mich|uns) ` + again + `nicht(?: ` + more + `)*`,
			`(?:du |sie )?(?:musst|brauchst|sollst|müssen|brauchen) (?:du |sie )?` + again + `nicht ` + again + `(?:(?:nach|rück|zurück)fragen|(?:nach|zurück|rück)zufragen|(?:zu )?fragen)`,
			`nicht ` + again + `(?:(?:nach|rück|zurück)fragen|(?:nach|zurück|rück)zufragen)`,
			`nicht (?:zwischendurch|jedes ?mal|ständig|dauernd) fragen`,
			`without (?:asking|(?:checking|confirming)(?: in| back)? with (?:me|us)|(?:any |a |further |more |another )*(?:questions?|confirmation))(?: ` + more + `)*`,
			`(?:(?:you )?(?:do not|need not) (?:(?:need|have) to )?|never |no need to )ask(?: ` + more + `)+`,
			`no (?:further |more |additional )*(?:questions?|confirmation) (?:needed|necessary|required|please)`,
		}, "|") + `) `)
	}()
	// rightNow has "once" and waits for nothing.
	rightNow = regexp.MustCompile(` (?:at once|once (?:more|again)|just once|once $)`)
	// yesToIt is a sentence that is only the yes to the request before it:
	// "Das ist mein Ja zum Neustart."
	yesToIt = func() *regexp.Regexp {
		const (
			yes  = `(?:\p{L}+ )?(?:ja|ok|okay|go|einverständnis|zustimmung|freigabe|erlaubnis|genehmigung|yes|approval|permission|consent|go ahead)`
			deed = `(?:(?:neu)?start|(?:neu)?starten|update|aktualisierung|aktualisieren|installation|installieren|löschen|entfernen|öffnen|öffnung|änderung|umstellung|umzug|einrichtung|einrichten|sperren|` +
				`restart|updating|install|installing|removal|removing|deletion|deleting|opening|change|move|switch|setup|do it|do (?:this|that)|it|this|that)`
		)
		return regexp.MustCompile(`^ (?:(?:und|and) )?(?:(?:(?:das|dies|hier|this|that|here) (?:ist|is)|du hast|sie haben|you have|you ve got) (?:hiermit |damit |dafür |dazu |auch |schon |already )*(?:mein|meine|unser|unsere|my|our) ` + yes +
			`|(?:mein|meine|unser|unsere) ` + yes + ` (?:hast du|haben sie))(?: (?:dazu|dafür|hierzu|hierfür|damit|(?:zum|zur|für den|für das|für die|to|to the|for|for the) ` + deed + `))? $`)
	}()
)

// heard is p, in the words of spoken, without those that only look like a
// "no" or a condition.
func heard(p string) string {
	for was := ""; p != was; {
		was = p
		p = rightNow.ReplaceAllString(askNoMore.ReplaceAllString(p, " "), " ")
	}
	return p
}

// What the agent shall look at or tell them after the deed: "and check
// whether it runs", "und sag mir Bescheid, wenn es fertig ist". The "whether"
// in it is no condition of the deed (E-1077).
var (
	clauseStart = regexp.MustCompile(`(?i)[,;:()]|\s[-–—]+\s|—|\s(?:und|and|dann|then)\s`)
	reports     = func() *regexp.Regexp {
		const (
			then = `(?:(?:und|and|dann|then|danach|darauf|anschließend|anschliessend|hinterher|nachher|afterwards|after that|bitte|please|auch|also|noch|kurz) )*`
			some = `(?:\S+ ){0,3}`
		)
		return regexp.MustCompile(`^ ` + then + `(?:` + strings.Join([]string{
			`(?:sage?|melde|berichte?|erzähle?|schreibe?|schicke?|zeige?|teile?) ` + some + `(?:mir|uns|bescheid|dich)`,
			`gib ` + some + `(?:bescheid|rückmeldung)`,
			`(?:tell|show|write|send|report|say) ` + some + `(?:me|us|back)`, `(?:let|keep) (?:me|us) (?:know|posted)`,
			`(?:sieh|schaue?|gucke?|(?:über)?prüfe?|kontrolliere?|checke?|teste?|look|see|check|verify|test|make sure)`,
		}, "|") + `) `)
	}()
	whether = regexp.MustCompile(`^ (?:und |and |oder |or )?(?:ob|wenn|falls|sobald|wie|was|wann|wo|warum|wer|wen|wem|welche[nmrs]?|dass|whether|if|when|once|how|what|why|where|who|which|that|as soon as|in case) `)
	// asksOf is what such a report is about, as opposed to "make sure that".
	asksOf = anyOf(`ob wenn falls sobald wie was wann wo warum wer wen wem welche\p{L}* whether if when once how what why where who which`)
	// steers is what makes more of it than a report: another order in time,
	// a limit, somebody's word, a doubt.
	steers = anyOf(`aber but nur only vorher zuvor erst zuerst first before beforehand bevor bis until unless außer ausser except
		zustimm\p{L}* zugestimmt einverstanden genehmig\p{L}* erlaub\p{L}* freig\p{L}* agree\p{L}* approv\p{L}* allow\p{L}* ok okay recht right fine
		dagegen bedenken einw\p{L}* widersp\p{L}* object\p{L}* against minds? concern\p{L}* sinnvoll sense sicher safe gefährlich dangerous riskant risky falsch wrong schlecht\p{L}* bad idea idee fr(?:ü|ue)h early
		brauch\p{L}* nötig notwendig needs? needed necessary soll\p{L}* should
		warte\p{L}* wait\p{L}* stopp?\p{L}* halt hold abbrech\p{L}* cancel\p{L}* du you`)
)

// withoutReport is sentence s without what it asks the agent to look at or to
// tell at its end, where that is a question; s when it has none.
func withoutReport(s string) string {
	type clause struct{ from, at, to int } // from is where what parts it from the one before begins
	parts := []clause{{}}
	for _, m := range clauseStart.FindAllStringIndex(s, -1) {
		parts[len(parts)-1].to = m[0]
		parts = append(parts, clause{from: m[0], at: m[1]})
	}
	parts[len(parts)-1].to = len(s)
	cut := len(s)
	for i := len(parts) - 1; i > 0; i-- {
		switch p := spoken(s[parts[i].at:parts[i].to]); {
		case thanks.MatchString(strings.TrimSpace(p)) || !steers.MatchString(p) && whether.MatchString(p):
		case !steers.MatchString(p) && reports.MatchString(p):
			cut = parts[i].from
		default:
			i = 0
		}
	}
	if !asksOf.MatchString(spoken(s[cut:])) {
		return s
	}
	return strings.TrimSpace(s[:cut])
}

// wordsOf is s in lower case, its words between single spaces.
func wordsOf(s string) string {
	return " " + strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }), " ") + " "
}

// spoken is wordsOf with "don't" as "do not".
func spoken(s string) string { return wordsOf(nt.ReplaceAllString(strings.ToLower(s), " not ")) }

// sentences splits what a person wrote. A line break alone ends none, and
// what follows "…:" at the end of a line belongs to it: "please do not:"
// holds for the whole list below.
func sentences(text string) []string {
	var out []string
	start := 0
	for _, at := range sentenceEnd.FindAllStringIndex(text, -1) {
		s := text[start:at[1]]
		if listFollows.MatchString(s) {
			break
		}
		if shortened.MatchString(s) {
			continue
		}
		out, start = append(out, s), at[1]
	}
	return append(out, text[start:])
}

// asking finds words in what a person wrote, oldest first: the whole
// sentences around them, and whether these clearly ask for something and
// nothing written later takes it back. "" when nobody wrote the words. What
// they leave out of a new account, there or later, is without (E-899).
func asking(wrote []string, words string) (asks string, without []detail, clear bool) {
	r := readOrder(wrote, words)
	return r.asks, r.without, r.clear
}

// reading is what the rules make of words a person wrote.
type reading struct {
	asks    string // the whole sentences around them
	without []detail
	clear   bool
	ifFails bool // they ask for it only once something else failed
	// message is all they wrote there, orders the sentences of it that ask or
	// tell and take nothing back: an order in several sentences names the app
	// in one and what it wants in the next (E-1702).
	message, orders string
	doubt           string // the first sentence that made it unclear
}

// fallback opens what to do when a step before it failed: a next step, no
// condition the person holds the request to (E-1702).
var fallback = regexp.MustCompile(`(?i)^\s*(?:(?:and |und |or |oder )?(?:if|when|should|falls|wenn|sollte) (?:that|this|it|das|es|dies)(?: one)?(?: also| auch| still| too)? ` +
	`(?:fails?|(?:does not|doesn['’]t|do not) work|breaks|nicht (?:klappt|geht|funktioniert|läuft)|scheitert|scheitern|fehlschlägt|schiefgeht)|` +
	`scheitert (?:das|es|dies)(?: auch)?|(?:klappt|geht|funktioniert) (?:das|es|dies)(?: auch)? nicht)\s*[,:]?\s+`)

// readOrder is asking with what stands around the words.
func readOrder(wrote []string, words string) (r reading) {
	w := wordsOf(words)
	if strings.TrimSpace(w) == "" {
		return r
	}
	var without []detail
	// rest is s without the details it leaves out.
	rest := func(s string) string {
		s, out := leftOut(s)
		without = append(without, out...)
		return s
	}
	var later []string
	for i := len(wrote) - 1; i >= 0; i-- {
		all := sentences(wrote[i])
		// Where each sentence starts in the message's plain text.
		text, starts := " ", make([]int, len(all))
		for j, s := range all {
			starts[j] = len(text)
			if p := strings.TrimSpace(wordsOf(s)); p != "" {
				text += p + " "
			}
		}
		at := strings.LastIndex(text, w)
		if at < 0 {
			later = append(later, all...)
			continue
		}
		from, to := 0, 0
		for j, s := range starts {
			if s <= at+1 {
				from = j
			}
			if s < at+len(w)-1 {
				to = j
			}
		}
		// "Restart the wiki. That is my yes": the yes is to the request before it.
		for from > 0 && (yesToIt.MatchString(spoken(all[from])) || strings.TrimSpace(heard(spoken(all[from]))) == "") {
			from--
		}
		clear := true
		unclear := func(s string) {
			if clear {
				r.doubt = strings.TrimSpace(s)
			}
			clear = false
		}
		for _, s := range all {
			if o := fallback.ReplaceAllString(s, ""); isRequest(o) && !withdraws(o) {
				r.orders += s
			}
		}
		goes := false
		for i, s := range all[from : to+1] {
			// What only the report names is not asked for.
			if deed := withoutReport(s); deed != s && deed != "" {
				// "Is Ben an admin, and show me who is?" stays a question (E-1325).
				if s = deed + " … "; strings.Contains(all[from+i], "?") {
					s = deed + " …? "
				}
				all[from+i] = s
			}
			step := fallback.ReplaceAllString(s, "")
			r.ifFails = r.ifFails || step != s
			if !isRequest(rest(step)) {
				unclear(s)
			}
			goes = goes || deletes.MatchString(spoken(s))
		}
		// "Install it. Only for HR" says for whom: it belongs to the request.
		for clear && putsIn.MatchString(spoken(strings.Join(all[from:to+1], " "))) && to+1 < len(all) && limits(all[to+1]) {
			to++
		}
		for _, s := range all[to+1:] {
			// Right after "delete it", not in a later message, where it
			// may take the request back.
			if left, why := withoutReason(s); goes && why && left == "" {
				continue
			}
			if withdraws(rest(fallback.ReplaceAllString(s, ""))) {
				unclear(s)
			}
		}
		for _, s := range later {
			if withdraws(rest(s)) {
				unclear(s)
			}
		}
		slices.Sort(without)
		r.asks, r.without, r.clear = strings.TrimSpace(strings.Join(all[from:to+1], "")), slices.Compact(without), clear
		r.message = wrote[i]
		return r
	}
	return r
}

// isRequest tells whether sentence s asks for what it says, now and without
// a condition.
func isRequest(s string) bool {
	p := heard(spoken(s))
	no := p
	if rest, why := withoutReason(s); why && deletes.MatchString(spoken(rest)) {
		no = heard(spoken(rest))
	}
	return !saysNo.MatchString(no) && !noThen(s) && !depends.MatchString(p) &&
		!strings.Contains(strings.ReplaceAll(p, " as soon as possible ", " "), " as soon as ") &&
		(!strings.Contains(s, "?") || (polite.MatchString(p) || youDo.MatchString(p) && !wonders.MatchString(p)) && !asksBack.MatchString(p))
}

// notComma ends a clause with a "no": "open it to marketing never, ask me first".
var notComma = regexp.MustCompile(`(?i)\b(?:never|not|nicht|nie|niemals)\s*(?:[,;:]|\s[-–—]+\s)`)

// noThen tells whether a clause of s ends with a "no" to what stands before
// it. Read without its comma it could be one to being asked (E-1702).
func noThen(s string) bool {
	return slices.ContainsFunc(notComma.FindAllStringIndex(s, -1), func(at []int) bool {
		return saysNo.MatchString(heard(spoken(s[:at[1]])))
	})
}

// withoutReason is sentence s without the clause at its start or its end
// that says nobody uses the thing any more, and whether it had one. What
// stays is "" when s says nothing else.
func withoutReason(s string) (string, bool) {
	var clauses []string
	for _, c := range clauseEnd.Split(strings.ToLower(s), -1) {
		if !thanks.MatchString(strings.TrimSpace(wordsOf(c))) {
			clauses = append(clauses, c)
		}
	}
	why := func(c string) bool {
		p := spoken(c)
		// "We don't need to any more" is about the deleting.
		return unused.MatchString(strings.TrimSpace(p)) && !deletes.MatchString(p) && !strings.Contains(p, " to ") && !strings.Contains(p, " zu ")
	}
	n := len(clauses)
	switch {
	case n > 0 && why(clauses[n-1]):
		return strings.Join(clauses[:n-1], ", "), true
	case n > 0 && why(clauses[0]):
		return strings.Join(clauses[1:], ", "), true
	}
	return s, false
}

// limits tells whether sentence s, right after the request for an install,
// says no more than for whom it is: an "only" is all that would take it back.
// Whether the call keeps to it, groupsAsked checks.
func limits(s string) bool {
	p := spoken(s)
	rest := onlyFor.ReplaceAllString(p, " ")
	return rest != p && !withdraws(rest) && isRequest(rest) && !strings.Contains(s, "?")
}

// withdraws tells whether sentence s, written after a request, may take it
// back or limit it.
func withdraws(s string) bool {
	p := heard(spoken(s))
	at := depends.FindStringIndex(p)
	return saysNo.MatchString(p) || noThen(s) || takesBack.MatchString(p) || letsBe.MatchString(p) || at != nil && at[0] == 0
}
