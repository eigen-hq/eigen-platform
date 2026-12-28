// The people of docs/stories.md, each with a browser of their own, and how
// they come into the cell: over the same pages as everyone.
import { createHmac } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, rmSync, statSync, writeFileSync } from "node:fs";
import { setTimeout as wait } from "node:timers/promises";
import { expect, type Browser, type BrowserContext, type Page } from "@playwright/test";

export { expect };

const domain = process.env.WORLD_DOMAIN!;
/** The address of an app of the cell, by its subdomain. */
export const app = (name: string) => `https://${name}.${domain}`;
export const consoleURL = app("console");
export const startURL = app("start");
/** A page of Eigen Start; a path alone is one of the console. */
export const start = (path: string) => startURL + path;
/** Where the company has its mail, at a provider. */
export const mailDomain = "mueller-bau.example";

export type Person = {
  id: string;
  name: string;
  mail: string;
  /** Where they are once they are signed in. */
  home: string;
  /** What their browser speaks. */
  language: string;
};
const person = (id: string, name: string, more: Partial<Person> = {}): Person => ({ id, name, mail: `${id}@${mailDomain}`, home: startURL, language: "de-DE", ...more });
// Who runs the cell reads the console in the words its code has.
const admin = { home: consoleURL, language: "en-GB" };

/** Runs the company, and the cell. */
export const anna = person("anna", "Anna Weber", admin);
/** Keeps the books and runs the cell with her. */
export const jonas = person("jonas", "Jonas Keller", admin);
/** Works in the office. */
export const lea = person("lea", "Lea Hoffmann");
/** Works on site, with a phone. */
export const mira = person("mira", "Mira Schulz");
/** Works in the office until the 31st. */
export const tom = person("tom", "Tom Becker");
/** The tax adviser, from outside. */
export const carla = person("carla", "Carla Neumann", { mail: "carla@neumann-steuer.example" });
/** Who starts on Monday (B2). */
export const ben = person("ben", "Ben Krause");
/** They look into the cell and do not run it (D6): one decides for the sites, one checks it once a year, one only looks. */
export const nina = person("nina", "Nina Vogel", admin);
export const paul = person("paul", "Paul Stein", admin);
export const olga = person("olga", "Olga Brandt", admin);

export type Device = "desk" | "phone";
const devices = {
  desk: { viewport: { width: 1280, height: 800 } },
  phone: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true },
};

// What a person's browser remembers, for as long as the world stands, and
// what they know by heart and have on their phone.
const kept = new URL("../../bin/world/people/", import.meta.url).pathname;
const memory = (who: Person) => `${kept}${who.id}.json`;
const signed = (who: Person) => `${kept}${who.id}.signed`;
const ring = (who: Person) => `${kept}${who.id}.keys`;
type Keys = {
  password: string;
  /** How many passwords they have chosen so far. */
  chosen: number;
  /** What their phone's codes come from; none without a phone. */
  key?: string;
  /** The step whose code they typed last. */
  used?: number;
};
const keys = (who: Person): Keys => (existsSync(ring(who)) ? JSON.parse(readFileSync(ring(who), "utf8")) : { password: "", chosen: 0 });
function keep(who: Person, more: Partial<Keys>) {
  mkdirSync(kept, { recursive: true });
  writeFileSync(ring(who), JSON.stringify({ ...keys(who), ...more }));
}

/** Whether this person has come into the cell already. */
export const isIn = (who: Person) => existsSync(memory(who)) || existsSync(ring(who));

const came = new Map<Person, number>();
/** Somebody of one story only comes from here on: what an earlier account of theirs left goes, and its mails no longer count. */
export function newcomer(who: Person) {
  for (const of of [memory, ring]) rmSync(of(who), { force: true });
  came.set(who, Date.now());
}

/** This person's phone is gone, and with it the codes. */
export const losePhone = (who: Person) => keep(who, { key: undefined, used: undefined });

/** An empty page in this person's browser, on their computer or their phone. */
export async function fresh(browser: Browser, who: Person, device: Device = "desk"): Promise<Page> {
  const context = await browser.newContext({ ...devices[device], locale: who.language, storageState: existsSync(memory(who)) ? memory(who) : undefined });
  return context.newPage();
}

/** The same on a device they have never used. */
export const stranger = async (browser: Browser, who: Person, device: Device = "desk") => (await browser.newContext({ ...devices[device], locale: who.language })).newPage();

/** Keeps what the browser knows: from now on this person is signed in. */
export async function remember(page: Page, who: Person) {
  mkdirSync(kept, { recursive: true });
  await page.context().storageState({ path: memory(who) });
}

/** Their browser is signed in no more: the next time they come, they sign in. */
export const forget = async (who: Person) => rmSync(memory(who), { force: true });

/** A page of this person, signed in. Who has not come by yet does so now, over the mail that invited them. */
export async function open(browser: Browser, who: Person, device?: Device): Promise<Page> {
  // In a world that stands for longer they sign in anew: what does lasting harm asks everybody again after an hour (E-1142).
  if (existsSync(signed(who)) && Date.now() - statSync(signed(who)).mtimeMs > 40 * 60_000) await forget(who);
  const page = await fresh(browser, who, device), anew = !existsSync(memory(who));
  if (!isIn(who)) await comeIn(page, who);
  // A sign-in lasts half an hour without use.
  else if (!existsSync(memory(who)) || Date.now() - statSync(memory(who)).mtimeMs > 20 * 60_000) {
    await page.goto(who.home);
    const name = page.locator("#username");
    await name.or(page.locator("main h1")).first().waitFor();
    if (await name.isVisible()) {
      await signIn(page, who);
      // Whoever was held up on their first day, before their phone was connected, goes on there.
      if (!keys(who).key) await connectPhone(page, who);
    }
    await page.waitForURL((u) => u.href.startsWith(who.home));
  }
  if (anew) writeFileSync(signed(who), "");
  await remember(page, who);
  return page;
}

/** The links in a person's mails that set a password, the newest last. */
export const linksTo = async (who: Person) => (await mailsTo(who)).flatMap((m) => /https:\S+\/(?:action-token|invite#)\S+/.exec(m.text)?.[0] ?? []);

/** The way in from the mail that invites someone, up to their first page. */
export async function comeIn(page: Page, who: Person) {
  let invite: string | undefined;
  await expect.poll(async () => (invite = (await linksTo(who)).at(-1)), { message: `a mail that invites ${who.name}` }).toBeTruthy();
  await page.goto(invite!);
  await page.getByRole("button", { name: /^(Passwort wählen|Choose a password)$/ }).click();
  await connectPhone(page, who);
  await setPassword(page, who);
  await page.waitForURL((u) => u.href.startsWith(who.home));
  // The console loads once more to speak their language: a page opened before that would lose to it.
  await page.locator("main h1:not([aria-busy=true])").first().waitFor();
}

/** The six digits a person's phone shows for a key (RFC 6238). */
export async function digits(who: Person): Promise<string> {
  const { key = "", used = 0 } = keys(who);
  // Digits work once: after a use, the phone's next ones.
  let step = Math.floor(Date.now() / 30_000);
  if (step <= used) {
    step = used + 1;
    await wait(step * 30_000 - Date.now() + 200);
  }
  keep(who, { used: step });
  const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  const bits = [...key].map((c) => letters.indexOf(c).toString(2).padStart(5, "0")).join("");
  const secret = Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)));
  const count = Buffer.alloc(8);
  count.writeBigUInt64BE(BigInt(step));
  const mac = createHmac("sha1", secret).update(count).digest();
  return String((mac.readUInt32BE(mac[19]! & 15) & 0x7fffffff) % 1_000_000).padStart(6, "0");
}

const done = (page: Page) => page.locator("button[type=submit], input[type=submit]").first().click();

/** The sign-in's page that connects a phone: on a computer with the key to type, on the phone itself with the link that opens its app. */
export async function connectPhone(page: Page, who: Person) {
  const here = page.locator('a[href^="otpauth:"]'), typed = page.locator("#mode-manual");
  await here.or(typed).first().waitFor();
  let key: string;
  if (await here.isVisible()) key = new URL((await here.getAttribute("href"))!).searchParams.get("secret")!;
  else {
    await typed.click();
    key = (await page.locator("#kc-totp-secret-key").innerText()).replace(/\s/g, "").toUpperCase();
  }
  keep(who, { key, used: 0 });
  await page.locator("#totp").fill(await digits(who));
  await done(page);
}

/** The password this person thinks of next. */
export const nextPassword = (who: Person) => `Ein Kran und ${who.name} am ${keys(who).chosen + 1}. Montag`;
/** From now on that one is theirs. */
export const chose = (who: Person) => keep(who, { password: nextPassword(who), chosen: keys(who).chosen + 1 });

/** The sign-in's page for a password of one's own: each time another one. */
export async function setPassword(page: Page, who: Person) {
  const password = nextPassword(who);
  await page.locator("#password-new").fill(password);
  await page.locator("#password-confirm").fill(password);
  chose(who);
  await done(page);
}

/** Types name and password on the sign-in's page. */
async function knock(page: Page, who: Person) {
  await page.locator("#username").fill(who.id);
  await page.locator("#password").fill(keys(who).password);
  await done(page);
}

/** They sign in once more in the small window (E-1142), with the code from their phone where the sign-in wants it too. */
export async function confirms(small: Page, who: Person) {
  await small.locator("#password").fill(keys(who).password);
  await done(small);
  const otp = small.locator("#otp"), wants = await Promise.race([small.waitForEvent("close").then(() => false), otp.waitFor().then(() => true, () => false)]);
  // The last digit sends the form by itself.
  if (wants) await otp.fill(await digits(who));
}
/** Signs in with name, password and, where the cell asks, the phone. */
export async function signIn(page: Page, who: Person) {
  await knock(page, who);
  // The last digit sends the form by itself.
  if (keys(who).key) await page.locator("#otp").fill(await digits(who));
}

/** Their day has come: the app asks who they are, and their account opens nothing. The platform looks once a minute. */
export async function shutOut(page: Page, who: Person, from: string) {
  await expect(async () => {
    await page.goto(app(from));
    await expect(page.locator("#username")).toBeVisible({ timeout: 2000 });
  }).toPass({ timeout: 90_000 });
  // An account that closes while its sign-in is open begins that anew and says so: one types once more.
  await expect(async () => {
    await knock(page, who);
    await expect(page.getByRole("alert")).toContainText("Dieses Konto ist geschlossen. Wieder öffnen kann es, wer sich bei euch um die IT kümmert.", { timeout: 10_000 });
  }).toPass();
}

/** What a page of this person's sends along with each question, seen in a tab beside the ones they have. */
async function proof(context: BrowserContext): Promise<string> {
  const beside = await context.newPage();
  const asked = beside.waitForRequest((r) => r.url().includes("/v0/") && !!r.headers().authorization).catch(async (e: Error) => {
    throw new Error(`${e.message}\nThe tab is at ${beside.url()} and shows: ${await beside.locator("body").innerText()}`);
  });
  await beside.goto(startURL);
  const { authorization } = (await asked).headers();
  await beside.close();
  return authorization!;
}
const signedIn = new WeakMap<BrowserContext, { at: number; proof: Promise<string> }>();

/** Asks the platform's API as the person whose browser this is, in or out of the console. */
export async function api(page: Page, method: string, path: string, data?: unknown) {
  const context = page.context();
  let known = signedIn.get(context);
  if (!known || Date.now() - known.at > 60_000) signedIn.set(context, (known = { at: Date.now(), proof: proof(context) }));
  for (;;) {
    const answer = await page.request.fetch(consoleURL + path, { method, data, headers: { authorization: await known.proof } });
    // Their open pages ask along with them: when that is too much at once, a moment later is soon enough.
    if (answer.status() !== 429) return answer;
    await wait(1000);
  }
}

/** What the platform's API answers this person, which has to be a yes. */
export async function ask<T = Record<string, unknown>>(page: Page, method: string, path: string, data?: unknown): Promise<T> {
  const answer = await api(page, method, path, data), text = await answer.text();
  expect(answer.ok(), `${method} ${path}: ${answer.status()} ${text}`).toBe(true);
  return (text ? JSON.parse(text) : undefined) as T;
}

/** Waits until a change of an app is through. */
export const through = (page: Page, { name }: { name: string }) => expect.poll(async () => (await ask<{ phase: string }>(page, "GET", `/v0/changes/${name}`)).phase, { timeout: 5 * 60_000 }).toBe("Succeeded");
/** How far an app of the cell is, nothing for one that is not there. */
export const phaseOf = async (page: Page, name: string) => (await ask<{ name: string; phase: string }[]>(page, "GET", "/v0/apps")).find((a) => a.name === name)?.phase;
/** Puts an app of the catalog into the cell for one story, open for everyone. */
export const addApp = async (page: Page, name: string) => through(page, await ask(page, "POST", "/v0/apps", { catalog: name }));
/** Takes it out again if it is there, with what it kept unless that stays. */
export const removeApp = async (page: Page, name: string, { stays = false } = {}) => {
  const here = (await ask<{ name: string }[]>(page, "GET", "/v0/apps")).some((a) => a.name === name);
  if (here) await through(page, await ask(page, "DELETE", `/v0/apps/${name}?deleteData=${!stays}`));
};

/** Takes back what a person asked for, so that it waits for nobody. Had it its yes, and the app went before it came, the cell brings it back to the admins first. */
export const withdraw = (page: Page) =>
  expect
    .poll(
      async () => {
        const { items } = await ask<{ items: { id: string; state: string }[] }>(page, "GET", "/v0/me/requests");
        const open = items.filter((i) => !["ready", "declined", "withdrawn"].includes(i.state));
        for (const { id } of open) await api(page, "POST", `/v0/me/requests/${id}/withdraw`);
        return open.length;
      },
      { timeout: 60_000 },
    )
    .toBe(0);

/** Does one thing in a product of ours as this person, the way its page does when they press a button. */
export async function within<T = Record<string, unknown>>(page: Page, name: string, operation: string, input: unknown = {}): Promise<T> {
  const beside = await page.context().newPage();
  await beside.goto(app(name));
  await beside.getByRole("heading", { level: 1 }).first().waitFor();
  await beside.close();
  const answer = await page.request.post(`${app(name)}/api/${operation}`, { data: input }), text = await answer.text();
  expect(answer.ok(), `${name} ${operation}: ${answer.status()} ${text}`).toBe(true);
  return (text ? JSON.parse(text) : undefined) as T;
}

/** What the played model does in one turn: a few tool calls, or its last words; {{left}} in them is what a tool just answered under "left". */
type Turn = { text?: string; calls?: { tool: string; input: unknown }[]; /** What it used, for a model that costs something. */ tokens?: number };
/** Tells the played AI provider what its model says once somebody says something, turn by turn. */
export const modelSays = (when: string, ...turns: Turn[]) => cue({ when, turns });
/** The same, by a model that thinks for so many seconds before each turn. */
export const modelSaysSlowly = (slow: number, when: string, ...turns: Turn[]) => cue({ when, turns, slow });
/** The run of a problem whose situation is being set up (make problems): what it says holds beside a stand-in. */
export const setUp = { run: "" };
async function cue(what: { when: string; turns: Turn[]; slow?: number }) {
  const answer = await fetch(`${process.env.WORLD_CONTROL}/model`, { method: "POST", body: JSON.stringify({ ...what, run: setUp.run }) });
  if (!answer.ok) throw new Error(await answer.text());
}
/** What the tools told the model after somebody said this, all it got to see. */
export async function modelSaw(when: string): Promise<string> {
  const asked = (await (await fetch(`${process.env.WORLD_CONTROL}/model`)).json()) as { Last: string; Results: string[] | null }[];
  return asked.filter((c) => c.Last.includes(when)).flatMap((c) => c.Results ?? []).join("\n");
}

/** What the played AI provider was asked so far, the newest last: which model, and the last thing somebody said. */
export async function modelHeard(): Promise<{ Model: string; Last: string }[]> {
  return (await (await fetch(`${process.env.WORLD_CONTROL}/model`)).json()) ?? [];
}

const pull = async (path: string, how: Record<string, string>) => {
  const answer = await fetch(`${process.env.WORLD_CONTROL}/${path}?${new URLSearchParams(how)}`, { method: "POST" });
  if (!answer.ok) throw new Error(await answer.text());
};
/** Pulls a lever of the world (test/world/levers.go): an app falls over, goes on starting, or is well again. */
export const lever = (what: "break" | "hold" | "heal", namespace: string, workload = "") => pull(what, { namespace, workload });
/** An app falls over and stays down until it is healed. What breaks amid a change is for that change to put right and no outage yet, so first the one before has to be through. */
export async function fallsOver(page: Page, name: string) {
  await expect.poll(() => phaseOf(page, name), { timeout: 60_000 }).toBe("Ready");
  await lever("break", `app-${name}`, name);
}
/** Lets the cell find the registries, so that it can look up another version of a played app. */
export const registries = () => pull("registries", {});
/** Runs somebody else's app for real from its next start on, with its database, instead of playing it. */
export const runsForReal = (namespace: string) => pull("real", { namespace });
/** Gives the apps that update themselves what they would get tonight. */
export const tonightsUpdates = () => pull("update", {});
/** Gives the platform a release, which has steps for what the cell stores. */
export const newRelease = () => pull("release", {});
/** The cell asked a moment ago what the newest version of an app is, and this is it. */
export const looked = (app: string, newest: string) => pull("looked", { app, newest });
/** Lets the agents' round begin that comes by itself on a Monday morning, and mails its letter once it is written. */
export async function mondayMorning(page: Page) {
  const rounds = () => ask<{ running?: string; letter?: { task: string } }>(page, "GET", "/v0/rounds"), before = (await rounds()).letter?.task;
  await pull("monday", {});
  await expect.poll(async () => (await rounds()).letter?.task, { timeout: 60_000 }).not.toBe(before);
  // The operator looks for a letter every five minutes, and as soon as it starts.
  for (const what of ["break", "heal"] as const) await lever(what, "cell-system", "cell-operator");
}
/** Makes the machine one of this size in bytes; without one, the size it has in every other story. */
export const machine = (size: { memory?: number; disk?: number } = {}) => pull("machine", Object.fromEntries(Object.entries(size).map(([of, n]) => [of, String(Math.round(n))])));
/** Fills what an app keeps to so many percent of its room; 0 takes it out again. */
export const fill = (namespace: string, percent: number) => pull("fill", { namespace, percent: String(percent) });
/** The company's admin at Microsoft 365 lets the move in. */
export const letIn = () => pull("microsoft", {});
/** What happened at Microsoft 365: what was written there, and which programs may come in. */
export const oldSide = async (): Promise<{ writes: string[]; apps: string[] | null }> => (await fetch(`${process.env.WORLD_CONTROL}/microsoft`)).json();
/** Somebody adds an entry where they manage their domain. */
export const enters = (e: { type: string; name: string; value: string }) => pull("entry", { type: e.type, name: e.name, value: e.value });
/** Microsoft 365 and the domains are as before. */
export const asBefore = () => Promise.all(["microsoft", "entry"].map((of) => fetch(`${process.env.WORLD_CONTROL}/${of}`, { method: "DELETE" })));
/** What the cell's host offers (cell.Hosting); without it the company runs the cell on its own. */
export const host = (offers: Record<string, string> = {}) => pull("host", offers);

/** The company has these apps of the catalog, and Anna works in them with her AI. */
export async function has(browser: Browser, ...names: string[]) {
  const page = await open(browser, anna);
  for (const name of names) {
    if ((await api(page, "GET", `/v0/apps/${name}`)).status() !== 404) continue;
    const made = await api(page, "POST", "/v0/apps", { catalog: name });
    expect(made.ok(), await made.text()).toBe(true);
  }
  // A new app is known to everything around it within a minute.
  for (const name of names) await expect.poll(async () => (await api(page, "GET", `/v0/apps/${name}/tools`)).status(), { timeout: 90_000 }).toBe(200);
  // The way in from outside opens a moment later.
  for (const name of names) await expect.poll(async () => (await page.request.get(app(name))).status(), { timeout: 60_000 }).toBeLessThan(500);
}

export type Mail = { at: string; to: string[]; subject: string; text: string; html: string; files: string[] };

/** The mails a person got at their provider, the newest last. */
export async function mailsTo(who: Pick<Person, "mail">): Promise<Mail[]> {
  const mails = (await (await fetch(`${process.env.WORLD_CONTROL}/mails?to=${encodeURIComponent(who.mail)}`)).json()) as Mail[];
  return mails.filter((m) => Date.parse(m.at) >= (came.get(who as Person) ?? 0));
}
