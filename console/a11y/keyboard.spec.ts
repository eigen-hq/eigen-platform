// What a person does without a mouse (E-591): the main tasks, and what opens
// over a page takes the keyboard, keeps it, and gives it back.
import { expect, test, type Locator, type Page } from "@playwright/test";
import { calm, Found, moving, visit } from "@cell/ui/a11y";
import { OPENED } from "./places";

/** Presses Tab until the keyboard is there; false when it never gets there. */
async function tabTo(page: Page, target: Locator) {
  await target.first().waitFor();
  for (let i = 0; i < 200; i++) {
    await page.keyboard.press("Tab");
    if (await target.evaluateAll((all) => all.includes(document.activeElement as HTMLElement))) return true;
  }
  return false;
}

test("Opening an app", async ({ page }, info) => {
  const found = new Found("Start");
  await visit(page, { name: "Start", path: "/" });
  const start = await page.title();
  for (const [name, link, at] of [["the way to Apps", page.locator('nav[aria-label=Main] a[href="/apps"]'), "/apps"], ["the way to an app", page.locator('main a[href="/apps/nextcloud"]'), "/apps/nextcloud"]] as const) {
    if (!(await tabTo(page, link))) {
      found.say("not-by-keyboard", name);
      break;
    }
    await page.keyboard.press("Enter");
    await page.waitForURL((u) => u.pathname === at);
    await page.waitForFunction(() => !document.querySelector("main [data-waiting]"));
    await calm(page);
  }
  if ((await page.title()) === start) found.say("same-title", `"${start}"`, true);
  await found.save(info);
});

test("Answering what waits", async ({ page, context, baseURL }, info) => {
  const found = new Found("Start");
  // A change and a request wait for a yes, nothing else (mock/state.ts).
  await context.addCookies([{ name: "mock-state", value: "need", url: baseURL! }]);
  await visit(page, { name: "Start", path: "/" });
  const yes = page.locator(".ctodos").getByRole("button", { name: "Yes, do it" });
  if (await tabTo(page, yes)) {
    await page.keyboard.press("Enter");
    await page.locator(".ctodos").getByText("Done", { exact: true }).waitFor();
    await calm(page);
    if (await page.evaluate(() => document.activeElement === document.body)) found.say("focus-lost", "after answering a to-do");
  } else found.say("not-by-keyboard", "the answer to a to-do");
  await found.save(info);
});

test("The first questions of the setup", async ({ page }, info) => {
  const found = new Found("Setup"), lost = () => page.evaluate(() => document.activeElement === document.body);
  await visit(page, { name: "Setup", path: "/setup#company" });
  const first = await page.title();
  await page.keyboard.type("A bakery that needs a calendar and a place for files.");
  await page.keyboard.press("Enter");
  // The new question has the keyboard, so it is read out.
  const next = page.getByRole("heading", { level: 1, name: /^This fits/ });
  await next.waitFor();
  await calm(page);
  if (!(await next.evaluate((e) => e === document.activeElement))) found.say("focus-lost", "after the first answer");
  if ((await page.title()) === first) found.say("same-title", `"${first}"`, true);
  for (const name of [/^Leave out/, /^Put back/]) {
    const button = page.getByRole("button", { name }).first();
    if (!(await tabTo(page, button))) found.say("not-by-keyboard", String(name));
    await page.keyboard.press("Enter");
    await calm(page);
    if (await lost()) found.say("focus-lost", `after ${name}`);
  }
  await found.save(info);
});

// What came of a press is said, and the keyboard stays where it was (E-1096).
const SAID: [what: string, path: string, press: (string | RegExp)[], said: RegExp][] = [
  ["Yes to a change", "/changes", ["Approve"], /I am on it\./],
  ["Not now", "/me", ["Not now"], /All right, not now\./],
  ["A tool loses its login", "/databases", ["Remove", "Close it"], /no longer gets in\./],
  ["A service goes off", "/machines#extras", ["Turn off", "Turn it off"], /It stops within a minute\./],
  ["An app of one's own goes", "/own", ["Remove", "Remove with its data"], /is gone, and its data too\./],
  ["A look from outside", "/addresses#outside", ["Check now"], /The internet (reaches|does not reach)/],
];
for (const [what, path, press, said] of SAID)
  test(`Said: ${what}`, async ({ page }, info) => {
    const found = new Found(what);
    await visit(page, { name: what, path });
    for (const name of press) await page.locator("main, [role=dialog]").getByRole("button", { name, exact: true }).first().press("Enter");
    await expect(page.locator("body > [role=status]")).toHaveText(said);
    if (await page.evaluate(() => document.activeElement === document.body)) found.say("focus-lost", "after the press");
    await found.save(info);
  });

// What opens over a page, not the next scene of one.
for (const place of OPENED.filter((p) => p.only !== "phone" && p.scope !== "main"))
  test(`By keyboard: ${place.name}`, async ({ page, context, baseURL }, info) => {
    const found = new Found(place.name), over = page.locator(place.scope!).first();
    if (place.cookie) await context.addCookies([{ ...place.cookie, url: baseURL! }]);
    await visit(page, place);
    const opener = (await place.opener!(page).elementHandle())!;
    const open = async () => {
      await opener.focus();
      await page.keyboard.press("Enter");
      await over.waitFor();
      await calm(page);
      const at = await over.evaluate((e) => e.contains(document.activeElement));
      if (!at) await over.evaluate((e) => e.querySelector<HTMLElement>("button, a[href], input")?.focus());
      return at;
    };
    const escape = async () => {
      await page.keyboard.press("Escape");
      return over.waitFor({ state: "hidden", timeout: 2000 }).then(() => true, () => false);
    };
    if (!(await open())) found.say("focus-stays-behind", "when it opens");
    if (!(await escape())) found.say("no-escape", "right after it opened");
    else {
      await calm(page);
      if (!(await opener.evaluate((e) => e === document.activeElement))) found.say("focus-lost", "when it closes");
      await open();
    }
    // Once around inside it. The conversation leaves the page in use; everything else lies over it.
    if (place.name !== "Talking to the agent") {
      const first = await over.evaluateHandle((e) => document.activeElement ?? e);
      for (let i = 0; i < 200; i++) {
        await page.keyboard.press("Tab");
        const on = await over.evaluate((box, first) => (document.activeElement === first ? "round" : box.contains(document.activeElement) ? "in" : "out"), first);
        if (on === "out") found.say("leaves-dialog", "with Tab");
        if (on !== "in" || i === 30) break; // far enough inside for what follows
      }
      if (!(await escape())) found.say("no-escape", "once Tab moved on inside it");
    }
    await found.save(info);
  });

test("The numbers of one day", async ({ page }, info) => {
  const found = new Found("Security");
  await visit(page, { name: "Security", path: "/security#sign-ins" });
  const days = page.getByRole("slider", { name: /^Sign-ins of the last/ }), line = page.locator(".lg .r", { hasText: "signed in" });
  if (await tabTo(page, days)) {
    const today = await line.innerText();
    await page.keyboard.press("ArrowLeft");
    if ((await line.innerText()) === today) found.say("not-by-keyboard", "the sign-ins of the day before");
  } else found.say("not-by-keyboard", "the days of the sign-ins");
  await found.save(info);
});

test("The agent's face", async ({ page }, info) => {
  const found = new Found("Start");
  // Opened without visit(), which shuts the eyes for the sake of the pictures.
  await page.goto("/");
  await page.waitForSelector("main [data-p=el]");
  await calm(page);
  const heights = await page.evaluate(
    () =>
      new Promise<number>((done) => {
        // It blinks every few seconds, when it does.
        const seen = new Set<string>(), eyes = [...document.querySelectorAll("main [data-p=el]")], until = performance.now() + 7000;
        const look = () => {
          eyes.forEach((e, i) => seen.add(`${i} ${e.getAttribute("height")}`));
          if (seen.size > eyes.length || performance.now() > until) done(seen.size - eyes.length);
          else requestAnimationFrame(look);
        };
        look();
      }),
  );
  if (heights) found.say("moves", "the agent's face blinks", true);
  await found.save(info);
});

// Proves that the check for stillness sees motion at all.
test("With motion, the map moves", async ({ page }, info) => {
  await page.emulateMedia({ reducedMotion: "no-preference" });
  const found = new Found("Map");
  await visit(page, { name: "Map", path: "/map" });
  expect(await moving(page), "nothing moves on the map: the check for stillness is blind").not.toHaveLength(0);
  await found.save(info);
});
