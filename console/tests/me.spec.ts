import { answers, conversation, expect, made, test } from "./helpers";

test("light or dark stays as picked", async ({ page }) => {
  await page.goto("/me#look");
  const tone = () => page.evaluate(() => document.documentElement.dataset.tone);
  const before = await tone();
  await page.getByRole("group", { name: "Light or dark" }).getByRole("button", { name: before === "night" ? "Light" : "Dark" }).click();
  await expect.poll(tone).not.toBe(before);
  await page.reload();
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  expect(await tone()).not.toBe(before);
});

test("the agent's link to a new password starts it", async ({ page, baseURL }) => {
  await conversation(page, { summary: `You choose a new password yourself: ${baseURL}/me?change=password` });
  let asked = "";
  await page.route(/kc_action=/, (route) => ((asked = route.request().url()), route.fulfill({ body: "the sign-in page" })));
  await page.getByRole("link", { name: /change=password$/ }).first().click();
  await expect.poll(() => asked).toContain("kc_action=UPDATE_PASSWORD");
});

test("a forgotten note goes for good, and only after a second press", async ({ page }) => {
  const text = "The printer is on the second floor.";
  let notes = [{ ...made.notes.find((n) => n.scope.kind === "cell")!, id: "n-made-up", text, retiredAt: new Date().toISOString(), retiredBy: "anna" }];
  await answers(page, { "GET /v0/notes": () => notes, "POST /v0/notes/n-made-up/purge": () => ((notes = []), {}) });
  await page.goto("/me");
  await page.getByRole("button", { name: "Every note of the cell" }).click();
  const sheet = page.getByRole("dialog", { name: "Every note of the cell" });
  await sheet.getByText("1 forgotten, kept 30 days").click();
  await sheet.getByRole("button", { name: text }).click();
  await sheet.getByRole("button", { name: "Delete for good" }).click();
  expect(notes).toHaveLength(1);
  await sheet.getByRole("button", { name: "Yes, delete for good" }).click();
  await expect(sheet.getByText(text)).toHaveCount(0);
  expect(notes).toHaveLength(0);
});
