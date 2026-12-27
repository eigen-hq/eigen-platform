import { expect, test as base, type Page } from "@playwright/test";
import { cell } from "../mock/data";

/** A page that breaks off fails its test, also where the test does not look. */
export const test = base.extend<{ sound: void }>({
  sound: [async ({ page }, use) => {
    const broke: string[] = [];
    page.on("pageerror", (e) => broke.push(e.message));
    await use();
    expect(broke).toEqual([]);
  }, { auto: true }],
});
export { expect };

/** What the made-up cell of the mock keeps. A test takes its things from here and answers with them as it needs them. */
export const made = cell(Date.now(), "cell.example.com");
type Answer = unknown | ((body: never) => unknown);
/** Answers these calls, such as "GET /v0/apps", with what stands there or what it makes of the call's body; nothing is an answer that failed. */
export async function answers(page: Page, calls: Record<string, Answer>) {
  await page.route("**/v0/**", async (route) => {
    const r = route.request(), key = `${r.method()} ${new URL(r.url()).pathname}`;
    if (!(key in calls)) return route.fallback();
    const a = calls[key];
    const json = typeof a === "function" ? a(r.postDataJSON()) : a;
    return json === undefined ? route.fulfill({ status: 503, json: { error: "The figures do not answer", code: "unavailable" } }) : route.fulfill({ json });
  });
}

/** What one sees of a text: news is said to screen readers too, for a moment and in a place nobody sees. */
export const seen = (page: Page, text: string | RegExp) => page.getByText(text).and(page.locator(":not(.vh)"));

/** Opens a finished conversation whose answer says and shows this. */
export async function conversation(page: Page, answer: object, calls: Record<string, Answer> = {}) {
  const t = { ...made.tasks.find((x) => x.name.startsWith("ask-lea-wiki"))!, name: "ask-made-up" };
  await answers(page, { "GET /v0/tasks/ask-made-up": { ...t, answer: { ...t.answer, blocks: [], ...answer } }, "GET /v0/tasks/ask-made-up/items": [], ...calls });
  await page.goto("/agents/ask-made-up");
}
