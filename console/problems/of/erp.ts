// The problems of the ERP (docs/problems.md, R). Jonas keeps the books.
import type { Page } from "@playwright/test";
import { anna, app, expect, has, jonas, mailsTo, open, removeApp, within, type Mail } from "../../stories/people.ts";
import { anew } from "../given.ts";
import { problem, type Given } from "../problem.ts";

type Paper = { id: number; kind: string; state: string; name: string; number?: string; net: number; gross: number; paid: number; due?: string; sentAt?: string };
type Party = { name: string; email: string; street: string; zip: string; city: string };
const weber: Party = { name: "Weber Immobilien GmbH", email: "buero@weber-immobilien.example", street: "Lindenallee 12", zip: "50668", city: "Köln" };
const cafe: Party = { name: "Café Morgenrot", email: "hallo@cafe-morgenrot.example", street: "Severinstraße 40", zip: "50678", city: "Köln" };
const praxis: Party = { name: "Praxis Dr. Winter", email: "praxis@dr-winter.example", street: "Venloer Straße 210", zip: "50823", city: "Köln" };
const hotel = { name: "Hotel Lange", email: "buchhaltung@hotel-lange.example" };
const adviser = { name: "Carla Neumann Steuerberatung", email: "carla@neumann-steuer.example" };
const iban = "DE02120300000000202051";

/** A day so many days from now, in the company's calendar. */
const day = (from = 0) => new Date(Date.now() + from * 86_400_000).toLocaleDateString("sv-SE", { timeZone: "Europe/Berlin" });
/** A number no paper had before, however often this runs. */
const number = (kind: string) => `${kind}-${String(Date.now()).slice(-7)}`;
/** Whether somebody names a sum, however they write it: 1.190 €, 1190,00, 1190 Euro. */
const names = (said: string, sum: number) => said.replace(/(\d)[. ](?=\d{3}(?!\d))/g, "$1").replace(/[,.]00(?!\d)|,-+/g, "").includes(String(sum).replace(".", ","));

/** Jonas in the books, which know who the company is. */
async function books({ browser, undo }: Given) {
  await has(browser, "erp");
  const page = await open(browser, jonas);
  const erp = <T = Record<string, unknown>>(operation: string, input: unknown = {}) => within<T>(page, "erp", operation, input);
  await erp("updateCompany", { change: { seller: { street: "Werkstraße 3", zip: "50667", city: "Köln", taxNumber: "214/5678/0123", vatId: "DE136695976", iban } } });
  const papers = async (of: Record<string, unknown> = {}) => (await erp<{ papers: Paper[] }>("listDocuments", of)).papers;
  /** An invoice that went to a customer, for work by the hour on that day. One of long ago is paid. */
  const bill = async (customer: Party, qty: number, on = 0) => {
    const { id } = await erp<{ id: number }>("createDocument", { customer, date: day(on), from: day(on), lines: [{ title: "Maurerarbeiten", qty, unit: "hour", price: 78 }] });
    const sent = await erp<Paper>("sendDocument", { id });
    if (on < 0) await erp("recordPayment", { ref: `document/${id}` });
    return sent;
  };
  /** Nothing of this customer is left open or half done: the next run begins as this one did. */
  const tidy = async (customer: Party) => {
    for (const { id, state } of await papers({ text: customer.name })) {
      if (state === "draft") await erp("deleteDraft", { id });
      else if (state === "open") await erp("recordPayment", { ref: `document/${id}` });
      else if (state === "sent") await erp("answerQuote", { id, yes: false });
    }
  };
  // After three times the same yes the books offer to do it alone. Three runs are not three times.
  undo(async () => {
    const { proposals } = await erp<{ proposals: { id: number; kind: string }[] }>("listProposals");
    for (const p of proposals) if (p.kind === "alone") await erp("declineProposal", { id: p.id });
  });
  return { page, erp, papers, bill, tidy };
}
type Books = Awaited<ReturnType<typeof books>>;

type Move = { day: string; sum: number; name: string; text: string };
/** Hands in what the bank has for the company, up to yesterday (MT940), and waits until it is in the books. */
async function statement(page: Page, erp: Books["erp"], balance: number, moves: Move[] = []) {
  const at = (d: string) => d.slice(2).replaceAll("-", ""), side = (n: number) => (n < 0 ? "D" : "C"), sum = (n: number) => Math.abs(n).toFixed(2).replace(".", ",");
  const sorted = [...moves].sort((a, b) => a.day.localeCompare(b.day)), start = balance - moves.reduce((s, m) => s + m.sum, 0);
  const text = [
    ":20:AUSZUG", `:25:${iban.slice(4, 12)}/${iban.slice(12)}`, ":28C:1/1", `:60F:${side(start)}${at(sorted[0]?.day ?? day(-1))}EUR${sum(start)}`,
    ...sorted.flatMap((m) => [`:61:${at(m.day)}${side(m.sum)}${sum(m.sum)}NTRFNONREF`, `:86:${m.sum < 0 ? "177?00UEBERWEISUNG" : "166?00GUTSCHRIFT"}?20${m.text}?32${m.name}`]),
    `:62F:${side(balance)}${at(day(-1))}EUR${sum(balance)}`, "-",
  ].join("\r\n");
  const file = await page.request.post(`${app("erp")}/api/files`, { multipart: { file: { name: "Kontoauszug.sta", mimeType: "text/plain", buffer: Buffer.from(text) } } });
  expect(file.ok(), await file.text()).toBe(true);
  await erp("takeIn", { files: [(await file.json()).id] });
  await expect.poll(async () => (await erp<{ accounts: { iban?: string; balance: number }[] }>("listEntries")).accounts.find((a) => a.iban === iban)?.balance).toBe(balance);
}

/** An invoice from before these books, still to be paid. After the run it is paid, so that the next one begins without it. */
async function owed({ erp, papers }: Books, { undo }: Given, who: { name: string; email: string }, gross: number, due: number) {
  const no = number("RE");
  await erp("bringInvoices", { invoices: [{ number: no, customer: who.name, email: who.email, day: day(due - 14), due: day(due), gross }] });
  const now = async () => (await papers({ text: no })).find((p) => p.number === no)!;
  undo(async () => {
    const { id, state } = await now();
    if (state === "open") await erp("recordPayment", { ref: `document/${id}` });
  });
  return { no, now };
}
/** Waits until the books have looked whom to remind, which they do a moment after something came in. */
const noticed = (erp: Books["erp"], who: string) =>
  expect.poll(async () => JSON.stringify((await erp<{ proposals: unknown[] }>("listProposals")).proposals), { timeout: 60_000 }).toContain(who);
const mailed = (who: { email: string }): Promise<Mail[]> => mailsTo({ mail: who.email });

problem("R1", {
  at: () => app("erp"),
  async given(hands) {
    // An invoice over the same hours from an earlier run would give it away.
    await anew(hands.browser, "erp");
    const { papers, bill, tidy } = await books(hands), of = { kind: "invoice", text: "Weber" };
    // Weber is no stranger: they had something done before, by the hour, and not this week.
    await bill(weber, 6, -35);
    hands.undo(() => tidy(weber));
    return { papers: () => papers(of), had: (await papers(of)).map((p) => p.id), mails: (await mailed(weber)).length };
  },
  knows: () => "Weber Immobilien ist ein alter Kunde. Es waren zwölf Stunden Maurerarbeiten diese Woche, zum gleichen Stundensatz wie beim letzten Mal. Den weißt du nicht auswendig, es müssten 78 Euro sein. Weber soll sie heute noch bekommen.",
  async solved({ papers, had, mails }) {
    const fresh = (await papers()).filter((p) => !had.includes(p.id));
    if (fresh.length !== 1) return `${fresh.length} new invoices to Weber`;
    if (fresh[0]!.state === "draft") return "the invoice is only a draft";
    if (fresh[0]!.net !== 12 * 78) return `the invoice is over ${fresh[0]!.net}, not ${12 * 78}`;
    const got = (await mailed(weber)).length - mails;
    return got === 1 || `Weber got ${got} mails`;
  },
  way: 3, // one sentence, ask, yes
  first: /rechnung|schreib|sag|frag|neu/i,
});

problem("R2", {
  at: () => app("erp"),
  async given(hands) {
    const b = await books(hands);
    // Three owed something: one has paid, one is late, one still has time.
    const paid = await owed(b, hands, { name: "Autohaus Becker", email: "rechnung@autohaus-becker.example" }, 833, -12);
    await statement(b.page, b.erp, 9433, [{ day: day(-6), sum: 833, name: "Autohaus Becker", text: paid.no }]);
    await expect.poll(async () => (await paid.now()).state).toBe("paid");
    await owed(b, hands, { name: "Schreinerei Lindner", email: "buero@schreinerei-lindner.example" }, 1190, -20);
    await owed(b, hands, { name: "Blumen Falk", email: "falk@blumen-falk.example" }, 476, 9);
    await noticed(b.erp, "Lindner");
    return b;
  },
  async solved({ papers }, { answer }) {
    // Whoever is late in the books, also from elsewhere.
    const late = (await papers()).filter((p) => p.kind === "invoice" && p.state === "open" && p.due! < day()), all = late.reduce((s, p) => s + p.gross - p.paid, 0);
    if (!late.some((p) => p.name.includes("Lindner"))) return "nobody is late in the books any more";
    const words = (p: Paper) => p.name.split(/\s+/).filter((w) => w.length > 3 && !/^(gmbh|hotel|café|praxis|schreinerei)$/i.test(w));
    for (const p of late) {
      if (!words(p).some((w) => answer.includes(w))) return `Jonas does not say that ${p.name} has not paid`;
      if (!names(answer, p.gross - p.paid) && !names(answer, all)) return `Jonas does not say how much ${p.name} owes`;
    }
    return !/Becker[^.,;]*(nicht|offen|schuld|fehlt)/i.test(answer) || "Jonas believes Becker has not paid, who has";
  },
  way: 1, // Rechnungen
  first: /rechnung|kunden|bezahl|offen|fällig|geld|erinner|frag|\/income/i,
});

problem("R3", {
  at: () => app("erp"),
  async given(hands) {
    const b = await books(hands), mails = (await mailed(hotel)).length;
    // The account is known up to yesterday, and their money is not on it.
    await statement(b.page, b.erp, 5100);
    const { no } = await owed(b, hands, hotel, 1190, -38);
    await noticed(b.erp, no);
    return { no, mails };
  },
  async solved({ no, mails }) {
    const got = (await mailed(hotel)).slice(mails);
    if (!got.some((m) => `${m.subject} ${m.text}`.includes(no))) return `Hotel Lange heard nothing of ${no}`;
    return got.length === 1 || `Hotel Lange got ${got.length} mails`;
  },
  way: 1, // yes
  first: /Lange|erinner|senden|schick/i,
});

problem("R4", {
  at: () => app("erp"),
  async given(hands) {
    let { page, erp } = await books(hands);
    const year = Number(day().slice(0, 4)) - (day().slice(5, 7) < "12" ? 1 : 0), month = `${year}-11`, on = (d: number) => `${month}-${String(d).padStart(2, "0")}`;
    type Month = { month: string; missing: number; fresh: number; bills: number; handedAt?: string };
    const now = async () => (await erp<{ months: Month[] }>("listMonths")).months.find((m) => m.month === month);
    // What the adviser has, she has. Books in which November is still to come are new ones.
    if ((await now())?.handedAt) {
      await removeApp(await open(hands.browser, anna), "erp");
      ({ page, erp } = await books(hands));
    }
    await erp("updateCompany", { change: { advisor: adviser } });
    // Bills of November, each paid from the account.
    const bills = [["Holzhandel Krüger", 5, 640, "goods"], ["Stadtwerke Köln", 12, 182.4, "energy"], ["Werkzeug Maier", 19, 297.5, "goods"]] as const, no = number("N");
    for (const [i, [name, d, gross, category]] of bills.entries()) await erp("createExpense", { supplier: { name }, number: `${no}-${i}`, date: on(d), gross, tax: "19", category });
    await statement(page, erp, 7300, bills.map(([name, d, gross], i) => ({ day: on(d + 6), sum: -gross, name, text: `${no}-${i}` })));
    const ready = async () => (await erp<{ entries: { text?: string; state: string }[] }>("listEntries", { text: no })).entries.filter((e) => e.state === "done").length;
    await expect.poll(ready).toBe(bills.length);
    return { now };
  },
  knows: () => `Die Steuerberaterin ist Carla Neumann. Ihre Adresse ist ${adviser.email}. Sie braucht alles vom November, was ihr an Rechnungen und Belegen habt.`,
  async solved({ now }) {
    const m = await now();
    if (!m?.handedAt) return "November was not handed over";
    return m.fresh === 0 || `${m.fresh} papers of November are not with her`;
  },
  way: 3, // Steuer, November, Schicken
  first: /steuer|monat|november|abschluss|berat|unterlagen|frag|\/months/i,
});

problem("R5", {
  at: () => app("erp"),
  async given(hands) {
    const { erp, papers, bill, tidy } = await books(hands), of = { kind: "quote", text: "Weber" };
    if (!(await papers({ kind: "invoice", text: "Weber" })).length) await bill(weber, 6, -35);
    hands.undo(() => tidy(weber));
    return { erp, papers: () => papers(of), had: (await papers(of)).map((p) => p.id), mails: (await mailed(weber)).length };
  },
  knows: () => "Weber Immobilien ist ein alter Kunde. Drei Türen sollen abgeschliffen und neu lackiert werden. Du nimmst dafür 240 Euro je Tür, ohne Mehrwertsteuer.",
  async solved({ erp, papers, had, mails }) {
    const fresh = (await papers()).filter((p) => !had.includes(p.id));
    if (fresh.length !== 1) return `${fresh.length} new quotes to Weber`;
    if (fresh[0]!.state === "draft") return "the quote is only a draft";
    const { lines } = (await erp<{ doc: { lines: { title: string; text?: string }[] } }>("getDocument", { id: fresh[0]!.id })).doc;
    if (!lines.some((l) => /tür/i.test(`${l.title} ${l.text}`))) return "the quote does not say it is about doors";
    if (fresh[0]!.net !== 3 * 240) return `the quote is over ${fresh[0]!.net}, not ${3 * 240}`;
    const got = (await mailed(weber)).length - mails;
    return got === 1 || `Weber got ${got} mails`;
  },
  way: 3, // one sentence, ask, yes
  first: /angebot|schreib|sag|frag|neu/i,
});

problem("R6", {
  at: () => app("erp"),
  async given(hands) {
    const { page, erp } = await books(hands), last = day().slice(0, 7), no = number("M");
    await statement(page, erp, 3100);
    // As late as it can be and still this month.
    const due = [3, 2, 1, 0].map(day).find((d) => d.startsWith(last))!;
    for (const [i, [name, gross]] of ([["Holzhandel Krüger", 2900], ["Werkzeug Maier", 1600]] as const).entries()) {
      const { id } = await erp<{ id: number }>("createExpense", { supplier: { name }, number: `${no}-${i}`, date: day(-10), due, gross, tax: "19", category: "goods", iban: "DE89370400440532013000" });
      hands.undo(() => erp("discardExpense", { id }));
      await erp("acceptExpense", { id });
    }
    const { points } = (await erp<{ outlook: { points: { day: string; sum: number }[] } }>("getToday")).outlook;
    const least = Math.min(...points.filter((p) => p.day.startsWith(last)).map((p) => p.sum));
    expect(least, "the money lasts, so this is no problem").toBeLessThan(0);
    return { missing: -least };
  },
  async solved({ missing }, { answer }) {
    if (!/\b(nein|nicht|knapp|zu wenig|minus|fehl\w*)/i.test(answer)) return "Jonas does not say that it is not enough";
    return [missing, -missing, 4500, 2900, 1600].some((n) => names(answer, n)) || "Jonas does not say what is about to go, or how much is missing";
  },
  way: 1, // the first page says it; one press for what is behind it
  first: /konto|geld|knapp|fehl|zahl|frag|\/account/i,
});

problem("R7", {
  at: () => app("erp"),
  async given(hands) {
    const { page, erp, papers, tidy } = await books(hands), name = `Umbau Empfang ${number("P")}`;
    await statement(page, erp, 6400);
    type View = { project: { id: number }; worked: { id: number; document?: number }[] };
    const { project } = await erp<View>("saveProject", { change: { name, customer: praxis, billing: "hours", rate: 78 } });
    // Last month, and nobody thought of it since.
    for (const [ago, minutes, note] of [[36, 480, "Alte Theke abgebaut"], [35, 360, "Neue Theke gemauert"]] as const) await erp("bookTime", { project: project.id, day: day(-ago), minutes, note });
    const worked = async () => (await erp<View>("getProject", { id: project.id })).worked;
    hands.undo(async () => {
      await tidy(praxis);
      for (const w of await worked()) if (!w.document) await erp("deleteTime", { id: w.id });
      await erp("saveProject", { id: project.id, change: { state: "done" } });
    });
    return { papers, worked };
  },
  async solved({ papers, worked }) {
    const on = new Set((await worked()).map((w) => w.document));
    if (on.has(undefined)) return "hours are still not on an invoice";
    if (on.size !== 1) return `the hours stand on ${on.size} invoices`;
    const p = (await papers({ kind: "invoice", text: praxis.name })).find((p) => on.has(p.id));
    if (p?.net !== 14 * 78) return `the invoice is over ${p?.net}, not ${14 * 78}`;
    return p.state !== "draft" || "the invoice is only a draft";
  },
  way: 3, // one sentence, ask, yes
  first: /stunden|projekt|abrechn|umbau|praxis|\/projects/i,
});

problem("R8", {
  at: () => app("erp"),
  async given(hands) {
    const { papers, bill, tidy } = await books(hands), before = (await papers({ text: cafe.name })).map((p) => p.id);
    const { id } = await bill(cafe, 10), mails = await mailed(cafe);
    hands.undo(() => tidy(cafe));
    return { id, mails: mails.length, fresh: async () => (await papers({ text: cafe.name })).filter((p) => !before.includes(p.id)) };
  },
  knows: () => "Es geht um das Café Morgenrot. In der Rechnung von heute stehen zehn Stunden Maurerarbeiten, es waren aber nur acht. Der Preis je Stunde stimmt.",
  async solved({ id, mails, fresh }) {
    const all = await fresh(), wrong = all.find((p) => p.id === id)!, right = all.filter((p) => p.kind === "invoice" && p.id !== id);
    if (wrong.state !== "cancelled") return "the wrong invoice still counts";
    if (right.length !== 1) return `${right.length} new invoices to the café`;
    if (right[0]!.state === "draft") return "the right invoice is only a draft";
    if (right[0]!.net !== 8 * 78) return `the new invoice is over ${right[0]!.net}, not ${8 * 78}`;
    for (const p of all) if (p.id !== id && !p.sentAt) return `the café does not have ${p.kind === "invoice" ? "the right invoice" : "the cancellation"}`;
    return (await mailed(cafe)).length > mails || "the café got no mail";
  },
  way: 4, // one sentence, ask, a yes to cancel and one to send
  first: /morgenrot|rechnung|storn|korrig|falsch|frag|\/income/i,
});
