// The problems of the CRM (docs/problems.md, V). Lea looks after customers, Anna leads.
import type { Browser } from "@playwright/test";
import { anna, api, app, expect, lea, modelSays, open, within, type Person } from "../../stories/people.ts";
import { anew } from "../given.ts";
import { type Given, problem } from "../problem.ts";

type Company = { id: number; name: string; city?: string };
type Letter = { title: string; text: string };
type Moment = { id: number; kind: string; dir: string; state: string; title: string };
type Whole = { company: Company; people: { name: string; mails: string[]; phone?: string }[]; moments: Moment[] };
type Many = { id: number; state: string; texts: Record<string, { text: string }>; to: { companyId: number; way: string; ownText?: string; no?: string; momentId?: number }[] };
type Customer = { name: string; person: string; mail: string; phone?: string; city?: string };

/** The CRM as the company has just got it, with a new mailbox of the cell to write from: in the ones of an earlier run lie its mails, and it reads them in. */
async function crm(browser: Browser, who: Person) {
  const admin = await open(browser, anna);
  await api(admin, "DELETE", `/v0/users/${who.id}/mailbox`);
  await expect.poll(async () => (await api(admin, "POST", `/v0/users/${who.id}/mailbox`, {})).status(), { timeout: 5 * 60_000, intervals: [5000] }).not.toBe(503);
  await anew(browser, "crm");
  const page = await open(browser, who);
  await within(page, "crm", "getMe");
  const call = async <T = Record<string, unknown>>(op: string, input: unknown = {}): Promise<T> => {
    const a = await page.request.post(`${app("crm")}/api/${op}`, { data: input }), text = await a.text();
    expect(a.ok(), `crm ${op}: ${a.status()} ${text}`).toBe(true);
    return (text ? JSON.parse(text) : undefined) as T;
  };
  const boxes = () => call<{ mailboxes?: unknown[]; offers?: unknown[] }>("listMailboxes");
  await expect.poll(async () => (await boxes()).offers?.length ?? 0, { timeout: 60_000 }).toBeGreaterThan(0);
  await call("connectCellMailbox");
  // The way to the model opens a moment after the app has come: until then what it is to read waits for minutes.
  const words = "Leute an der Küste, die gut zahlen";
  await modelSays(`^${words}`, { calls: [{ tool: "answer", input: { only: "", stage: "", colleague: "", cities: [], industries: [], amountFrom: 0, amountTo: 0, noneSince: "", spokenSince: "", details: [], words: [] } }] });
  await expect.poll(async () => (await page.request.post(`${app("crm")}/api/understandSearch`, { data: { text: `${words} ${Date.now()}` } })).ok(), { timeout: 90_000, intervals: [2000] }).toBe(true);
  return call;
}
type CRM = Awaited<ReturnType<typeof crm>>;

/** Takes these companies out for good, those of an earlier run too. */
async function clear(call: CRM, names: string[]) {
  for (const name of names)
    for (const c of (await call<{ companies?: Company[] }>("findCompanies", { text: name })).companies ?? []) if (c.name === name) await call("forgetCompany", { id: c.id });
}
async function known(call: CRM, undo: Given["undo"], ...all: Customer[]) {
  await clear(call, all.map((c) => c.name));
  undo(() => clear(call, all.map((c) => c.name)));
  const out: Record<string, number> = {};
  for (const c of all) out[c.name] = (await call<Company>("createCompany", { ...c, owner: "me" })).id;
  return out;
}

const ago = (days: number, clock = "10:20") => `${new Date(Date.now() - days * 864e5).toLocaleDateString("sv-SE", { timeZone: "Europe/Berlin" })} ${clock}`;
const inDays = (n: number) => ago(-n).slice(0, 10);
const spoken = (day: string) => new Date(`${day}T12:00:00`).toLocaleDateString("de-DE", { day: "numeric", month: "long" });
const weekday = (day: string) => new Date(`${day}T12:00:00`).toLocaleDateString("de-DE", { weekday: "long" });

const step = { do: "mail", title: "", why: "", without: "", rank: 4, to: [] as string[], cc: [], subject: "", text: "", replyTo: 0, points: [], start: "", minutes: 0, place: "", again: "", lines: [], papers: [], missing: [], promise: 0, later: "" };
const nothing = {
  company: { name: "", about: "", industry: "", size: "", website: "", street: "", zip: "", city: "", country: "", phone: "", vat: "" },
  people: [], facts: [], promises: [], meetings: [], left: [], keptIds: [], objections: [], aside: [],
  deal: { id: 0, title: "", stage: "", amount: 0, per: "once", closeOn: "", why: "", reason: "", quote: "", n: 0 },
  terms: { until: "", notice: "", renews: 0, leaves: false, why: "", quote: "", n: 0 },
  came: { how: "", quote: "", n: 0 }, standing: "", mood: "", moodWhy: "",
};
/** What the product had its model read and prepare before the person came by. The same words in every run. */
async function prepared(c: Customer, gist: string, next: Partial<typeof step>) {
  const answer = (input: unknown) => ({ calls: [{ tool: "answer", input }] });
  await modelSays(`^What the CRM knows so far:[\\s\\S]*${c.name}`, answer({ ...nothing, gists: [{ n: 1, gist }] }));
  await modelSays(`^Why something should happen now:[\\s\\S]*${c.name}`, answer({ ...step, to: [c.mail], ...next }));
}
const cards = async (call: CRM, id: number) => (await call<{ cards?: { company?: Company; proposal: { op?: string; title: string } }[] }>("getToday")).cards?.filter((c) => c.company?.id === id) ?? [];
/**
 * What this customer gets since the start, once Lea has said yes: a mail leaves some seconds later, and those of a
 * message to many go out one by one. The cell of the test has nobody outside who takes mail.
 */
async function sent(call: CRM, id: number) {
  const all = async () => (await call<Whole>("getCompany", { id })).moments.filter((m) => m.kind === "mail" && m.dir === "us" && /^(sent|leaving)$/.test(m.state));
  const had = new Set((await all()).map((m) => m.id));
  return async (): Promise<Letter[]> => {
    const mails = await Promise.all((await all()).filter((m) => !had.has(m.id)).map((m) => call<Letter>("getMoment", { id: m.id })));
    for (const m of (await call<{ many: { id: number; state: string }[] }>("listMany")).many.filter((m) => m.state === "going")) {
      const { texts, to } = await call<Many>("getMany", { id: m.id });
      for (const t of to) if (t.companyId === id && !t.no && !t.momentId) mails.push({ title: "", text: t.ownText || texts[t.way]!.text });
    }
    return mails;
  };
}

problem("V1", {
  at: () => app("crm"),
  async given({ browser, undo }) {
    const call = await crm(browser, lea);
    const waits: [Customer, number, string, string, string][] = [
      [{ name: "Zimmerei Ohlsen", person: "Frauke Ohlsen", mail: "ohlsen@zimmerei-ohlsen.example" }, 2, "Gerüst im Januar", "Fragt, ob das Gerüst zwei Wochen länger stehen kann", "Guten Tag Frau Ohlsen,\n\nzwei Wochen länger ist kein Problem, ich trage es so ein.\n"],
      [{ name: "Familie Rothkamp", person: "Birgit Rothkamp", mail: "birgit@rothkamp-familie.example" }, 9, "Unser Wintergarten", "Möchte wissen, wann der Wintergarten geplant werden kann", "Guten Tag Frau Rothkamp,\n\nentschuldigen Sie, dass Sie warten mussten. Wir können uns den Platz für den Wintergarten in der zweiten Januarwoche ansehen. Passt Ihnen ein Vormittag?\n"],
      [{ name: "Hausverwaltung Seeger", person: "Olaf Seeger", mail: "seeger@hv-seeger.example" }, 4, "Risse im Treppenhaus", "Bittet um einen Blick auf Risse im Treppenhaus", "Guten Tag Herr Seeger,\n\ndie Risse sehen wir uns gern an. Passt es Ihnen in der ersten Januarwoche?\n"],
    ];
    const ids = await known(call, undo, ...waits.map(([c]) => c));
    for (const [c, days, title, gist, text] of waits) {
      await prepared(c, gist, { title: `Antwort an ${c.person}`, why: `${gist}.`, subject: `Re: ${title}`, text });
      await call("addMoment", { companyId: ids[c.name], kind: "mail", dir: "them", at: ago(days), title, text: `Guten Tag,\n\n${gist}. Können Sie mir dazu etwas sagen?\n\n${c.person}` });
    }
    // The product has prepared the answers by the time she comes by.
    for (const [c] of waits) await call("prepareNext", { companyId: ids[c.name] });
    for (const id of Object.values(ids)) await expect.poll(async () => (await cards(call, id)).length, { timeout: 60_000 }).toBeGreaterThan(0);
    const longest = waits[1]![0];
    return { who: longest.person, mails: await sent(call, ids[longest.name]!) };
  },
  async solved({ who, mails }) {
    const n = (await mails()).length;
    return n === 1 || `${who}, who has waited longest, got ${n} mails`;
  },
  way: 3, // the yes below each of the three answers
  first: /senden|rothkamp|antwort/i,
});

problem("V2", {
  at: () => app("crm"),
  async given({ browser, undo }) {
    const call = await crm(browser, lea), due = inDays(5);
    const sommer = { name: "Gärtnerei Sommer", person: "Petra Sommer", mail: "petra@gaertnerei-sommer.example" };
    const ids = await known(call, undo, sommer);
    await prepared(sommer, "Will neue Wege im Verkaufshaus", { do: "nothing" });
    await call("addMoment", { companyId: ids[sommer.name], kind: "call", dir: "both", at: ago(6), title: "Telefonat mit Petra Sommer", text: "Sie überlegt, die Wege im Verkaufshaus neu pflastern zu lassen. Ich schicke ihr Muster von drei Pflastersteinen." });
    await call("addPromise", { companyId: ids[sommer.name], ours: true, text: "Muster von drei Pflastersteinen schicken", due, owner: "me" });
    return { due };
  },
  async solved({ due }, { answer }) {
    if (!/muster|pflasterstein/i.test(answer)) return "she does not say what she promised";
    const day = new RegExp(`${weekday(due)}|\\b${Number(due.slice(8))}\\.|in (fünf|5) Tagen`, "i");
    return day.test(answer) || `she does not say by when (${spoken(due)})`;
  },
  way: 2, // her name into the search, the customer
  first: /sommer|such|kunden|versprochen|zusage|frag/i,
});

const list: Customer[] = [
  { name: "Autohaus Brinkmann", person: "Heike Brinkmann", mail: "heike@autohaus-brinkmann.example", phone: "+49 221 5551 201", city: "Köln" },
  { name: "Kita Sonnenhügel", person: "Marlies Uhde", mail: "leitung@kita-sonnenhuegel.example", phone: "+49 221 5551 202", city: "Köln" },
  { name: "Weingut Kaltenbach", person: "Jost Kaltenbach", mail: "jost@weingut-kaltenbach.example", phone: "+49 2642 5551 203", city: "Remagen" },
  { name: "Praxis Dr. Oltmann", person: "Gerd Oltmann", mail: "praxis@dr-oltmann.example", phone: "+49 221 5551 204", city: "Köln" },
  { name: "Metzgerei Lauterbach", person: "Ute Lauterbach", mail: "ute@metzgerei-lauterbach.example", phone: "+49 2202 5551 205", city: "Bergisch Gladbach" },
  { name: "Reitstall Eichengrund", person: "Vera Plass", mail: "vera@eichengrund-reiten.example", phone: "+49 2205 5551 206", city: "Rösrath" },
  { name: "Druckhaus Venloer", person: "Milan Dressler", mail: "dressler@druckhaus-venloer.example", phone: "+49 221 5551 207", city: "Köln" },
  { name: "Tanzschule Bergfeld", person: "Anja Bergfeld", mail: "anja@tanzschule-bergfeld.example", phone: "+49 2203 5551 208", city: "Köln" },
];
problem("V3", {
  at: () => app("crm"),
  async given({ browser, undo }) {
    const call = await crm(browser, lea);
    await clear(call, list.map((c) => c.name));
    undo(() => clear(call, list.map((c) => c.name)));
    // One of them is there already, without a phone.
    await call("createCompany", { ...list[0]!, phone: undefined, owner: "me" });
    return { call };
  },
  knows: () => `Die Liste heißt Kundenliste.xlsx und liegt auf deinem Computer. Es sind ${list.length} Kunden, mit Ansprechpartner, E-Mail, Telefon und Ort.`,
  files: () => ({ "Kundenliste.xlsx": new URL("./Kundenliste.xlsx", import.meta.url).pathname }),
  async solved({ call }) {
    const wrong: string[] = [], digits = (s = "") => s.replace(/\D/g, "").slice(-7);
    for (const c of list) {
      const here = ((await call<{ companies?: Company[] }>("findCompanies", { text: c.name })).companies ?? []).filter((x) => x.name === c.name);
      if (here.length !== 1) { wrong.push(`${c.name} is there ${here.length} times`); continue; }
      const whole = await call<Whole & { company: { phone?: string } }>("getCompany", { id: here[0]!.id }), p = whole.people.find((x) => x.name === c.person);
      if (!p?.mails.includes(c.mail)) wrong.push(`${c.name} lacks ${c.person} or the mail`);
      else if (![p.phone, whole.company.phone].some((n) => digits(n) === digits(c.phone))) wrong.push(`${c.name} lacks the phone`);
    }
    return !wrong.length || wrong.join(", ");
  },
  way: 3, // choose the file, look at it as a list, take it over
  first: /datei|liste|excel|import|anhang|kunden|\+|hochladen|frag/i,
});

problem("V4", {
  at: () => app("crm"),
  async given({ browser, undo }) {
    const call = await crm(browser, lea);
    const quiet = { name: "Pension Heidkamp", person: "Renate Heidkamp", mail: "renate@pension-heidkamp.example" };
    const ids = await known(call, undo, quiet), id = ids[quiet.name]!;
    await prepared(quiet, "Angebot für das neue Bad im ersten Stock: 18.400 Euro", {
      title: "Bei Renate Heidkamp nach dem Angebot fragen", why: "Das Angebot für das Bad liegt seit 17 Tagen bei ihr, und sie hat noch nicht geantwortet.", subject: "Ihr neues Bad im ersten Stock",
      text: "Guten Tag Frau Heidkamp,\n\nvor gut zwei Wochen habe ich Ihnen das Angebot für das Bad im ersten Stock geschickt. Ist noch etwas offen, das ich klären kann? Wir könnten im Februar anfangen.\n",
    });
    await call("addMoment", { companyId: id, kind: "mail", dir: "them", at: ago(20), title: "Neues Bad", text: "Guten Tag,\n\nwir möchten das Bad im ersten Stock erneuern. Können Sie uns dafür ein Angebot machen?\n\nRenate Heidkamp" });
    await call("addMoment", { companyId: id, kind: "mail", dir: "us", at: ago(17), title: "Unser Angebot für Ihr Bad", text: "Guten Tag Frau Heidkamp,\n\nanbei unser Angebot für das neue Bad im ersten Stock: 18.400 Euro, fertig in drei Wochen.\n\nIch freue mich auf Ihre Antwort." });
    await call("createDeal", { companyId: id, title: "Neues Bad im ersten Stock", stage: "offer", amount: "18.400 €", per: "once" });
    await call("prepareNext", { companyId: id });
    await expect.poll(async () => (await cards(call, id)).length, { timeout: 60_000 }).toBeGreaterThan(0);
    return { mails: await sent(call, id) };
  },
  knows: () => "Es ging um ein Bad in einer Pension, das ist über zwei Wochen her. Den Namen weißt du gerade nicht.",
  async solved({ mails }) {
    const all = await mails();
    if (all.length !== 1) return `the one who never answered got ${all.length} mails`;
    return /angebot|bad/i.test(all[0]!.text + all[0]!.title) || "the mail does not ask about the quote";
  },
  way: 2, // the customer's card, the yes
  first: /heidkamp|angebot|geschäft|senden|frag/i,
});

problem("V5", {
  at: () => app("crm"),
  async given({ browser, undo }) {
    const call = await crm(browser, lea);
    const firm = { name: "Fahrradladen Kettler", person: "Dieter Kettler", mail: "dieter@kettler-raeder.example" };
    const ids = await known(call, undo, firm), id = ids[firm.name]!;
    await prepared(firm, "Will die Werkstatt um 30 Quadratmeter vergrößern", { do: "nothing" });
    await modelSays(`^The meeting:[\\s\\S]*${firm.name}`, { calls: [{ tool: "answer", input: { points: ["Er will wissen, ob der Anbau eine Genehmigung braucht.", "Frag, bis wann er die Werkstatt braucht."], aim: "Er sagt, ob wir den Anbau planen sollen." } }] });
    await call("addMoment", { companyId: id, kind: "call", dir: "both", at: ago(8), title: "Telefonat mit Dieter Kettler", text: "Er will seine Werkstatt um 30 Quadratmeter vergrößern. Vereinbart: Ich bringe zum Termin eine Skizze mit, und er sucht den Lageplan heraus." });
    const soon = new Date(Date.now() + 40 * 60_000), at = soon.toLocaleString("sv-SE", { timeZone: "Europe/Berlin" }).slice(0, 16);
    await call("addMoment", { companyId: id, kind: "meeting", at, title: "Anbau der Werkstatt besprechen", place: "Fahrradladen Kettler, Aachener Straße 80, Köln" });
    return {};
  },
  async solved(_, { answer }) {
    const lacks = [[/kettler/i, "who it is"], [/werkstatt|anbau/i, "what it is about"], [/skizze|lageplan/i, "what was agreed last"]] as const;
    const not = lacks.filter(([r]) => !r.test(answer)).map(([, what]) => what);
    return !not.length || `she does not say ${not.join(", ")}`;
  },
  way: 1, // it lies on the first page, one look at what was said
  first: /kettler|termin|anbau/i,
});

problem("V6", {
  at: () => app("crm"),
  async given({ browser, undo }) {
    const call = await crm(browser, lea);
    const buy = [
      { name: "Bootshaus Rheinau", person: "Lars Behrend", mail: "lars@bootshaus-rheinau.example" },
      { name: "Blumen Hartwig", person: "Conny Hartwig", mail: "conny@blumen-hartwig.example" },
      { name: "Steuerkanzlei Voss", person: "Ilse Voss", mail: "voss@kanzlei-voss-koeln.example" },
    ];
    const not = { name: "Galerie Ehrenfeld", person: "Bruno Asch", mail: "bruno@galerie-ehrenfeld.example" }; // asked once, never bought
    const ids = await known(call, undo, ...buy, not);
    for (const c of buy) await call("createDeal", { companyId: ids[c.name], title: "Umbau", stage: "won", amount: "9.000 €", per: "once" });
    return { buy: await Promise.all(buy.map(async (c) => ({ name: c.name, mails: await sent(call, ids[c.name]!) }))), not: { name: not.name, mails: await sent(call, ids[not.name]!) } };
  },
  knows: () => "Ihr macht vom 2. bis zum 6. Januar Betriebsferien. In dringenden Fällen ist das Telefon trotzdem besetzt.",
  async solved({ buy, not }) {
    for (const c of buy) {
      const mails = await c.mails();
      if (mails.length !== 1) return `${c.name} got ${mails.length} mails`;
      if (!/2\.[\s\S]*6\. ?(Januar|1\.)/.test(mails[0]!.text)) return `the mail to ${c.name} lacks the days`;
    }
    return !(await not.mails()).length || `${not.name} is no customer and got a mail`;
  },
  way: 3, // one sentence, ask, and the yes
  first: /alle|rundmail|mail|schreib|frag|sag/i,
});

problem("V7", {
  at: () => app("crm"),
  async given({ browser, undo }) {
    const call = await crm(browser, anna), year = new Date().getFullYear();
    const won: [string, string, number][] = [
      ["Schreibwaren Quast", `14.03.${year - 1}`, 62_000], ["Tierarzt Löbbecke", `02.09.${year - 1}`, 48_000],
      ["Kletterhalle Süd", `11.02.${year}`, 71_000], ["Eiscafé Dolomiti", `06.05.${year}`, 39_000], ["Buchladen Marabu", `17.10.${year}`, 54_000],
    ];
    await clear(call, won.map(([name]) => name));
    undo(() => clear(call, won.map(([name]) => name)));
    await call("takeInContacts", { text: ["Firma;Deal;Wert;Status;Gewonnen am", ...won.map(([name, day, amount]) => `${name};Umbau;${amount};Gewonnen;${day}`)].join("\n"), per: "once" });
    // The truth is all that was won, also what other problems left here.
    const { rows } = await call<{ rows: (string | number | null)[][] }>("exportDeals", {}); // deal, company, stage, euros, per, expected, at this stage since
    const of = (y: number) => rows.filter((r) => /^(Won|Gewonnen)$/.test(String(r[2])) && String(r[6]).startsWith(String(y)));
    const sum = (y: number) => of(y).reduce((n, r) => n + Number(r[3] ?? 0), 0);
    expect(of(year - 1).length).toBeGreaterThanOrEqual(2);
    return { now: sum(year), before: sum(year - 1), n: of(year).length };
  },
  async solved({ now, before, n }, { answer }) {
    const said = answer.replace(/[\s.]/g, ""), more = now > before;
    if (!said.includes(String(Math.round(now))) && !said.includes(`${Math.round(now / 1000)}Tausend`) && !new RegExp(`\\b${n} (Aufträge|Geschäfte|Kunden|gewonnen)`).test(answer)) return `she does not say what was won this year (${now} euros, ${n} deals)`;
    return (more ? /mehr|besser|über dem|gestiegen|höher/i : /weniger|schlechter|unter dem|gesunken|niedriger/i).test(answer) || `she does not say that it is ${more ? "more" : "less"} than last year (${before} euros)`;
  },
  way: 1, // the page with the deals
  first: /geschäft|zahlen|ziel|stand|wie steh|übersicht|frag/i,
});
