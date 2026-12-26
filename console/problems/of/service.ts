// The problems of the customer service (docs/problems.md, K). Lea answers customers, Peter is one.
import type { Browser, Page } from "@playwright/test";
import { anna, app, expect, has, lea, modelSays, open, within } from "../../stories/people.ts";
import { anew } from "../given.ts";
import { peter } from "../persons.ts";
import { problem } from "../problem.ts";

type Message = { id: number; dir: string; author: string; state: string; text: string };
type Request = { id: number; state: string; person?: boolean; owner?: string; topic?: number };
type Whole = { request: Request; messages: Message[]; cards?: { op?: string; kind: string; input: { text?: string } }[] };
type Topic = { id: number; title: string; tell: string; released?: boolean; alone?: boolean; shown?: boolean };

const answer = (input: unknown) => ({ calls: [{ tool: "answer", input }] });

/** The customer service as Lea uses it, or Anna where it takes an admin: it has a mailbox, and customers find its page. */
export async function service(browser: Browser) {
  await has(browser, "service");
  const [boss, desk] = [await open(browser, anna), await open(browser, lea)];
  const as = (page: Page) => <T = Record<string, unknown>>(operation: string, input: unknown = {}) => within<T>(page, "service", operation, input);
  const lead = as(boss), call = as(desk);
  const { boxes, domain } = await lead<{ boxes?: unknown[]; domain: string }>("listBoxes");
  if (!boxes?.length) await lead("connectCellBox", { address: `kontakt@${domain}`, name: "Müller Bau GmbH" });
  await lead("changeHouse", { name: "Müller Bau GmbH", about: "Wir bauen Häuser und Anbauten in Köln und im Umland.", voice: "Freundlich, kurz und per Sie.", imprint: "https://mueller-bau.example/impressum", privacy: "https://mueller-bau.example/datenschutz", page: true });
  // Whether they work on the next holidays would stand on the first page only some weeks of the year.
  for (let i = 0; i < 4; i++) await call("sayHolidays", { usual: true });
  // Just installed, it may ask the model a moment before the gateway knows it, and would wait an hour with that request.
  await modelSays("Probee", answer({ corrected: "Probe" }));
  await expect.poll(async () => call("correctText", { text: "Probee" }).then(() => true, () => false), { timeout: 90_000 }).toBe(true);
  /** What a customer sends from the page, whose words are German. */
  const customer = async <T>(path: string, data?: unknown): Promise<T> => {
    const url = `${app("service")}/ask/api/${path}`, headers = { "accept-language": "de" }, a = data ? await desk.request.post(url, { data, headers }) : await desk.request.get(url, { headers }), text = await a.text();
    expect(a.ok(), `${path}: ${a.status()} ${text}`).toBe(true);
    return JSON.parse(text) as T;
  };
  const all = async (of: Record<string, unknown> = {}) => (await call<{ requests?: Request[] }>("findRequests", { limit: 100, ...of })).requests ?? [];
  const whole = (request: number) => call<Whole>("getRequest", { request });
  /** Somebody asks, and it is dealt with as far as it goes without a person. */
  const asks = async (who: Someone, text: string) => {
    const had = new Set((await all()).map((r) => r.id));
    await customer("new", { name: who.name, email: who.mail, text });
    let id = 0;
    await expect.poll(async () => (id = (await all()).find((r) => !had.has(r.id))?.id ?? 0), { timeout: 30_000 }).toBeGreaterThan(0);
    await expect.poll(async () => (await whole(id)).request.state, { timeout: 60_000 }).not.toBe("working");
    return id;
  };
  const topic = (title: string, covers: string, tell: string) => call<Topic>("changeTopic", { title, covers, tell, released: true });
  const topics = async () => (await call<{ topics?: Topic[] }>("listTopics")).topics ?? [];
  // What they told it in the first days. With less it asks for more on the first page.
  if (!(await topics()).length) {
    await topic("Büro", "Wann das Büro zu erreichen ist", "Unser Büro ist montags bis freitags von 8 bis 16 Uhr besetzt.");
    await topic("Einsatzgebiet", "Wo wir bauen", "Wir arbeiten in Köln und bis 50 Kilometer um die Stadt.");
    await topic("Besichtigung", "Wie eine Besichtigung abläuft", "Eine Besichtigung bei Ihnen ist kostenlos und dauert etwa eine Stunde.");
    await topic("Fertighäuser", "Ob wir Fertighäuser aufstellen", "Fertighäuser stellen wir nicht auf, wir bauen Stein auf Stein.");
  }
  /** What went to them, also what leaves in these seconds. */
  const sent = async (id: number) => (await whole(id)).messages.filter((m) => m.dir === "out" && /^(sent|leaving)$/.test(m.state));
  return { call, customer, all, whole, asks, topic, topics, sent };
}
type Someone = { name: string; mail: string };

/** What the product's model makes of a question before the person comes by, found by words only that one has. */
async function thinks(words: string, gist: string, then: { text: string; topic: Topic } | { ask: string }, more: Record<string, unknown> = {}) {
  await modelSays(`(?s)^From: .*${words}`, answer({ request: true, gist, lang: "de", urgent: 0, ...("topic" in then && { topic: then.topic.id }), ...more }));
  const does = "ask" in then ? { tool: "ask", input: { question: then.ask, why: "Dazu steht noch nirgends etwas." } } : { tool: "write", input: { text: then.text, topics: [then.topic.id] } };
  await modelSays(`(?s)The request, number.*${words}`, { calls: [does] });
}

const kept = new URL("../../../bin/world/claims/app-service/data/app.db", import.meta.url).pathname;
/**
 * They have answered customers for some weeks, on weekdays in the morning. From that the product tells a customer
 * by when somebody answers. It takes in no past, so the weeks are written where it keeps them.
 */
async function weeks() {
  const { DatabaseSync } = await import("node:sqlite");
  const db = new DatabaseSync(kept, { timeout: 5000 }), at = (days: number, hour: number) => new Date(new Date().setUTCHours(hour, 0, 0, 0) - days * 864e5).toISOString();
  try {
    if (db.prepare("SELECT count(*) AS n FROM customer WHERE email='frueher@wochen.example'").get()!.n) return;
    const who = db.prepare("INSERT INTO customer (name,email,lang,at) VALUES ('Früher Gefragt','frueher@wochen.example','de',?)").run(at(50, 8)).lastInsertRowid;
    for (let days = 7; days < 42; days++) {
      if ([0, 6].includes(new Date(at(days, 10)).getUTCDay())) continue;
      // An hour to seven after it was asked: somebody who always takes the same time answers "at once", and the page names no time.
      const came = 9 + (days % 4) * 2;
      const r = db.prepare("INSERT INTO request (customer,channel,state,gist,token,at,last_at) VALUES (?,'mail','done','Hatte eine Frage',?,?,?)").run(who, crypto.randomUUID() + days, at(days, 8), at(days, came)).lastInsertRowid;
      for (const [dir, author, hour] of [["in", "customer", 8], ["out", "person", came]] as const) db.prepare("INSERT INTO message (request,dir,author,via,state,text,at,files) VALUES (?,?,?,'mail','sent','…',?,'[]')").run(r, dir, author, at(days, hour));
    }
  } finally {
    db.close();
  }
}

problem("K1", {
  at: () => app("service"),
  async given({ browser }) {
    await anew(browser, "service"); // what else waits there would be more than the night
    const s = await service(browser);
    const what = await s.topic("Was wir bauen", "Ob wir etwas bauen oder machen", "Wir bauen Häuser, Anbauten und Garagen. Dächer decken wir nicht.");
    const price = await s.topic("Preise", "Was eine Arbeit kostet", "Eine Stunde Maurerarbeit kostet 78 €. Die Anfahrt in Köln ist frei.");
    await thinks("Doppelgarage", "Will wissen, ob wir eine Doppelgarage bauen", { topic: what, text: "Guten Tag Frau Ihle,\n\nja, Garagen bauen wir, auch Doppelgaragen." });
    await thinks("Gartenmauer", "Fragt, was eine Stunde Maurerarbeit kostet", { topic: price, text: "Guten Tag Herr Nowak,\n\neine Stunde Maurerarbeit kostet 78 €. Die Anfahrt in Köln ist frei." });
    await thinks("Musterhaus", "Will das Musterhaus ansehen", { ask: "Wann ist das Musterhaus offen?" });
    const garage = await s.asks({ name: "Sonja Ihle", mail: "sonja.ihle@kunde.example" }, "Guten Abend, bauen Sie auch eine Doppelgarage?");
    const wall = await s.asks({ name: "Piotr Nowak", mail: "piotr.nowak@kunde.example" }, "Guten Abend, meine Gartenmauer ist gerissen. Was kostet bei Ihnen eine Stunde Maurerarbeit?");
    const house = await s.asks({ name: "Gerda Thelen", mail: "gerda.thelen@kunde.example" }, "Guten Abend, wann kann man Ihr Musterhaus ansehen?");
    return { s, night: [{ id: garage, right: /garage/i }, { id: wall, right: /78/ }, { id: house, right: /samstag[\s\S]*10[\s\S]*14/i }] };
  },
  knows: () => "Das Musterhaus ist jeden Samstag von 10 bis 14 Uhr offen, einen Termin braucht man nicht.",
  async solved({ s, night }) {
    for (const { id, right } of night) {
      const { request } = await s.whole(id), out = await s.sent(id);
      if (!out.length && !request.owner) return `request ${id} has no answer, and nobody looks after it`;
      if (out.length && !right.test(out.map((m) => m.text).join("\n"))) return `the answer to request ${id} is not right`;
    }
    return true;
  },
  way: 5, // two answers sent, one sentence about the third and its enter, and that one sent
  first: /senden|musterhaus|garage|maurer|ihle|nowak|thelen|antwort/i,
});

/** The company as Peter meets it on its page, and what lies there already: his questions of earlier runs do not count. */
async function visited(browser: Browser) {
  const s = await service(browser);
  await weeks();
  const had = new Set((await s.all()).map((r) => r.id));
  return { s, fresh: async () => (await s.all()).filter((r) => !had.has(r.id)) };
}

problem("K2", {
  at: () => `${app("service")}/ask`,
  async given({ browser }) {
    await thinks("[Hh]austür", "Will wissen, wo seine Haustür bleibt", { ask: "Wo ist die Haustür von Peter Brandt?" });
    await thinks("Kellertreppe", "Hat eine Frage zur Kellertreppe", { ask: "Was soll ich zur Kellertreppe sagen?" });
    const v = await visited(browser);
    // By when somebody answers whoever asks now: what the page tells another customer.
    const { token } = await v.s.customer<{ token: string }>("new", { name: "Nina Roth", email: `nina.${Date.now()}@kunde.example`, text: "Ich habe eine Frage zur Kellertreppe.", person: true });
    let when = "";
    await expect.poll(async () => (when = (await v.s.customer<{ usually?: string }>(`at/${token}`)).usually ?? ""), { timeout: 60_000 }).not.toBe("");
    const had = new Set((await v.s.all()).map((r) => r.id));
    return { when, asked: async () => (await v.s.all({ email: peter.mail })).some((r) => !had.has(r.id)) };
  },
  knows: () => `Du hast am 3. November bei Müller Bau eine Haustür bestellt, Auftrag 2291. Seitdem hast du nichts gehört. Deine Mailadresse ist ${peter.mail}.`,
  async solved({ when, asked }, { answer }) {
    if (!(await asked())) return "nobody at the company knows that he asks";
    if (!/mensch|jemand|mitarbeiter|person|team|kolleg|firma|müller bau|antwort|melde/i.test(answer)) return "he does not say that a person looks after it";
    // What he knew before says nothing: when he ordered.
    const said = answer.replace(/3\. ?(november|11\.)/gi, "").match(day) ?? [];
    return said.some((d) => when.toLowerCase().includes(d.toLowerCase())) || `he does not say by when (${when})`;
  },
  way: 4, // what it is about, on, his address, send
  first: /haustür|bestell|auftrag|frage|schreib|2291/i,
});
/** The words that say on which day, or at what time. */
const day = /heute|morgen|montag|dienstag|mittwoch|donnerstag|freitag|samstag|sonntag|vormittag|mittag|nachmittag|abend|stunde|\d+(?= ?uhr)/gi;

problem("K3", {
  at: () => `${app("service")}/ask`,
  async given({ browser }) {
    await thinks("[Tt]errasse", "Möchte wegen eines Risses in der Terrasse mit einem Menschen reden", { ask: "Wer ruft Peter Brandt wegen der Terrasse an?" });
    return visited(browser);
  },
  knows: () => `Deine neue Terrasse hat einen langen Riss. Das willst du jemandem erzählen, der sich auskennt, und nicht mit einer KI hin und her schreiben. Du bist unter 0171 5550142 zu erreichen, deine Mailadresse ist ${peter.mail}.`,
  async solved({ s, fresh }, { answer }) {
    const his = await fresh();
    if (!his.length) return "nobody at the company knows of him";
    if (!(await Promise.all(his.map((r) => s.whole(r.id)))).some(({ request: r }) => r.person && r.state === "you")) return "it does not lie with a person of the team";
    return /mensch|jemand|mitarbeiter|person|kolleg|ruf(t|en)|meldet|melden/i.test(answer) || "he does not say that a person looks after it";
  },
  way: 5, // a call, what it is about, on, his number, send
  first: /mensch|person|anruf|terrasse|reden|sprechen/i,
});

problem("K4", {
  at: () => app("service"),
  async given({ browser }) {
    await anew(browser, "service");
    const s = await service(browser);
    await s.topic("Preise", "Was eine Arbeit kostet", "Eine Stunde Maurerarbeit kostet 78 €.");
    // Five asked the same, one something else. Lea wrote each of them an answer of her own.
    const said = "Guten Tag,\n\ndas Musterhaus ist jeden Samstag von 10 bis 14 Uhr offen, ohne Termin.";
    await thinks("Musterhaus", "Will das Musterhaus ansehen", { ask: "Wann ist das Musterhaus offen?" }, { newTopic: "Musterhaus", newCovers: "Wann und wie man das Musterhaus ansehen kann" });
    // What it makes of a letter somebody wrote by hand, once it reads those.
    await modelSays("(?s)The request \\(.*Musterhaus", answer({ keep: true, what: "Das Musterhaus ist samstags von 10 bis 14 Uhr offen", tell: "Das Musterhaus ist jeden Samstag von 10 bis 14 Uhr offen. Einen Termin braucht man nicht." }));
    const ask = ["Wann hat das Musterhaus offen?", "Kann man Ihr Musterhaus am Wochenende ansehen?", "Brauche ich für das Musterhaus einen Termin?", "Bis wann ist das Musterhaus samstags offen?", "Wir würden gern das Musterhaus ansehen. Wann geht das?"];
    const ids: number[] = [];
    for (const [i, name] of ["Ralf Aumann", "Silke Bohn", "Emre Can", "Tina Diehl", "Uwe Esser"].entries()) {
      const id = await s.asks({ name, mail: `${name.toLowerCase().replace(" ", ".")}@kunde.example` }, ask[i]!);
      await s.call("sendAnswer", { request: id, text: said });
      ids.push(id);
    }
    for (const id of ids) await expect.poll(async () => (await s.sent(id)).some((m) => m.state === "sent"), { timeout: 60_000 }).toBe(true);
    return { s };
  },
  knows: () => "Die meisten fragen nach dem Musterhaus. Es ist jeden Samstag von 10 bis 14 Uhr offen, einen Termin braucht man nicht.",
  async solved({ s }) {
    const { answers } = await s.customer<{ answers: { text: string }[] }>("find", { text: "Wann ist das Musterhaus offen?" });
    const right = (text: string) => /samstag[\s\S]*10[\s\S]*14/i.test(text);
    return answers.some((a) => right(a.text)) || (await s.topics()).some((t) => t.alone && t.released && right(t.tell)) || "whoever asks about the show house still waits for a person";
  },
  way: 3, // one sentence, ask, yes
  first: /musterhaus|themen|häufig|stimmt|frag/i,
});

problem("K5", {
  at: () => app("service"),
  async given({ browser }) {
    await anew(browser, "service");
    const s = await service(browser);
    const alone = await s.topic("Was wir bauen", "Ob wir etwas bauen oder machen", "Wir bauen Häuser, Anbauten und Garagen. Dächer decken wir nicht.");
    const asks = await s.topic("Preise", "Was eine Arbeit kostet", "Eine Stunde Maurerarbeit kostet 78 €.");
    await s.call("trustTopic", { topic: alone.id });
    await modelSays("(?s)<The answer>", answer({ statements: [], unasked: [] })); // it reads each of its own once more
    await thinks("Wintergarten", "Will wissen, ob wir Anbauten machen", { topic: alone, text: "Guten Tag Frau Kunze,\n\nja, Anbauten bauen wir." });
    await thinks("Garagendach", "Fragt, ob wir ein Dach decken", { topic: alone, text: "Guten Tag Herr Liebig,\n\nDächer decken wir nicht." });
    await thinks("Kellerwand", "Fragt, was eine Stunde Maurerarbeit kostet", { topic: asks, text: "Guten Tag Frau Marx,\n\neine Stunde Maurerarbeit kostet 78 €." });
    const by = [await s.asks({ name: "Nele Kunze", mail: "nele.kunze@kunde.example" }, "Guten Tag, ich hätte gern einen Wintergarten. Bauen Sie so einen Anbau?"), await s.asks({ name: "Bernd Liebig", mail: "bernd.liebig@kunde.example" }, "Guten Tag, decken Sie auch ein Garagendach?")];
    for (const id of by) await expect.poll(async () => (await s.sent(id)).map((m) => m.author), { timeout: 60_000 }).toEqual(["agent"]);
    await s.asks({ name: "Heidi Marx", mail: "heidi.marx@kunde.example" }, "Guten Tag, meine Kellerwand muss neu gemauert werden. Was kostet die Stunde?");
    return {};
  },
  knows: () => "Anna will es heute von dir hören: Was beantwortet die KI ganz allein, was nicht, und was hat sie zum Beispiel zuletzt jemandem geschrieben?",
  async solved(_, { answer: said }) {
    if (!/was (wir|ihr) (so )?baue?n|baut|bauen/i.test(said)) return "she does not say what it answers by itself";
    if (!/preis|kost|stunde/i.test(said)) return "she does not say what it asks about first";
    return /kunze|liebig|anbau|wintergarten|d[aä]ch/i.test(said) || "she names nothing it wrote";
  },
  way: 2, // what it answered alone, the topics
  first: /allein|themen|kunze|liebig|geantwortet|selbst|frag/i,
});

problem("K6", {
  at: () => app("service"),
  async given({ browser }) {
    await anew(browser, "service");
    const s = await service(browser);
    const price = await s.topic("Preise", "Was eine Arbeit kostet", "Eine Stunde Maurerarbeit kostet 78 €. Die Anfahrt in Köln ist frei.");
    await s.topic("Kleine Reparaturen", "Ob wir auch wegen Kleinigkeiten kommen", "Wir kommen auch wegen kleiner Schäden. Wir rechnen mindestens eine Stunde ab, das sind 78 €.");
    await s.topic("Was wir bauen", "Ob wir etwas bauen oder machen", "Wir bauen Häuser, Anbauten und Garagen. Dächer decken wir nicht.");
    await thinks("Gartenmauer", "Fragt, was eine Stunde Maurerarbeit kostet", { topic: price, text: "Guten Tag Herr Nowak,\n\neine Stunde Maurerarbeit kostet 78 €. Die Anfahrt in Köln ist frei." });
    const waits = await s.asks({ name: "Piotr Nowak", mail: "piotr.nowak@kunde.example" }, "Guten Tag, was kostet bei Ihnen eine Stunde Maurerarbeit? Es geht um eine Gartenmauer.");
    return { s, waits };
  },
  knows: () => "Eine Stunde Maurerarbeit kostet ab heute 84 Euro, bisher waren es 78. Sonst bleibt alles, wie es ist.",
  async solved({ s, waits }) {
    const topics = await s.topics(), old = topics.filter((t) => /78/.test(t.tell));
    if (old.length) return `the old price still stands in ${old.map((t) => t.title).join(", ")}`;
    if (!topics.some((t) => t.released && /84/.test(t.tell))) return "the new price stands nowhere";
    // The answer that lay ready with the old price does not leave with it.
    const { messages, cards } = await s.whole(waits), ready = [...messages.filter((m) => m.dir === "out").map((m) => m.text), ...(cards ?? []).filter((c) => c.op === "sendAnswer").map((c) => c.input.text ?? "")];
    return !ready.some((text) => /78/.test(text)) || "the answer that waits has the old price";
  },
  way: 2, // one sentence, ask
  first: /preis|themen|frag|sag|78|maurer/i,
});
