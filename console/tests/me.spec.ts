import { conversation, expect, test } from "./helpers";

test("light or dark stays as picked", async ({ page }) => {
  await page.goto("/me");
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
