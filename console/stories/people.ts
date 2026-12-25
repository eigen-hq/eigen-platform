// The people of docs/stories.md, each with a browser of their own, and how
// they come into the cell: over the same pages as everyone.
import { createHmac } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { setTimeout as wait } from "node:timers/promises";
import { expect, type Browser, type Page } from "@playwright/test";

export { expect };

const domain = process.env.WORLD_DOMAIN!;
export const consoleURL = `https://console.${domain}`;
export const startURL = `https://start.${domain}`;
/** Where the company has its mail, at a provider. */
export const mailDomain = "mueller-bau.example";

export type Person = { id: string; name: string; mail: string; password: string; locale: string; home: string };
const person = (id: string, name: string, locale = "de-DE", home = startURL): Person => ({
  id,
  name,
  mail: `${id}@${mailDomain}`,
  password: `Ein Kran und ${name} am Montag`,
  locale,
  home,
});

/** Runs the company, and the cell. */
export const anna = person("anna", "Anna Weber", "en-US", consoleURL);
/** Keeps the books and runs the cell with her. */
export const jonas = person("jonas", "Jonas Keller", "en-US", consoleURL);
/** Works in the office. */
export const lea = person("lea", "Lea Hoffmann");
/** Works on site, with a phone. */
export const mira = person("mira", "Mira Schulz");

export type Device = "desk" | "phone";
const devices = {
  desk: { viewport: { width: 1280, height: 800 } },
  phone: { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true },
};

// What a person's browser and phone remember, for as long as the world stands.
const kept = new URL("../../bin/world/people/", import.meta.url).pathname;
const memory = (who: Person) => `${kept}${who.id}.json`;
const phone = (who: Person) => `${kept}${who.id}.phone`;

/** Whether this person has come into the cell already. */
export const isIn = (who: Person) => existsSync(memory(who)) || existsSync(phone(who));

/** An empty page in this person's browser, on their computer or their phone. */
export async function fresh(browser: Browser, who: Person, device: Device = "desk"): Promise<Page> {
  const context = await browser.newContext({ ...devices[device], locale: who.locale, storageState: existsSync(memory(who)) ? memory(who) : undefined });
  return context.newPage();
}

/** Keeps what the browser knows: from now on this person is signed in. */
export async function remember(page: Page, who: Person) {
  mkdirSync(kept, { recursive: true });
  await page.context().storageState({ path: memory(who) });
}

/** A page of a person who is in the cell, signed in. */
export async function open(browser: Browser, who: Person, device?: Device): Promise<Page> {
  if (!isIn(who)) throw new Error(`${who.name} is not in the cell yet`);
  const page = await fresh(browser, who, device);
  // A sign-in lasts half an hour without use.
  if (!existsSync(memory(who)) || Date.now() - statSync(memory(who)).mtimeMs > 20 * 60_000) {
    await page.goto(who.home);
    await page.waitForLoadState("networkidle");
    if (page.url().includes("/realms/")) await signIn(page, who);
    await page.waitForURL((u) => u.href.startsWith(who.home));
    await remember(page, who);
  }
  return page;
}

/** The six digits a person's phone shows for a key (RFC 6238). */
async function digits(who: Person): Promise<string> {
  const { key, used } = JSON.parse(readFileSync(phone(who), "utf8")) as { key: string; used: number };
  // Digits work once: after a use, the phone's next ones.
  let step = Math.floor(Date.now() / 30_000);
  if (step <= used) {
    step = used + 1;
    await wait(step * 30_000 - Date.now() + 200);
  }
  writeFileSync(phone(who), JSON.stringify({ key, used: step }));
  const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  const bits = [...key].map((c) => letters.indexOf(c).toString(2).padStart(5, "0")).join("");
  const secret = Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)));
  const count = Buffer.alloc(8);
  count.writeBigUInt64BE(BigInt(step));
  const mac = createHmac("sha1", secret).update(count).digest();
  return String((mac.readUInt32BE(mac[19]! & 15) & 0x7fffffff) % 1_000_000).padStart(6, "0");
}

const done = (page: Page) => page.locator("button[type=submit], input[type=submit]").first().click();

/** The sign-in's page that connects a phone. */
export async function connectPhone(page: Page, who: Person) {
  await page.locator("#mode-manual").click();
  const key = (await page.locator("#kc-totp-secret-key").innerText()).replace(/\s/g, "").toUpperCase();
  mkdirSync(kept, { recursive: true });
  writeFileSync(phone(who), JSON.stringify({ key, used: 0 }));
  await page.locator("#totp").fill(await digits(who));
  await done(page);
}

/** The sign-in's page for a password of one's own. */
export async function setPassword(page: Page, who: Person) {
  await page.locator("#password-new").fill(who.password);
  await page.locator("#password-confirm").fill(who.password);
  await done(page);
}

/** Signs in with name, password and, where the cell asks, the phone. */
export async function signIn(page: Page, who: Person) {
  await page.locator("#username").fill(who.id);
  await page.locator("#password").fill(who.password);
  await done(page);
  if (existsSync(phone(who))) {
    await page.locator("#otp").fill(await digits(who));
    await done(page);
  }
}

export type Mail = { at: string; to: string[]; subject: string; text: string; html: string };

/** The mails a person got at their provider, the newest last. */
export async function mailsTo(who: Person): Promise<Mail[]> {
  return (await fetch(`${process.env.WORLD_CONTROL}/mails?to=${encodeURIComponent(who.mail)}`)).json() as Promise<Mail[]>;
}

/** The first link of a mail that leads into the cell. */
export function link(mail: Mail): string {
  const found = /https:\/\/[^\s"<>]+/.exec(mail.text)?.[0];
  if (!found) throw new Error(`the mail "${mail.subject}" has no link`);
  return found;
}
