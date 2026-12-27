import type { Page } from "@playwright/test";
import { cell } from "../mock/data";

export function env(name: string): string {
  const v = process.env[name];
  if (!v) throw new Error(`${name} is not set`);
  return v;
}

// Every error in the console's own pages fails the test: CSP refusals show
// up only there. The identity's pages are not ours to judge.
export function watchErrors(page: Page, origin: string): string[] {
  const errors: string[] = [];
  page.on("console", (m) => m.type() === "error" && m.location().url.startsWith(origin) && errors.push(m.text()));
  page.on("pageerror", (e) => page.url().startsWith(origin) && errors.push(e.message));
  return errors;
}

export async function signIn(page: Page, username: string, password: string, start = "/") {
  await page.goto(start);
  await page.waitForURL(/\/realms\/cell\//);
  await page.locator('input[name="username"]').fill(username);
  const pw = page.locator('input[name="password"]');
  await pw.fill(password);
  await pw.press("Enter");
  // Back at the console once the identity let the user in (or refused).
  const origin = new URL(env("CONSOLE_URL")).origin;
  await page.waitForURL((u) => u.origin === origin && !u.searchParams.has("code"), { timeout: 30_000 });
}

// What no cell shows on request (a change that did not work, an answer about
// an app of a certain name) comes from the made-up cell of the mock; whatever
// is not named here still answers itself.
export const made = cell(Date.now(), "cell.example.com");
type Answer = unknown | ((body: never) => unknown);
/** Answers these calls, such as "GET /v0/apps", with what stands there or what it makes of the call's body. */
export async function answers(page: Page, calls: Record<string, Answer>) {
  await page.route("**/v0/**", async (route) => {
    const r = route.request(), key = `${r.method()} ${new URL(r.url()).pathname}`;
    if (!(key in calls)) return route.fallback();
    const a = calls[key];
    const json = typeof a === "function" ? a(r.postDataJSON()) : a;
    return json === undefined ? route.fulfill({ status: 503, json: { error: "The figures do not answer", code: "unavailable" } }) : route.fulfill({ json });
  });
}

/** Opens a finished conversation whose answer says and shows this. */
export async function conversation(page: Page, answer: object, calls: Record<string, Answer> = {}) {
  const t = { ...made.tasks.find((x) => x.name.startsWith("ask-lea-wiki"))!, name: "ask-made-up" };
  await answers(page, { "GET /v0/tasks/ask-made-up": { ...t, answer: { ...t.answer, blocks: [], ...answer } }, "GET /v0/tasks/ask-made-up/items": [], ...calls });
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), "/agents/ask-made-up");
}
