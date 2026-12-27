// A question to the audit log in German (src/lib/auditask.ts). What its words
// mean is put beside it in English, so one set of rules reads both languages.
// The word the log is searched for comes back as said() writes it (audit.ts).
import { readAsk as read, type Asked, type Span } from "../../../src/lib/auditask.ts";
export * from "../../../src/lib/auditask.ts";

// \b knows no umlauts: a word that starts like this, and exactly this one.
const starts = (words: string) => new RegExp(`(?<!\\p{L})(?:${words})`, "u");
const is = (words: string) => new RegExp(`(?<!\\p{L})(?:${words})(?!\\p{L})`, "u");

const NUMBERS = ["zwei", "drei", "vier", "fünf", "sechs", "sieben", "acht", "neun", "zehn", "elf", "zwölf"];
const DAYS = { sonntag: "sunday", montag: "monday", dienstag: "tuesday", mittwoch: "wednesday", donnerstag: "thursday", freitag: "friday", samstag: "saturday", sonnabend: "saturday" };
const DELETED = starts("gelöscht|lösch|delet");

const MEANS: [RegExp, string][] = [
  // When.
  [is("(?:letzte|vergangene|heute) nacht"), "last night"],
  [is("gestern"), "yesterday"],
  [is("heute|heutigen?"), "today"],
  [is("diese[rn]? woche"), "this week"],
  [is("(?:letzt|vorig|vergangen)e[rn]? woche"), "last week"],
  [is("diese[nmr]? monat"), "this month"],
  [is("(?:letzt|vorig|vergangen)e[nmr]? monat"), "last month"],
  ...Object.entries(DAYS).map(([de, en]): [RegExp, string] => [starts(de), en]),
  // What was done.
  [starts("neu ?(?:zu ?)?(?:ge)?start|neustart"), "restart"],
  [starts("aktualisier"), "update"],
  [starts("freigegeben|freigeb|freigab|genehmig|erlaubt|zugestimmt|ja gesagt"), "approve"],
  [starts("entfern|deinstallier"), "remove"],
  [DELETED, "remove"],
  [starts("gesperrt|sperr"), "lock"],
  [starts("neue[nr]? (?:person|leute|mitarbeit|kolleg)|(?:person|personen|konto|konten) (?:hinzugefügt|angelegt|erstellt)"), "new person"],
  // How it went, and who did it.
  [starts("ausgefallen|ausf[aä]ll|ausfiel|kaputt|abgestürzt|abst[uü]rz|störung|vorf[aä]ll|angriff|angegriffen|nicht erreichbar|down|offline"), "outage"],
  [starts("fehlgeschl|fehlschl|fehler|schief|daneben|gescheitert|scheiter|misslungen|zurückgenommen|rückgängig gemacht|nicht (?:\\S+ )?(?:geklappt|funktioniert|gegangen|gelungen|gelaufen|durch)"), "failed"],
  [starts("sicherheit|admin[ -]?recht|zweite[nrm]? faktor|codes? vom handy|(?:verlorene|neue)[sn]? handy|(?:neue[rn]?|zum|als) admin|admin geworden"), "security"],
  [starts("agent"), "agents"],
  [starts("plattform|von selbst|von allein|automatisch"), "platform"],
  [starts("server (?:hinzugefügt|dazu|aufgenommen|entfernt|herausgenommen)"), "machines added"],
  [starts("menschen|leute|personen|mitarbeit|kolleg"), "people"],
  [is("habe? ich|ich habe?|meine (?:eigenen )?(?:änderungen|aktionen)"), "i did"],
];

// What the log calls it in German, and what German says apart where English does not.
const WORD: Record<string, string> = { restart: "neu gestartet", restore: "wiederhergestellt", install: "installiert", approve: "genehmigt", lock: "gesperrt", user: "hinzugefügt" };
const APART: [RegExp, string][] = [
  [starts("zurück(?:ge|zu)?hol|wiederher"), "wiederhergestellt"],
  [starts("gesichert|sicher(?:n|t|te|ung|ungen)(?!\\p{L})"), "gesichert"],
  [starts("abgelehnt|ablehn"), "abgelehnt"],
  [starts("eingeladen|einlad|invit"), "eingeladen"],
];
const STORED = starts("postf|gruppe|notiz|eintr|export|datei");
const APP_OR_PERSON = starts("app|person|konto|konten|leute|mitarbeit|kolleg");

/** Mailboxes, groups, notes and files are "gelöscht" in the log, apps and people "entfernt", whichever the question says. */
const removed = (q: string, app?: string) => (STORED.test(q) || (DELETED.test(q) && !app && !APP_OR_PERSON.test(q)) ? "gelöscht" : "entfernt");

/** "Letzte 7 Tage", "in den letzten zwei Wochen", "seit 3 Tagen". */
function lastDays(q: string): string {
  const [, n = "", unit = ""] = is(`(?:letzten?|vergangenen?|seit) (\\d{1,2}|${NUMBERS.join("|")}) (tag|woche)(?:e|en|n)?`).exec(q) ?? [];
  return n && `last ${NUMBERS.includes(n) ? NUMBERS.indexOf(n) + 2 : n} ${unit === "tag" ? "days" : "weeks"}`;
}

/** The day before yesterday, which English has no word for. */
function vorgestern(now: number): Span {
  const [from, to] = [-2, -1].map((shift) => {
    const d = new Date(now);
    d.setHours(0, 0, 0, 0);
    return d.setDate(d.getDate() + shift);
  }) as [number, number];
  return { from, to, label: "vorgestern" };
}

/** The filters a question stands for; empty when nothing in it was understood. */
export function readAsk(text: string, ctx: Parameters<typeof read>[1], now = Date.now()): Asked {
  let q = ` ${text.toLowerCase().replace(/[^\p{L}\p{N}@._-]+/gu, " ").trim()} `;
  const has = (w: string) => q.includes(` ${w.toLowerCase()} `);
  const names = [...Object.entries(ctx.people).flatMap(([user, name]) => [name, user, name.split(" ")[0]!]), ...Object.entries(ctx.apps).flat()].filter((n) => n.length > 1);
  // "Annas Änderungen" is about Anna, unless somebody is called Annas.
  const owners = names.filter((n) => has(`${n}s`) && !names.some((x) => x.toLowerCase() === `${n}s`.toLowerCase()));
  // A name says who, never when or what: Markus Freitag is no day.
  for (const n of names) q = q.replace(` ${n.toLowerCase()} `, " ");

  const a = read([text, ...owners, lastDays(q), ...MEANS.flatMap(([r, en]) => (r.test(q) ? [en] : []))].join(" "), ctx, now);
  const span = is("vorgestern").test(q) ? vorgestern(now) : a.span;
  const word = APART.find(([r]) => r.test(q))?.[1] ?? (a.word === "remove" ? removed(q, a.target) : a.word && (WORD[a.word] ?? a.word));
  return { ...a, ...(span && { span }), ...(word && { word }) };
}
