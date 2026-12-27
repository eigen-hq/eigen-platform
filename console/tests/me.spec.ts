import { expect, test } from "@playwright/test";
import { conversation, env, signIn, watchErrors } from "./helpers";

// Settings (/me): the light or dark switch flips the page and keeps the pick
// (E-552), and the agents' notes are kept, forgotten, brought back and, from
// the list of the whole cell, deleted for good (E-105).
test("the admin switches light and dark, and the pick stays", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  const user = env("CONSOLE_ADMIN_USER");
  await signIn(page, user, env("CONSOLE_ADMIN_PASSWORD"), "/me");
  const mode = page.getByRole("group", { name: "Light or dark" });
  const before = await page.evaluate(() => getComputedStyle(document.body).color);
  const tone = await page.evaluate(() => document.documentElement.dataset.tone);
  await mode.getByRole("button", { name: tone === "night" ? "Light" : "Dark" }).click();
  await expect.poll(() => page.evaluate(() => getComputedStyle(document.body).color)).not.toBe(before);
  await page.reload();
  await expect(page.getByRole("link", { name: `Settings of ${user}` })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.dataset.tone)).not.toBe(tone);
  expect(errors).toEqual([]);
});

test("the admin keeps, forgets, restores and deletes a note", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  const text = `Console test ${Date.now()}: backups go to the office NAS.`;
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), "/me");
  const keep = page.locator("section.keep");
  await keep.getByRole("group", { name: "What it is" }).getByRole("button", { name: "A rule" }).click();
  await keep.getByRole("textbox", { name: "What I should remember" }).fill(text);
  await keep.getByRole("button", { name: "Remember it" }).click();
  await expect(page.getByText(text, { exact: true })).toBeVisible();

  const note = page.locator(".mz").filter({ hasText: text });
  await note.getByRole("button", { name: `Forget: ${text}` }).click();
  await expect(note.getByRole("button", { name: "Bring back" })).toBeVisible();
  await note.getByRole("button", { name: "Bring back" }).click();
  await expect(note.getByRole("button", { name: `Forget: ${text}` })).toBeVisible();
  await note.getByRole("button", { name: `Forget: ${text}` }).click();
  await expect(note.getByRole("button", { name: "Bring back" })).toBeVisible();

  // Deleting for good is in the list of every note of the cell.
  await page.getByRole("button", { name: "Every note of the cell ›" }).click();
  const sheet = page.getByRole("dialog", { name: "Every note of the cell" });
  const scope = sheet.locator(".scope").filter({ hasText: text });
  await scope.locator("details summary").click();
  // Other forgotten notes of the cell sit beside it: only this note's row.
  const row = scope.locator(".notes.old > li").filter({ hasText: text });
  await row.getByRole("button", { name: "Delete for good", exact: true }).click();
  await row.getByRole("button", { name: "Yes, delete for good" }).click();
  await expect(sheet.getByText(text)).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("the agent's link to a new password starts it", async ({ page, baseURL }) => {
  await conversation(page, { summary: `You choose a new password yourself: ${baseURL}/me?change=password` });
  let asked = "";
  await page.route(/kc_action=/, (route) => ((asked = route.request().url()), route.fulfill({ body: "the sign-in page" })));
  await page.getByRole("link", { name: /change=password$/ }).first().click();
  await expect.poll(() => asked).toContain("kc_action=UPDATE_PASSWORD");
});
