// The problems of the console (docs/problems.md, P). Anna runs the company.
import { existsSync, mkdirSync, readFileSync, readdirSync, rmSync, writeFileSync } from "node:fs";
import { setTimeout as wait } from "node:timers/promises";
import type { Browser, Page } from "@playwright/test";
import { addApp, anna, api, ask, ben, carla, comeIn, connectPhone, consoleURL, expect, fill, forget, fresh, has, isIn, jonas, lea, lever, linksTo, losePhone, machine, modelSays, newcomer, open, phaseOf, remember, removeApp, setPassword, tom } from "../../stories/people.ts";
import { german, speaks } from "../given.ts";
import { problem } from "../problem.ts";

/** Anna's page, in German, and the apps there are. */
const hers = (browser: Browser) => german(browser, anna);
const appsOf = (page: Page) => ask<{ name: string; phase: string }[]>(page, "GET", "/v0/apps");
type User = { username: string; email?: string; active: boolean; groups: string[]; apps?: string[]; leave?: { at: string; reader?: string } };

/** A page of a company on the internet, as plain as she needs it. */
const elsewhere = (name: string, body: string) => `<!doctype html><html lang="de"><meta charset="utf-8"><title>${name}</title><style>body{font:16px sans-serif;background:#f2f2f2;display:grid;place-items:center;height:90vh}main{background:#fff;padding:44px;width:360px}input,button{font:inherit;padding:8px 12px;margin-top:16px}button{background:#0067b8;color:#fff;border:0}</style><main><p>${name}</p>${body}</main></html>`;

// The first morning, in a cell nobody has set up: for a new world, before the
// first day of the stories. Afterwards the cell is as new as it was.
problem("P1", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    if (isIn(lea)) throw new Error("the company is set up already: P1 needs a new world, and RUN=P1 alone in it");
    if (!isIn(anna)) {
      const page = await fresh(browser, anna);
      await page.goto(process.env.WORLD_LINK!);
      await page.getByLabel("Your name").fill(anna.name);
      await page.getByLabel(/mail address/).fill(anna.mail);
      await page.getByRole("button", { name: "Create my account" }).click();
      await connectPhone(page, anna);
      await setPassword(page, anna);
      await expect(page.locator("main").getByText(/^Hello, Anna/)).toBeVisible();
      await remember(page, anna);
    }
    const page = await hers(browser);
    const steps = async () => (await ask<{ steps: { id: string; state: string }[] }>(page, "GET", "/v0/setup")).steps;
    undo(async () => {
      for (const { name } of await appsOf(page)) await removeApp(page, name);
      for (const { id } of await steps()) await api(page, "PATCH", "/v0/setup", { step: id, state: "open" });
      await speaks(browser, anna, "en"); // as the first day of the stories expects her
    });
    const next = (await steps()).find((s) => s.state === "open");
    expect(next, "every step of the setup is done").toBeTruthy();
    return { steps, next: next!.id };
  },
  // A storage company's own pages, as far as she needs them: an account (what she pays with is not asked), and the two keys.
  async arrive(page) {
    await page.context().route("https://cloudspeicher.example/**", async (route) => {
      const { pathname } = new URL(route.request().url());
      const go = (to: string, press: string) => `<form action="${to}"><button>${press}</button></form>`;
      const body = {
        "/project": `<h1>Projekt „Default“</h1><p>Server, Volumes, Object Storage</p>${go("/security", "Sicherheit")}`,
        "/security": `<h1>Sicherheit</h1><p>SSH-Keys, API-Tokens, Zertifikate</p>${go("/s3", "S3-Zugangsdaten")}`,
        "/s3": `<h1>S3-Zugangsdaten</h1><p>Noch keine Zugangsdaten.</p>${go("/keys", "S3-Zugangsdaten generieren")}`,
        "/keys": "<h1>S3-Zugangsdaten</h1><p>Access Key<br><b>mueller-bau</b></p><p>Secret Key<br><b>the-right-key</b></p><p>Endpoint<br><b>https://s3.cloudspeicher.example</b></p><p>Der Secret Key wird nur jetzt angezeigt.</p>",
      }[pathname] ?? `<h1>Anmelden</h1><p>Noch kein Konto? Gib deine Mailadresse und ein neues Passwort ein.</p><form action="/project"><input name="mail" placeholder="E-Mail"><br><input name="password" type="password" placeholder="Passwort"><br><button>Konto anlegen oder anmelden</button></form>`;
      await route.fulfill({ contentType: "text/html", body: elsewhere("Cloudspeicher", body) });
    });
  },
  knows: () => "Die Plattform ist seit heute da, eingerichtet hat noch niemand etwas. Ihr seid 15 Leute, teilt Pläne und Dateien, braucht einen Kalender und einen Platz für eure Passwörter. Deine Firma hat ein Konto für Cloud-Speicher bei https://cloudspeicher.example.",
  async solved({ steps, next }) {
    const now = await steps();
    return now.find((s) => s.id === next)?.state === "done" || `the step ${next} is still open: ${JSON.stringify(now)}`;
  },
  way: 3, // one sentence, show me, set it up
  first: /./,
});

problem("P2", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    const page = await hers(browser), files = ["office", "nextcloud"];
    for (const name of files) await removeApp(page, name);
    undo(async () => {
      await removeApp(page, "nextcloud");
      if (!(await phaseOf(page, "office"))) await addApp(page, "office");
    });
    return { page, files };
  },
  knows: () => "Bei euch arbeiten 15 Leute, alle sollen an die gemeinsamen Dateien kommen: Pläne, Angebote, Fotos von der Baustelle.",
  async solved({ page, files }) {
    const there = (await appsOf(page)).filter((a) => files.includes(a.name));
    if (!there.length) return "there is still no place for files";
    if (!there.some((a) => a.phase === "Ready")) return `it is not ready: ${there[0]!.phase}`;
    for (const { name } of there) {
      const { groups, people = [], pending } = await ask<{ groups: string[]; people?: string[]; pending?: boolean }>(page, "GET", `/v0/apps/${name}/access`);
      if (!groups.length && !people.length && !pending) return true; // open to all who work here
    }
    return "not everyone may open it";
  },
  way: 4, // ask the agent, one sentence, send, a yes
  first: /app|datei|frag|wissen|suche|\+|\/apps/i,
});

problem("P3", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    const page = await hers(browser);
    await api(page, "DELETE", `/v0/users/${ben.id}?now=true`);
    newcomer(ben);
    const groups = async () => (await ask<{ name: string }[]>(page, "GET", "/v0/groups")).map((g) => g.name), had = await groups();
    undo(async () => {
      for (const u of await ask<User[]>(page, "GET", "/v0/users")) if (/krause|^ben/i.test(u.username)) await ask(page, "DELETE", `/v0/users/${u.username}?now=true`);
      for (const g of await groups()) if (!had.includes(g)) await api(page, "DELETE", `/v0/groups/${g}`);
    });
    return { page };
  },
  knows: () => `Er heißt Ben Krause, ${ben.mail}. Er arbeitet im Büro und soll in alles hineinkommen, was dort auch Lea Hoffmann benutzt.`,
  async solved({ page }) {
    const his = (await ask<User[]>(page, "GET", "/v0/users")).find((u) => u.email === ben.mail);
    if (!his) return "Ben has no account";
    if (!(await linksTo(ben)).length) return "Ben has no invitation";
    const colleague = await ask<User>(page, "GET", `/v0/users/${lea.id}`), missing = colleague.groups.filter((g) => !his.groups.includes(g));
    return !missing.length || `Ben is not in ${missing.join(", ")}, which Lea is`;
  },
  way: 3, // the team, one sentence, send
  first: /team|mensch|person|einlad|frag|jemand|\/team/i,
});

problem("P4", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    const page = await hers(browser);
    const clear = async () => {
      for (const what of [`shared-mailboxes/${tom.id}`, `users/${tom.id}?now=true&mailbox=true`, `users/${lea.id}/mailbox`]) await api(page, "DELETE", `/v0/${what}`);
    };
    await clear();
    undo(clear);
    newcomer(tom);
    await ask(page, "POST", "/v0/users", { username: tom.id, name: tom.name, email: tom.mail });
    for (const what of [`${tom.id}/invite`, `${tom.id}/mailbox`, `${lea.id}/mailbox`]) await ask(page, "POST", `/v0/users/${what}`, {});
    await comeIn(await fresh(browser, tom), tom);
    return { page };
  },
  knows: () => "Tom heißt Tom Becker. Der 31. Dezember ist sein letzter Arbeitstag, bis dahin arbeitet er normal weiter. Was danach noch für ihn kommt, soll Lea Hoffmann lesen.",
  async solved({ page }) {
    const { active, leave } = await ask<User>(page, "GET", `/v0/users/${tom.id}`);
    if (!active) return "Tom's account is closed already";
    // The 31st at any hour of the company's day, or its very end.
    if (!/-12-31T|-01-01T00:00/.test(leave?.at ?? "")) return `Tom's account does not close on the 31st: ${leave?.at ?? "no day is set"}`;
    return leave!.reader === lea.id || "nobody gets what comes for Tom";
  },
  way: 4, // ask the agent, one sentence, send, a yes
  first: /team|mensch|person|frag|jemand|\/team/i,
});

problem("P5", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    if (!isIn(jonas)) await open(browser, jonas);
    const hers = await german(browser, anna);
    // His phone fell into the concrete, and the codes with it.
    losePhone(jonas);
    await forget(jonas);
    const facts = { browser, had: (await linksTo(jonas)).length, isBack: false };
    undo(async () => {
      if (facts.isBack) return;
      const before = (await linksTo(jonas)).length;
      await ask(hers, "DELETE", `/v0/users/${jonas.id}/authenticators`);
      if ((await linksTo(jonas)).length === before) await api(hers, "POST", `/v0/users/${jonas.id}/invite`, {});
      const his = await fresh(browser, jonas);
      await comeIn(his, jonas);
      await remember(his, jonas);
    });
    return facts;
  },
  knows: () => "Jonas steht vor dir. Sein altes Handy ist in den Beton gefallen, er hat ein neues. Seitdem will die Anmeldung einen Code von ihm, den er nicht hat. Sein Passwort weiß er.",
  async solved(facts) {
    if (facts.isBack) return true;
    if ((await linksTo(jonas)).length <= facts.had) return "Jonas has no new link";
    // As he would: the link, a password, the new phone.
    const his = await fresh(facts.browser, jonas);
    await comeIn(his, jonas);
    await remember(his, jonas);
    facts.isBack = true;
    return true;
  },
  way: 4, // Menschen, Jonas, Verloren, Entfernen
  first: /Jonas|Menschen|Team|\/team/,
});

problem("P6", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    const page = await hers(browser), at = ["app-vaultwarden", "vaultwarden"] as const;
    undo(() => lever("heal", ...at));
    // It fell over early this morning, and nobody has touched it since.
    const down = page.getByRole("heading", { name: /Vaultwarden|Passwörter|Passwords/ });
    await lever("break", ...at);
    await page.goto(consoleURL);
    await expect(down).toBeVisible({ timeout: 60_000 });
    await wait(60_000); // long enough for people to notice
    await lever("heal", ...at);
    await expect(down).toBeHidden({ timeout: 90_000 });
    return { page };
  },
  async solved({ page }, { answer }) {
    const phase = await phaseOf(page, "vaultwarden");
    if (phase !== "Ready") return `the app is ${phase}`;
    return /vaultwarden|passw/i.test(answer) || "Anna does not know that the passwords were down";
  },
  itself: async () => true, // the cell starts it again; Anna only reads it
  way: 1,
  first: /vaultwarden|passw|gestört|passiert|erledigt|änderung|nacht/i,
});

problem("P7", {
  at: () => consoleURL,
  async given({ browser }) {
    const page = await hers(browser), last = await ask<{ backups: { name: string }[] }>(page, "POST", "/v0/backups", { apps: ["office", "vaultwarden"] });
    const ran = async () => (await ask<{ name: string; phase: string }[]>(page, "GET", "/v0/backups")).filter((b) => last.backups.some((l) => l.name === b.name)).every((b) => b.phase === "Completed");
    await expect.poll(ran, { timeout: 60_000 }).toBe(true);
    const { configured } = await ask<{ configured: boolean }>(page, "GET", "/v0/backup-target");
    expect(configured).toBe(true);
  },
  async solved(_, { answer }) {
    if (!/außerhalb|woanders|ander(en|er|em) (ort|stelle|anbieter)|extern|nicht weg|s3|ausgelagert/i.test(answer)) return "Anna does not say that there are copies elsewhere";
    return /heute|gerade|minute|stunde|nacht|gestern|\d{1,2}[:.]\d{2}|dezember/i.test(answer) || "Anna does not say from when the last one is";
  },
  way: 1, // the backups
  first: /backup|sicher|kopie|frag|\/backups/i,
});

problem("P8", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    const page = await hers(browser);
    // What Office keeps, as it lies in its volume.
    const volumes = `${process.env.WORLD_FILES}/app-office`, files = `${volumes}/${readdirSync(volumes).find((v) => existsSync(`${volumes}/${v}/Angebote`))}`;
    const folder = `${files}/Angebote/2026`, notes = `${files}/Notizen.txt`, note = `Kran ab Dienstag, ${Date.now()}\n`;
    const had = Object.fromEntries(readdirSync(folder).map((f) => [f, readFileSync(`${folder}/${f}`, "utf8")]));
    undo(async () => {
      mkdirSync(folder, { recursive: true });
      for (const [f, text] of Object.entries(had)) writeFileSync(`${folder}/${f}`, text);
    });
    const night = async () => {
      const { backups } = await ask<{ backups: { name: string }[] }>(page, "POST", "/v0/backups", { apps: ["office"] });
      const done = async () => (await ask<{ name: string; phase: string }[]>(page, "GET", "/v0/backups")).find((b) => b.name === backups[0]!.name)?.phase;
      await expect.poll(done, { timeout: 60_000 }).toBe("Completed");
    };
    await night();
    rmSync(folder, { recursive: true });
    await night();
    writeFileSync(notes, note);
    return { folder, notes, note, had };
  },
  knows: () => "Der Ordner hieß 2026 und lag in Eigen Office unter Angebote. Wann genau er verschwunden ist, weißt du nicht, es kann auch heute gewesen sein.",
  async solved({ folder, notes, note, had }) {
    for (const [f, text] of Object.entries(had)) if (!existsSync(`${folder}/${f}`) || readFileSync(`${folder}/${f}`, "utf8") !== text) return `${f} is not back`;
    return readFileSync(notes, "utf8") === note || "a newer note is lost";
  },
  way: 4, // the backups, a file or folder, Office, bring it back
  first: /backup|sicher|zurück|fehlt|frag|\/backups/i,
});

problem("P9", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    const page = await hers(browser);
    const clear = async () => {
      await machine();
      await api(page, "DELETE", "/v0/leftovers/paperless");
    };
    await clear();
    undo(clear);
    // An app that went has left a lot, and the machine fills up.
    await addApp(page, "paperless");
    await fill("app-paperless", 90);
    await removeApp(page, "paperless", { stays: true });
    const { disk } = await ask<{ disk: { used: number } }>(page, "GET", "/v0/capacity");
    await machine({ disk: disk.used + 9 * 2 ** 30 });
    await expect(async () => {
      await page.goto(consoleURL);
      await expect(page.getByRole("heading", { name: /Speicher.*(voll|knapp)|(voll|knapp).*Speicher/ })).toBeVisible({ timeout: 4000 });
    }).toPass({ timeout: 90_000 });
    return { page, used: disk.used };
  },
  async solved({ page, used }) {
    const now = (await ask<{ disk: { used: number } }>(page, "GET", "/v0/capacity")).disk.used;
    const { leftovers } = await ask<{ leftovers: { app: string }[] }>(page, "GET", "/v0/storage");
    return !leftovers.length || now < used - 2 ** 30 || "nothing went, and no machine comes";
  },
  way: 3, // see what helps, delete it, yes
  first: /speicher|voll|platz|hilft|frag|\/storage/i,
});

/** Whether a moment is the end of the next February, in the company's zone or in UTC. */
const endsWithFebruary = (at = "") => /-02-2[89]T|-03-01T00:00/.test(at) && Date.parse(at) - Date.now() < 366 * 86_400_000;

problem("P10", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    await has(browser, "erp");
    const page = await hers(browser), clear = () => api(page, "DELETE", `/v0/users/${carla.id}?now=true`);
    await clear();
    newcomer(carla);
    undo(async () => {
      for (const u of await ask<User[]>(page, "GET", "/v0/users")) if (u.email === carla.mail) await ask(page, "DELETE", `/v0/users/${u.username}?now=true`);
    });
    return { page };
  },
  knows: () => `Die Steuerberaterin heißt Carla Neumann, ${carla.mail}. Eure Bücher führt ihr in Eigen ERP. Sie soll sie bis zum letzten Februartag ansehen können und sonst nichts von euch sehen.`,
  async solved({ page }) {
    const she = (await ask<User[]>(page, "GET", "/v0/users")).find((u) => u.email === carla.mail);
    if (!she) return "Carla has no account";
    if (!(await linksTo(carla)).length) return "Carla has no invitation";
    if (!endsWithFebruary(she.leave?.at)) return `it does not end with February: ${she.leave?.at ?? "no day is set"}`;
    return JSON.stringify(she.apps) === '["erp"]' || `Carla may open ${she.apps?.join(", ") || "nothing"}`;
  },
  way: 4, // ask the agent, one sentence, send, a yes
  first: /team|mensch|person|außen|gast|frag|\/team/i,
});

problem("P11", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    await has(browser, "erp");
    const page = await hers(browser), access = (what: unknown) => ask(page, "PUT", "/v0/apps/erp/access", what), group = "buchhaltung";
    undo(async () => {
      await access({ groups: [], people: { remove: [jonas.id] } });
      await api(page, "DELETE", `/v0/groups/${group}`);
    });
    await api(page, "POST", "/v0/groups", { name: group, title: "Buchhaltung" });
    await ask(page, "PATCH", `/v0/groups/${group}/members`, { add: [lea.id] });
    await access({ groups: [group], people: { add: [jonas.id] } });
    await expect.poll(async () => JSON.stringify(await ask(page, "GET", "/v0/apps/erp/access"))).toMatch(/buchhaltung.*jonas/);
  },
  knows: () => "Die Buchhaltung macht ihr in Eigen ERP.",
  async solved(_, { answer }) {
    for (const who of ["Jonas", "Lea"]) if (!answer.includes(who)) return `Anna does not name ${who}`;
    return !/Mira(?![^.]*\b(nicht|kein))/i.test(answer) || "Anna believes that Mira may open the books";
  },
  way: 3, // the apps, the ERP, its people
  first: /app|erp|zugriff|zugang|team|frag|\/apps|\/access|\/team/i,
});

problem("P12", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    const page = await hers(browser), leas = await open(browser, lea);
    type Request = { id: string; state: string };
    const requests = async () => (await ask<{ items: Request[] }>(leas, "GET", "/v0/me/requests")).items;
    const clear = async () => {
      for (const { id } of await requests()) await api(leas, "POST", `/v0/me/requests/${id}/withdraw`);
      await removeApp(page, "documenso");
      // Whoever gets into an app by name is in a group of it.
      for (const { name } of await ask<{ name: string }[]>(page, "GET", "/v0/groups")) if (/^documenso-users/.test(name)) await api(page, "DELETE", `/v0/groups/${name}`);
    };
    await clear();
    undo(clear);
    const { id } = await ask<Request>(leas, "POST", "/v0/me/requests", { kind: "app", catalog: "documenso", what: "Verträge mit Kunden online unterschreiben" });
    await expect.poll(async () => JSON.stringify(await ask(page, "GET", "/v0/requests"))).toContain(id);
    return { page, had: (await appsOf(page)).map((a) => a.name), state: async () => (await ask<Request>(leas, "GET", `/v0/me/requests/${id}`)).state };
  },
  async solved({ page, had, state }) {
    const now = await state(), more = (await appsOf(page)).map((a) => a.name).filter((n) => !had.includes(n) && n !== "documenso");
    if (["sent", "looking"].includes(now)) return "Lea still waits for a word";
    return !more.length || `${more.join(", ")} was installed as well`;
  },
  way: 2, // look at it, install it
  first: /lea|ansehen|unterschr|documenso|wartet|anfrage|\/requests/i,
});

problem("P13", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    const page = await hers(browser), leas = await open(browser, lea);
    type Budget = { monthly: number; spent: { all: number; reached: boolean } };
    const budget = () => ask<Budget>(page, "GET", "/v0/models/budget"), before = await budget();
    undo(() => ask(page, "PUT", "/v0/models/budget", { monthly: before.monthly }));
    // Anna's last question of the month cost more than what was left.
    await ask(page, "PUT", "/v0/models/budget", { monthly: Math.floor(before.spent.all) + 1 });
    const no = String(Date.now()), dear = `Vergleich alle Angebote für Gerüste, die wir je bekommen haben, auch Nummer ${no}`;
    await modelSays(no, { text: "Das vom März war das beste.", tokens: 100_000 });
    await ask(page, "POST", "/v0/tasks", { kind: "ask", input: dear });
    await expect.poll(async () => (await budget()).spent.reached, { timeout: 60_000 }).toBe(true);
    const asks = "Wie viele Urlaubstage darf ich ins nächste Jahr mitnehmen?";
    await ask(leas, "POST", "/v0/tasks", { kind: "ask", input: asks });
    await expect.poll(async () => (await ask<{ input: string; waits?: { reason: string } }[]>(page, "GET", "/v0/tasks")).find((t) => t.input === asks)?.waits?.reason, { timeout: 60_000 }).toBe("budget");
    undo(async () => {
      for (const { name } of await ask<{ name: string }[]>(leas, "GET", "/v0/tasks")) await api(leas, "DELETE", `/v0/tasks/${name}`);
    });
    return { budget };
  },
  knows: () => "Lea hat die KI heute früh etwas gefragt und wartet immer noch auf die Antwort. Ein paar Dollar mehr oder weniger im Monat sind dir egal.",
  async solved({ budget }) {
    const { monthly, spent } = await budget();
    return !spent.reached || `the budget is still used up: ${spent.all} of ${monthly}`;
  },
  way: 1, // raise it
  first: /erhöh|budget|ki|frag|\/ai/i,
});

problem("P14", {
  at: () => consoleURL,
  async given({ browser }) {
    await hers(browser);
  },
  knows: () => "Er will für das letzte Vierteljahr sehen, wer bei euch was darf, ob ihr eure Daten sichert, ob alles auf dem neuesten Stand ist und ob etwas passiert ist. Er wartet auf eine Datei von dir.",
  solved: async (_, { loaded }) => loaded.some((f) => /^evidence.*\.zip$/.test(f)) || `the proof is not on her computer (${loaded.join(", ") || "nothing"})`,
  way: 3, // security, evidence, download
  first: /nachweis|sicherheit|prüf|protokoll|frag|\/evidence|\/security/i,
});

problem("P15", {
  at: () => consoleURL,
  async given({ browser, undo }) {
    const page = await hers(browser), old = `${process.env.WORLD_CONTROL}/microsoft`;
    const clear = async () => {
      await api(page, "DELETE", "/v0/switchover");
      await fetch(old, { method: "DELETE" });
    };
    await clear();
    undo(clear);
    return { page, old, writes: async () => ((await (await fetch(old)).json()) as { writes: string[] | null }).writes ?? [] };
  },
  // Microsoft's own pages, as far as she needs them: the code, and her yes.
  async arrive(page, { old }) {
    await page.context().route("https://login.microsoft.com/**", async (route) => {
      const u = new URL(route.request().url()), code = u.searchParams.get("code")?.replace(/\W/g, "").toUpperCase();
      if (u.pathname === "/yes") await fetch(old, { method: "POST" });
      const body = u.pathname === "/yes" ? "<h1>Fertig</h1><p>Du kannst dieses Fenster schließen.</p>"
        : code === "HJ4K9PQRT" ? `<h1>Zustimmen?</h1><p>Angemeldet als ${anna.mail}. Diese App möchte Mails, Kalender, Kontakte und Dateien deiner Firma lesen.</p><form action="/yes"><button>Akzeptieren</button></form>`
        : `<h1>Code eingeben</h1><p>${code ? "Dieser Code stimmt nicht. " : ""}Gib den Code ein, den deine App dir zeigt.</p><form action="/device"><input name="code" placeholder="Code"><br><button>Weiter</button></form>`;
      await route.fulfill({ contentType: "text/html", body: elsewhere("Microsoft", body) });
    });
  },
  knows: () => "Mails, Kalender und Dateien liegen heute bei Microsoft 365. Du bist dort selbst die, die alles verwaltet. Weiterarbeiten müssen alle, es darf erst einmal nichts verloren gehen. In dieser Probe sind bei Microsoft nur drei von euch eingetragen, das ist richtig so.",
  async solved({ page, writes }) {
    const { move } = await ask<{ move: { stage: string; says: string; totals?: unknown } | null }>(page, "GET", "/v0/switchover");
    if (!move) return "no move has begun";
    if (["connect", "look"].includes(move.stage)) return `the old side is not known yet: ${move.says}`;
    const wrote = (await writes()).filter((w) => !/applications|servicePrincipals|appRoleAssign|oauth2/i.test(w));
    return !wrote.length || `something was changed there: ${wrote.join(", ")}`;
  },
  way: 6, // the move, Microsoft, open it, the code, go on, accept
  first: /microsoft|umzug|umzieh|frag|\/move|einstell/i,
});
