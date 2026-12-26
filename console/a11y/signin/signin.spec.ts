// The way in for everyone (E-1090): every page between an invitation and the
// apps, from a real identity with the cell's own realm and theme.
import { expect, test, type Page } from "@playwright/test";
import { calm, Found, gather, look, prepare, words, type Finding } from "@cell/ui/a11y";
import { FIRST, invite, mailTo, NAMELESS, PASSWORD, person } from "./identity";

const auth = (client = "a11y", more = "") => `/realms/cell/protocol/openid-connect/auth?client_id=${client}&redirect_uri=${encodeURIComponent(`${process.env.IDENTITY_URL}/back`)}&response_type=code&scope=openid+profile+email&state=x&code_challenge=E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM&code_challenge_method=S256${more}`;
/** Sends the form and waits for the page that comes back. */
const send = async (page: Page, press = () => page.locator("main [type=submit]:not([name^=cancel])").first().click()) => {
  await Promise.all([page.waitForEvent("framenavigated"), press()]);
  await page.waitForLoadState();
};
const enter = async (page: Page, who: Promise<{ username: string }>, client?: string, more?: string, password = PASSWORD) => {
  await page.goto(auth(client, more));
  await fill(page, who, password);
};
const fill = async (page: Page, who: Promise<{ username: string }>, password = PASSWORD) => {
  await page.fill("#username", (await who).username);
  await page.fill("#password", password);
  await send(page);
};
const forgot = async (page: Page, name?: string) => {
  await page.goto(auth());
  await page.locator("a[href*=reset-credentials]").click();
  if (name === undefined) return page.waitForLoadState();
  await page.fill("#username", name);
  await send(page);
};
const invited = async () => {
  const { username, id } = await person({ known: true, attributes: { "cell-inviter": "Anna Weber", "cell-inviter-company": "Bäckerei Krume" } });
  await invite(id);
  return mailTo(username);
};
const link = async (page: Page) => page.goto(/href="([^"]*action-token[^"]*)"/.exec(await invited())![1]!.replaceAll("&amp;", "&"));
const choose = async (page: Page, one: string, two = one) => {
  await page.fill("#password-new", one);
  await page.fill("#password-confirm", two);
  await send(page);
};

// Each way ends on the page it is named after, whose main field, button or words are the second part.
const WAYS: Record<string, [string, (page: Page) => Promise<unknown>]> = {
  "sign in": ["#kc-form-login", (p) => p.goto(auth())],
  "a wrong password": [".field-error", (p) => enter(p, Promise.resolve({ username: "nobody" }))],
  "a forgotten password": ["#kc-reset-password-form", (p) => forgot(p)],
  "a forgotten password, nobody named": [".field-error", (p) => forgot(p, "")],
  "a forgotten password, the mail is out": [".alert-success", (p) => forgot(p, "nobody")],
  "the link of an invitation": ["#kc-info-message a", link],
  "an invitation, a new password": ["#password-new", async (p) => (await link(p), send(p, () => p.locator("#kc-info-message a").click()))],
  "an invitation, all set": ["#kc-info-message a", async (p) => (await WAYS["an invitation, a new password"]![1](p), choose(p, "another short sentence"))],
  "a new password": ["#password-new", (p) => enter(p, person({ known: true, must: ["UPDATE_PASSWORD"] }))],
  "a new password that is too short": [".alert-error", async (p) => (await WAYS["a new password"]![1](p), choose(p, "short"))],
  "a new password of one's own accord": ["#logout-sessions", (p) => enter(p, person({ known: true }), "a11y", "&kc_action=UPDATE_PASSWORD")],
  "connect the phone": [".code.on", (p) => enter(p, person())],
  "connect the phone, a wrong code": [".field-error", async (p) => (await enter(p, person()), p.fill("#totp", "111111"), send(p))],
  "connect the phone with a key": ["#kc-totp-secret-key", async (p) => (await enter(p, person()), send(p, () => p.locator("#mode-manual").click()))],
  "the code": [".code.on", (p) => enter(p, person({ phones: [FIRST] }))],
  "a wrong code": [".field-error", async (p) => (await enter(p, person({ phones: [FIRST] })), send(p, () => p.fill("#otp", "111111")))],
  "the code of one of two phones": [".ways", (p) => enter(p, person({ phones: [FIRST, NAMELESS] }))],
  "what an assistant may do": ["#kc-oauth", (p) => enter(p, person({ known: true }), "cell-assistant-a11y")],
  "sign in to connect an assistant": ["main .rule", (p) => p.goto(auth("cell-assistant-a11y"))],
  "an address that leads nowhere": ["#kc-error-message", (p) => p.goto(auth("nobody-knows-this"))],
  "a page that is old": ["#loginContinueLink", async (p) => {
    await p.goto(auth());
    const old = await p.locator("#kc-form-login").getAttribute("action");
    await fill(p, person({ phones: [FIRST] }));
    await p.goto(old!);
  }],
  "a device": ["#device-user-code", (p) => p.goto("/realms/cell/device")],
  "sign out": ["#kc-logout", async (p) => (await enter(p, person({ known: true })), p.goto("/realms/cell/protocol/openid-connect/logout"))],
  "signed out": ["[data-page-id=login-info]", async (p) => (await WAYS["sign out"]![1](p), send(p))],
};

// The code is one field, so that phones and password managers know it. Its digits, its edge and
// where one is in it are drawn in the six places over it (login.code.js), which have an edge of their own.
const drawn = (f: Finding) => f.element.includes("div.code.on > input") && /^(color-contrast|field-unseen)$/.test(f.rule);

for (const [name, [there, way]] of Object.entries(WAYS))
  test(name, async ({ page, baseURL }, { project }) => {
    const { tone, lang } = project.metadata as { tone: string; lang: string }, phone = project.name === "phone";
    await page.context().addCookies([{ name: "cell_tone", value: tone, url: baseURL! }]);
    await prepare(page);
    await way(page);
    await page.locator(there).first().waitFor();
    await calm(page);
    const found = new Found(name);
    await look(page, found, { phone, lang });
    expect(gather(found.all().filter((f) => !drawn(f))).map(words)).toEqual([]);
  });

test("what is wrong is read out with the field one is in", async ({ page }) => {
  for (const [way, field] of [["a wrong password", "#password"], ["a new password that is too short", "#password-new"], ["a forgotten password, nobody named", "#username"]] as const) {
    await WAYS[way]![1](page);
    await expect(page.locator(field), way).toBeFocused();
    await expect(page.locator(field), way).toHaveAccessibleDescription(/\w+ \w+/);
  }
});

// What the cell adds to an assistant's name and says of its rights stood there in English once (E-1288).
test("an assistant asks in the person's language", async ({ page }, { project }) => {
  const de = project.metadata.lang === "de";
  await WAYS["what an assistant may do"]![1](page);
  await expect(page.locator("main")).toContainText(de ? "Darf Claude Code auf diesem Computer für dich handeln?" : "Let Claude Code on this computer act for you?");
  await expect(page.locator("#kc-oauth li").last()).toContainText(de ? "In deinem Namen mit der Plattform arbeiten, mit deinen Rechten" : "Work with the cell in your name, with your rights");
});

test("the mail of an invitation", async ({ page }, { project }) => {
  await prepare(page);
  const mail = await invited();
  await page.route("**/mail", (r) => r.fulfill({ contentType: "text/html; charset=utf-8", body: mail }));
  await page.goto("/mail");
  await expect(page).toHaveTitle(/Anna Weber/);
  const found = new Found("the mail of an invitation");
  await look(page, found, { phone: project.name === "phone", tab: false });
  // A mail stands in the page of a mail program, which has the landmarks.
  expect(gather(found.all().filter((f) => f.rule !== "landmark-one-main")).map(words)).toEqual([]);
});
