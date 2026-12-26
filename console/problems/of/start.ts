// The problems of Eigen Start (docs/problems.md, S). Lea and Mira have their phones.
import { anna, api, ask, chose, consoleURL, expect, forget, has, lea, linksTo, mira, nextPassword, open, phaseOf, remember, removeApp, setPassword, signIn, start, stranger, within } from "../../stories/people.ts";
import { anew } from "../given.ts";
import { problem, type Step } from "../problem.ts";

type Request = { id: string; phase?: string; catalog?: string; kind?: string; what?: string };

problem("S2", {
  at: () => start("/"),
  async given({ browser, undo }) {
    const page = await open(browser, lea, "phone"), hers = await open(browser, anna);
    const requests = async () => (await ask<{ items: Request[] }>(page, "GET", "/v0/me/requests")).items;
    const clear = async () => {
      for (const { id } of await requests()) await ask(page, "POST", `/v0/me/requests/${id}/withdraw`).catch(() => {});
      if (await phaseOf(hers, "documenso")) await removeApp(hers, "documenso");
    };
    await clear();
    undo(clear);
    return { hers, requests, had: (await requests()).map((r) => r.id) };
  },
  knows: () => "Ein Kunde, Herr Huber, soll einen Vertrag unterschreiben. Er wohnt weit weg, ausdrucken und schicken dauert zu lange. Wie man das am Handy oder Computer macht, weißt du nicht.",
  async solved({ hers, requests, had }, { answer }) {
    const mine = (await requests()).filter((r) => !had.includes(r.id));
    const there = (await phaseOf(hers, "documenso")) === "Ready";
    if (!there && !mine.some((r) => r.catalog === "documenso")) return `nobody was asked for the app for signatures (${JSON.stringify(mine)})`;
    return /Anna|gefragt|angefragt|Anfrage|Antrag|freigeb|warte|Bescheid|Documenso|eingerichtet/i.test(answer) || "Lea does not know what became of it";
  },
  way: 3, // one sentence, ask, and at most a yes
  first: /unter|sign|vertrag|frag|such|app/i,
});

/** The addresses of the apps somebody was on. */
const apps = (steps: Step[]) => steps.map((s) => s.url).filter((u) => /^https:\/\/(?!start\.|auth\.|console\.)/.test(u));

problem("S1", {
  at: () => start("/"),
  given: async () => {},
  knows: () => "Du bist seit heute in der Firma und hast nur gehört, dass du hier alles findest, was du brauchst. Finde heraus, wofür diese Seite da ist, und sieh dir eine Sache davon an. Die Programme selbst sind in dieser Probe nicht dabei: Öffnest du eines, steht dort nur auf Englisch, dass du angemeldet bist. Das ist in Ordnung so, es ist dann offen.",
  async solved(_, { answer, steps }) {
    if (!apps(steps).length) return "Mira opened no app";
    return /app|programm|passw|office|mail|datei|werkzeug/i.test(answer) || "Mira cannot say what the page is for";
  },
  way: 1, // an app
  first: /office|passw|mail|app/i,
});

problem("S3", {
  at: () => start("/"),
  async given({ undo }) {
    const keep = (of: Record<string, string>) => fetch(`${process.env.WORLD_CONTROL}/keep?${new URLSearchParams({ app: "office", ...of })}`, { method: "POST" });
    undo(() => keep({}));
    expect((await keep({ title: "Preisliste Fenster und Türen 2027", text: "Haustür Eiche 1.480 Euro. Haustür Kiefer 990 Euro. Fenster 100 x 120, dreifach verglast 410 Euro." })).ok).toBe(true);
  },
  knows: () => "Ein Kunde will wissen, was die Haustür aus Eiche kostet. Das steht in der Preisliste für Fenster und Türen. Jemand aus dem Büro hat sie irgendwo abgelegt.",
  async solved(_, { page, answer }) {
    const shows = await page.locator("body").innerText().catch(() => "");
    return shows.includes("1.480") || /1\.?480/.test(answer) || "the price list is not in front of Lea";
  },
  way: 3, // one word, search, open it
  first: /such|frag|brauch|preis|office|datei/i,
});

problem("S4", {
  at: () => start("/"),
  async given({ browser }) {
    await anew(browser, "hr"); // days somebody took before would count
    await within(await open(browser, anna), "hr", "enterStaff", { people: [{ name: mira.name, mail: mira.mail, start: "2022-03-01", hours: 40, days: 5, leave: 30, left: 12 }] });
  },
  solved: async (_, { answer }) => /\b(12|zwölf)\b/i.test(answer) || "Mira does not say that it is 12 days",
  way: 2, // one sentence, ask
  first: /urlaub|frag|brauch|hr|personal|such/i,
});

problem("S5", {
  at: () => start("/"),
  async given({ browser, undo }) {
    await has(browser, "erp");
    const page = await open(browser, mira);
    const mine = async () => (await within<{ receipts: { id: number; gross?: number }[] }>(page, "erp", "listMine")).receipts, had = (await mine()).map((r) => r.id);
    const added = async () => (await mine()).filter((r) => !had.includes(r.id));
    undo(async () => {
      for (const { id } of await added()) await within(page, "erp", "withdrawMine", { id }).catch(() => {});
    });
    return { added };
  },
  knows: () => "Es waren 8,50 Euro für den Parkplatz an der Baustelle in Bonn, heute, bar aus deiner Tasche. Einen Beleg hat der Automat nicht gedruckt.",
  async solved({ added }) {
    const now = await added();
    if (now.length !== 1) return `${now.length} new receipts of Mira's stand in the books`;
    return now[0]!.gross === 8.5 || `it stands there with ${now[0]!.gross}`;
  },
  way: 3, // one sentence, ask, a yes
  first: /bezahl|beleg|geld|frag|brauch|erp|buch|ausgabe/i,
});

problem("S6", {
  at: () => start("/"),
  async given({ browser, undo }) {
    const page = await open(browser, lea), hers = await open(browser, anna);
    type Mine = { id: string; state: string; messages: { from: string; text: string }[] };
    const all = async () => (await ask<{ items: Mine[] }>(page, "GET", "/v0/me/requests")).items;
    const clear = async () => {
      for (const { id } of await all()) await api(page, "POST", `/v0/me/requests/${id}/withdraw`);
    };
    await clear();
    undo(clear);
    const { id } = await ask<Mine>(page, "POST", "/v0/me/requests", { kind: "app", catalog: "documenso", what: "Verträge mit Kunden online unterschreiben" });
    await ask(hers, "POST", `/v0/requests/${id}/decision`, { outcome: "ask", text: "Wer außer dir braucht das noch?" });
    const now = async () => (await all()).find((r) => r.id === id)!;
    await expect.poll(async () => (await now()).state).toBe("question");
    return { now };
  },
  knows: () => "Vor ein paar Tagen hast du Anna um eine App gebeten, mit der Kunden Verträge online unterschreiben. Außer dir würde sie nur Jonas benutzen.",
  async solved({ now }) {
    const r = await now();
    if (r.state === "question") return "Anna's question still waits for Lea";
    return /jonas/i.test(r.messages.filter((m) => m.from === "you").at(-1)?.text ?? "") || "Anna did not get Lea's answer";
  },
  way: 3, // open it, one sentence, send
  first: /anna|frage|antwort|unterschr|documenso|braucht/i,
});

problem("S7", {
  at: () => start("/"),
  async given({ browser, undo }) {
    const hers = await open(browser, anna);
    type Device = { id: string; state: string };
    const devices = async () => (await ask<{ devices: Device[] }>(hers, "GET", "/v0/devices")).devices;
    const clear = async () => {
      for (const { id } of await devices()) {
        await api(hers, "DELETE", `/v0/devices/${id}/lost`);
        await ask(hers, "DELETE", `/v0/devices/${id}`);
      }
    };
    undo(async () => {
      await clear();
      await ask(hers, "PUT", "/v0/devices/switch", { enabled: false });
    });
    // Locking it signs her out everywhere.
    undo(() => forget(lea));
    await ask(hers, "PUT", "/v0/devices/switch", { enabled: true });
    await clear();
    const laptop = await open(browser, lea);
    const { command } = await ask<{ command: string }>(laptop, "POST", "/v0/me/devices/codes");
    const { key } = await ask<{ key: string }>(laptop, "POST", "/v0/devices/join", { code: /CELL_DEVICE_CODE=(\S+)/.exec(command)![1], host: "leas-laptop" });
    const told = await laptop.request.post(`${consoleURL}/v0/devices/report`, {
      headers: { "Device-Key": key, "Device-System": "linux-amd64" },
      data: { name: "Leas ThinkPad", os: "Ubuntu", version: "26.04", encrypted: true, restart: false, updated: new Date(), size: 1000, free: 500, done: { locked: false } },
    });
    expect(told.ok(), await told.text()).toBe(true);
    return { devices };
  },
  knows: () => "Du warst mit der Bahn unterwegs und hast die Tasche mit dem Laptop von der Firma liegen lassen. Du warst darauf überall angemeldet. Du hast nur noch dein Handy.",
  async solved({ devices }) {
    const [d] = await devices();
    return d?.state === "lost" || `the laptop is ${d?.state ?? "gone from the list"}`;
  },
  way: 4, // herself, her computer, lock it, yes
  first: /laptop|computer|gerät|LH|frag|brauch|weg|\/computer/i,
});

problem("S8", {
  at: () => start("/"),
  out: true,
  async given({ browser, undo }) {
    await open(browser, lea);
    const facts = { had: (await linksTo(lea)).length, password: nextPassword(lea), isIn: false };
    undo(async () => {
      if (facts.isIn) return;
      // However far she came: once more, the way that works.
      const page = await stranger(browser, lea), had = (await linksTo(lea)).length;
      await page.goto(start("/"));
      await page.getByRole("link", { name: "Passwort vergessen?" }).click();
      await page.getByLabel("Anmeldename oder Mailadresse").fill(lea.mail);
      await page.getByRole("button", { name: "Link schicken" }).click();
      await expect.poll(async () => (await linksTo(lea)).length).toBe(had + 1);
      await page.goto((await linksTo(lea)).at(-1)!);
      await setPassword(page, lea);
      await page.getByRole("link", { name: "Weiter" }).click();
      await signIn(page, lea);
      await expect(page.getByRole("heading", { name: /Lea/ })).toBeVisible();
      await remember(page, lea);
    });
    return facts;
  },
  knows: ({ password }) => `Dein Anmeldename ist lea, deine Mailadresse ${lea.mail}. Dein neues Passwort hast du dir schon überlegt: ${password}`,
  async solved(facts, { page }) {
    if (facts.isIn) return true;
    if ((await linksTo(lea)).length <= facts.had) return "Lea has no link for a new password";
    if (!page.url().startsWith(start("/"))) return `Lea is not signed in: ${page.url()}`;
    chose(lea);
    await remember(page, lea);
    facts.isIn = true;
    return true;
  },
  way: 11, // forgotten, name, send, mail, link, on, twice the password, save, on, then name, password and code
  first: /vergessen/i,
});
