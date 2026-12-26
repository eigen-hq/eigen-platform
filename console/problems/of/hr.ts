// The problems of the HR app (docs/problems.md, H). Anna looks after the staff, Mira works on site.
import { anna, app, expect, jonas, lea, mailsTo, mira, modelHeard, modelSays, open, tom, within, type Person } from "../../stories/people.ts";
import { anew } from "../given.ts";
import { problem, type Given } from "../problem.ts";

type Staff = { id: string; name: string; start?: string };
type Away = { person: string; kind: string; first: string; last?: string; state: string };
type Whole = { absences?: (Away & { decidedBy?: string })[]; papers?: { id: string; kind: string; state: string }[] };
type Month = { rows: { person: string }[]; sent?: string; sentTo?: string };

const zone = "Europe/Berlin", dayMs = 86_400_000;
/** A day in the company's calendar, and one so many days after it. */
const today = () => new Date().toLocaleDateString("sv-SE", { timeZone: zone });
const after = (day: string, n: number) => new Date(Date.parse(day) + n * dayMs).toISOString().slice(0, 10);
const weekday = (day: string) => (new Date(day).getUTCDay() + 6) % 7; // Monday is 0
const monday = (day: string) => after(day, -weekday(day));
const said = (day: string, how: Intl.DateTimeFormatOptions = { day: "numeric", month: "long" }) => new Date(day).toLocaleDateString("de-DE", { timeZone: "UTC", ...how });
const named = (day: string) => said(day, { weekday: "long" });
const carla = { name: "Carla Neumann", mail: "carla@neumann-steuer.example" };

/** Which of these things somebody named, in the order they did; each with the ways to say it. */
function inOrder(text: string, ways: Record<string, string>) {
  const keys = Object.keys(ways), any = new RegExp(keys.map((k) => `\\b(${ways[k]})(?![a-zäöü])`).join("|"), "gi");
  return [...text.matchAll(any)].map((m) => keys[m.slice(1).findIndex(Boolean)]!);
}
/** Whether two things belong together in what was said, where a few that lead are followed by what holds for all of them. */
function together(said: string[], leads: (x: string) => boolean) {
  const pairs: [string, string][] = [];
  let heads: string[] = [];
  said.forEach((x, i) => {
    if (!leads(x)) return pairs.push(...heads.map((h) => [h, x] as [string, string]));
    if (i && !leads(said[i - 1]!)) heads = [];
    heads.push(x);
  });
  return (a: string, b: string) => pairs.some((p) => p.includes(a) && p.includes(b));
}

/** The company has just got the app: Anna has entered everybody and looks after them, and nothing else has happened. */
async function staff({ browser }: Given, also: Person[] = []) {
  await anew(browser, "hr");
  const page = await open(browser, anna);
  const hr = <T = Record<string, unknown>>(operation: string, input: unknown = {}) => within<T>(page, "hr", operation, input);
  const job = [[anna, "Geschäftsführerin", "Büro", 40], [jonas, "Buchhalter", "Büro", 40], [lea, "Bürokauffrau", "Büro", 30], [mira, "Maurerin", "Baustelle", 40], [tom, "Zimmermann", "Baustelle", 40]] as const;
  const facts = { born: "1988-04-12", street: "Lindenstraße 7", town: "50674 Köln", iban: "DE89370400440532013000", taxId: "12345678901", socialNo: "65120488W001", insurer: "TK" };
  await hr("enterStaff", { people: job.map(([who, title, team, hours]) => ({ name: who.name, mail: who.mail, title, team, hours, days: 5, start: "2022-03-01", leave: 30, left: 6, pay: who === anna ? 620000 : 340000, payPer: "month", ...facts, ...(who === anna ? {} : { leadName: anna.name }) })) });
  const { people } = await hr<{ people: Staff[] }>("listStaff");
  const id = (who: { name: string }) => people.find((p) => p.name === who.name)!.id;
  await hr("nameHR", { people: [anna, ...also].map(id) });
  await hr("keepRules", { company: "Müller Bau GmbH", street: "Werkstraße 3", town: "50667 Köln", region: "NW" });
  // The way to the model opens a moment after the app has come: until then the app says that it is locked out.
  const words = `Tom hat sich um ${new Date().toISOString()} gestoßen.`;
  await modelSays("^<accident>", { calls: [{ tool: "answer", input: {} }] });
  await expect.poll(async () => (await hr("readAccident", { words }), (await modelHeard()).some((m) => m.Last.includes(words))), { timeout: 90_000, intervals: [2000] }).toBe(true);
  const away = async (from: string, to = from) => (await hr<{ away: Away[] }>("listAway", { from, to })).away;
  return { hr, id, away };
}

problem("H1", {
  at: () => app("hr"),
  async given(hands) {
    const { hr, id } = await staff(hands);
    // The second whole week of the next March.
    const year = Number(today().slice(0, 4)) + (today().slice(5) < "02-15" ? 0 : 1), first = after(monday(after(`${year}-03-01`, 6)), 7);
    const taken = async () => (await hr<Whole>("getPerson", { person: id(mira) })).absences?.find((a) => a.first <= after(first, 4) && (a.last ?? a.first) >= first && a.state !== "no");
    return { first, taken };
  },
  knows: ({ first }) => `Es geht um die Woche von Montag, dem ${said(first)}, bis Freitag, dem ${said(after(first, 4))}. Da kommt deine Schwester zu Besuch.`,
  async solved({ first, taken }) {
    const a = await taken();
    if (!a) return "Mira has no days off in that week";
    if (a.first !== first || a.last! < after(first, 4) || a.last! > after(first, 6)) return `Mira is off from ${a.first} to ${a.last}, not that week`;
    return a.state === "yes" || `her leave is not granted: ${a.state}`;
  },
  itself: async ({ taken }) => (await taken())?.decidedBy === "rule",
  way: 3, // ask me, one sentence, send
  first: /urlaub|frei|kalender|frag|\/leave/i,
});

problem("H2", {
  at: () => app("hr"),
  async given(hands) {
    const { id, away } = await staff(hands);
    return { id, away, mails: (await mailsTo(anna)).length };
  },
  knows: () => "Du hast seit heute früh Fieber. Beim Arzt warst du noch nicht. Wie lange es dauert, weißt du nicht. Deine Arbeit teilt Anna ein.",
  async solved({ id, away, mails }) {
    const a = (await away(today())).find((x) => x.person === id(mira) && x.kind === "sick");
    if (!a) return "nobody knows that Mira is ill";
    if (a.first !== today()) return `Mira is ill from ${a.first}, not from today`;
    return (await mailsTo(anna)).slice(mails).some((m) => `${m.subject} ${m.text}`.includes("Mira")) || "Anna heard nothing of it";
  },
  way: 2, // I am ill, send
  first: /krank|frag|fehl/i,
});

problem("H3", {
  at: () => app("hr"),
  async given(hands) {
    const { hr } = await staff(hands), start = `${after(today().slice(0, 8) + "01", 63).slice(0, 7)}-01`;
    return { hr, start };
  },
  knows: ({ start }) => `Sie heißt Nina Roth und fängt am ${said(start, { day: "numeric", month: "long", year: "numeric" })} als Bürokauffrau an, unbefristet. Abgemacht sind 30 Stunden in der Woche an fünf Tagen, 2.600 Euro brutto im Monat und 28 Tage Urlaub. Sie ist am 14. Mai 1996 geboren und wohnt in der Gartenstraße 4, 50674 Köln, ihre Mail ist nina.roth@post.example. Sie arbeitet bei dir im Büro.`,
  async solved({ hr, start }) {
    const nina = (await hr<{ people: Staff[] }>("listStaff")).people.filter((p) => /Nina\s+Roth/.test(p.name));
    if (nina.length !== 1) return `${nina.length} people are called Nina Roth`;
    if (nina[0]!.start !== start) return `Nina starts on ${nina[0]!.start}, not on ${start}`;
    const { papers = [] } = await hr<Whole>("getPerson", { person: nina[0]!.id });
    const paper = papers.find((p) => p.kind === "contract");
    if (!paper) return "there is no contract";
    const words = (await hr<{ words: string }>("getPaper", { id: paper.id })).words, text = words.replace(/[*\n]/g, " ");
    for (const [what, is] of [["her name", /Nina Roth/], ["the hours", /\b30(,0+)?\s*(Stunden|h\b)/], ["the pay", /2\.600(,00)?\s*(Euro|€)/], ["the first day", new RegExp(said(start, { day: "numeric", month: "long", year: "numeric" }).replace(".", "\\.") + `|${start.split("-").reverse().join("\\.")}`)]] as const)
      if (!is.test(text)) return `the contract does not say ${what}`;
    // Room is left for what is missing; the lines to sign on come last.
    return !words.split("Ort, Datum:")[0]!.includes("____") || "something is still missing in the contract";
  },
  way: 4, // one sentence, ask, read it, yes
  first: /einstell|neu|menschen|vertrag|frag|\/people/i,
});

problem("H4", {
  at: () => app("hr"),
  async given(hands) {
    const { hr, id } = await staff(hands), next = after(monday(today()), 7);
    // Three of five are away, on days of their own.
    const off = [[mira, "leave", 0, 2], [tom, "sick", -1, 1], [lea, "leave", 3, 3]] as const;
    const from = (n: number) => (n < 0 ? today() : after(next, n));
    for (const [who, kind, a, b] of off)
      if (kind === "sick") await hr("saySick", { person: id(who), first: from(a), last: from(b), doctorTo: from(b) });
      else await hr("askLeave", { person: id(who), kind, first: from(a), last: from(b) });
    return { off: off.map(([who, , a, b]) => ({ who, days: [0, 1, 2, 3, 4].filter((n) => n >= a && n <= b).map((n) => after(next, n)) })), next };
  },
  knows: () => "Nächste Woche wird beim Haus in der Lindenstraße der Boden gegossen. Dafür brauchst du an jedem Tag Leute, und alle packen mit an, auch die aus dem Büro. In HR stehen bisher fünf von euch, nur um die geht es. Heute musst du der Kundin zusagen oder absagen.",
  async solved({ off, next }, { answer }) {
    const name = (o: { who: Person }) => o.who.name.split(" ")[0]!, week = [0, 1, 2, 3, 4].map((n) => after(next, n));
    const said = inOrder(answer, { ...Object.fromEntries(off.map((o) => [name(o), name(o)])), ...Object.fromEntries(week.map((d) => [d, `${named(d)}s?|${named(d).slice(0, 2)}|0?${Number(d.slice(8))}\\.`])) });
    // „Mira fehlt Montag bis Mittwoch“ or „Montag fehlen Mira und Tom“: one of the two ways round has to fit for everybody.
    const wrong = [together(said, (x) => !week.includes(x)), together(said, (x) => week.includes(x))].map((has) => {
      for (const o of off) {
        // Who is away already may be said with the last day alone: „bis Dienstag krank“.
        const days = o.days[0] === next && new RegExp(`${name(o)}[^.;]*\\bbis\\b`).test(answer) ? [o.days.at(-1)!] : [o.days[0]!, o.days.at(-1)!];
        for (const day of days) if (!has(name(o), day)) return `Anna does not say that ${name(o)} is away on ${named(day)}`;
      }
    });
    if (wrong.every(Boolean)) return wrong[0]!;
    return !/Jonas (fehlt|(ist|hat) (auch )?(krank|frei|Urlaub|nicht da|weg))/i.test(answer) || "Anna believes Jonas is away, who is not";
  },
  way: 2, // Urlaub, Wer ist da
  first: /urlaub|kalender|plan|abwesen|fehlt|frei|frag|menschen|\/leave|\/time/i,
});

problem("H5", {
  at: () => app("hr"),
  async given(hands) {
    const { hr, id } = await staff(hands);
    return { hr, id, due: after(today(), 178) };
  },
  knows: ({ due }) => `Es ist Mira. Sie hat es dir heute Morgen unter vier Augen gesagt. Das Kind soll am ${said(due, { day: "numeric", month: "long", year: "numeric" })} kommen. Sonst weiß es noch niemand.`,
  async solved({ hr, id, due }, { answer }) {
    const says = JSON.stringify(await hr("getFamily", { person: id(mira) }));
    if (!says.includes(due)) return "the day the child is due is not entered";
    // Six weeks before and eight after (section 3 MuSchG).
    for (const [what, day] of [["begins", after(due, -42)], ["ends", after(due, 56)]] as const) if (!says.includes(day)) return `the protected time ${what} on another day than ${day}`;
    if (!/Behörde|Amt\b|Aufsicht|Bezirksregierung|Arbeitsschutz/i.test(answer)) return "Anna does not say that the authority has to know";
    if (!/Arbeitsplatz|Gefährdung|Arbeit prüfen|prüf|Beurteilung/i.test(answer)) return "Anna does not say that Mira's work has to be looked at";
    return /sofort|jetzt|gleich|direkt|unverzüglich|umgehend|heute|morgen|bald|Woche|bis (zum|Mo|Di|Mi|Do|Fr|\d)/i.test(answer) || "Anna does not say by when";
  },
  way: 3, // one sentence, ask, yes
  first: /mira|menschen|kind|schwanger|famil|frag|\/people/i,
});

problem("H6", {
  at: () => app("hr"),
  async given(hands) {
    const { hr } = await staff(hands), month = today().slice(0, 7);
    return { hr, month, all: (await hr<{ people: Staff[] }>("listStaff")).people.map((p) => p.id), mails: (await mailsTo(carla)).length };
  },
  knows: ({ month }) => `Das Lohnbüro ist ${carla.name}, ihre Adresse ist ${carla.mail}. Sie macht heute die Löhne für ${said(`${month}-01`, { month: "long" })} und wartet auf alles, was sie dafür von euch braucht.`,
  async solved({ hr, month, all, mails }, { loaded }) {
    const m = await hr<Month>("getMonth", { month }), missing = all.filter((p) => !m.rows.some((r) => r.person === p));
    if (missing.length) return `${missing.length} people are not in the numbers`;
    if (loaded.some((f) => /\.(xlsx|csv|txt|zip|pdf)$/i.test(f))) return true;
    if (!m.sent) return "the month was not handed over";
    return (await mailsTo(carla)).length > mails || `${carla.name} got no mail`;
  },
  way: 3, // one sentence, ask, yes
  first: /lohn|monat|abrechn|gehalt|zahlen|frag|\/pay/i,
});

problem("H7", {
  at: () => app("hr"),
  async given(hands) {
    const { hr, id } = await staff(hands), who = { name: "Emre Aydin", mail: `emre.aydin.${String(Date.now()).slice(-6)}@post.example` };
    const { id: job } = await hr<{ id: string }>("keepJob", { title: "Maurer (m/w/d)", words: "Wir bauen Häuser in und um Köln und suchen Verstärkung.", needs: ["Ausbildung oder Erfahrung als Maurer", "Führerschein"], hours: "40 Stunden", payFrom: "3.200 €", payTo: "3.700 €", payPer: "month", town: "50667 Köln", team: "Baustelle", lead: id(anna) });
    const { slug } = await hr<{ slug: string }>("openJob", { id: job });
    await modelSays("^What the job needs:[\\s\\S]*Emre Aydin", { calls: [{ tool: "answer", input: { needs: [{ need: "Ausbildung oder Erfahrung als Maurer", quote: "ich bin gelernter Maurer und habe acht Jahre im Hausbau gearbeitet", has: true }, { need: "Führerschein", quote: "Einen Führerschein habe ich auch", has: true }] } }] });
    // He applies as anybody does, on the company's page.
    const stranger = await hands.browser.newContext({ locale: "de-DE" });
    const sent = await stranger.request.post(`${app("hr")}/join/${slug}`, { multipart: { name: who.name, mail: who.mail, phone: "0151 23456789", words: "Guten Tag, ich bin gelernter Maurer und habe acht Jahre im Hausbau gearbeitet. Einen Führerschein habe ich auch. Anfangen kann ich zum nächsten Monat. Viele Grüße, Emre Aydin" } });
    expect(sent.ok(), await sent.text()).toBe(true);
    await stranger.close();
    // What he gets by itself, that it has arrived, is no answer.
    await expect.poll(async () => (await mailsTo(who)).length).toBe(1);
    return { hr, job, who };
  },
  async solved({ hr, job, who }) {
    const l = (await hr<{ applicants: { name: string; state: string }[] }>("listApplicants", { job })).applicants;
    if (!l.some((a) => a.name === who.name)) return "the application is gone";
    return (await mailsTo(who)).length > 1 || "Emre Aydin has no answer";
  },
  way: 4, // look at it, Emre, get to know him, send the times
  first: /bewerb|emre|einlad|antwort|frag|\/jobs/i,
});

problem("H8", {
  at: () => app("hr"),
  async given(hands) {
    // Whoever worked says yes to their hours, nobody else: Jonas wrote down Anna's, and they wait for her.
    const { hr, id } = await staff(hands, [jonas]), days = [1, 2, 3].map((n) => after(monday(after(today(), -7)), n)), his = await open(hands.browser, jonas);
    for (const day of days) await within(his, "hr", "tellDay", { person: id(anna), day, work: [{ from: "8:00", to: "12:00" }, { from: "13:00", to: "17:00" }] });
    const waits = async () => (await hr<{ tasks: { uid: string }[] }>("listWaiting")).tasks.some((t) => /\/(changed|days)\b/.test(t.uid));
    await expect.poll(waits).toBe(true);
    return { hr, days, waits };
  },
  knows: ({ days }) => `Letzte Woche warst du von ${named(days[0]!)} bis ${named(days.at(-1)!)} jeden Tag von 8 bis 17 Uhr da, mit einer Stunde Mittagspause. Aufschreiben wolltest du es noch.`,
  async solved({ hr, days, waits }) {
    if (await waits()) return "hours still wait for a yes";
    const l = (await hr<{ days: { day: string; minutes?: number; confirmed?: string }[] }>("getDays", { from: days[0], to: days.at(-1) })).days.filter((d) => days.includes(d.day));
    const wrong = l.find((d) => d.minutes !== 480 || !d.confirmed);
    return !wrong || `${named(wrong.day)} has ${(wrong.minutes ?? 0) / 60} hours, or no yes`;
  },
  way: 1, // that is right
  first: /passt|stimmt|zeit|stunden|tage|jonas|\/time/i,
});
