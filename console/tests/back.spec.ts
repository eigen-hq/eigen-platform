import { answers, expect, test } from "./helpers";

// Back closes what lies over the page before it leaves the page: the button, the swipe and the key alike.
test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

const path = (page: import("@playwright/test").Page) => page.evaluate(() => location.pathname);
const sheet = (page: import("@playwright/test").Page) => page.locator("[data-sheet]");

test("back closes the sheet, then leaves the page", async ({ page }) => {
  await page.goto("/apps");
  await page.getByRole("navigation").getByRole("link", { name: "Team" }).click();
  await expect.poll(() => path(page)).toBe("/team");
  const line = page.locator(".taplist button:not(.who)").last();
  await line.click();
  await expect(sheet(page)).toBeVisible();
  await page.goBack();
  await expect(sheet(page)).toHaveCount(0);
  expect(await path(page)).toBe("/team");

  // Closed another way, it leaves nothing behind in the history.
  await line.click();
  await sheet(page).getByRole("button", { name: "Close" }).click();
  await expect(sheet(page)).toHaveCount(0);

  // A person has an address of their own, and closing it is not a page to go back to.
  await page.locator(".taplist .who").first().click();
  await expect.poll(() => path(page)).toMatch(/^\/team\/./);
  await sheet(page).getByRole("button", { name: "Close" }).click();
  await expect.poll(() => path(page)).toBe("/team");
  await page.locator(".taplist .who").first().click();
  await expect(sheet(page)).toBeVisible();
  await page.goBack();
  await expect(sheet(page)).toHaveCount(0);
  await expect.poll(() => path(page)).toBe("/team");
  await page.goBack();
  await expect.poll(() => path(page)).toBe("/apps");
});

test("a sheet that leads to a page gives its place to it", async ({ page }) => {
  await page.goto("/backups");
  await page.getByRole("button", { name: /^Restore something/ }).first().click();
  await sheet(page).getByRole("link", { name: /In the guide/ }).click();
  await expect.poll(() => path(page)).toBe("/guide/restore");
  await page.goBack();
  await expect.poll(() => path(page)).toBe("/backups");
  await expect(sheet(page)).toHaveCount(0);
  await page.goForward();
  await expect.poll(() => path(page)).toBe("/guide/restore");
});

test("back closes the conversation and the search", async ({ page }) => {
  await page.goto("/apps");
  for (const [open, name] of [[/^Ask the agent/, "Conversation with the agent"], [/^Search/, "Search"]] as const) {
    await page.getByRole("button", { name: open }).first().click();
    await expect(page.getByRole("dialog", { name })).toBeVisible();
    await page.goBack();
    await expect(page.getByRole("dialog", { name })).toHaveCount(0);
    expect(await path(page)).toBe("/apps");
  }
});

test("a sheet opened by its address closes at once, and opens again by the same link", async ({ page }) => {
  await page.goto("/agents");
  const link = page.locator('a[href="#may"]').first();
  for (let i = 0; i < 2; i++) {
    await link.click();
    await expect(sheet(page)).toBeVisible();
    await sheet(page).getByRole("button", { name: "Close" }).click();
    await page.waitForTimeout(400); // it came back a moment later
    await expect(sheet(page)).toHaveCount(0);
  }
  await page.goto("/storage#clean");
  await expect(sheet(page)).toBeVisible();
  await sheet(page).getByRole("button", { name: "Close" }).click();
  await page.waitForTimeout(400);
  await expect(sheet(page)).toHaveCount(0);
});

test("the strip's Back stays in the console after the browser's", async ({ page }) => {
  await page.goto("/security");
  await page.getByRole("navigation").getByRole("link", { name: "Team" }).click();
  await expect.poll(() => path(page)).toBe("/team");
  await page.goBack();
  await expect.poll(() => path(page)).toBe("/security");
  await page.getByRole("button", { name: /^Back/ }).first().click();
  await expect.poll(() => path(page)).toBe("/all");
});

test("what opens right after another closed has its own step back", async ({ page }) => {
  await page.goto("/apps");
  const search = page.getByRole("button", { name: /^Search/ }).first();
  await search.click();
  await expect(page.getByRole("dialog", { name: "Search" })).toBeVisible();
  // Closed and opened again before the browser took its step back.
  await search.evaluate(async (open: HTMLElement) => {
    dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    document.activeElement?.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
    await new Promise((r) => setTimeout(r));
    open.click();
  });
  await expect(page.getByRole("dialog", { name: "Search" })).toBeVisible();
  await page.waitForTimeout(300);
  await page.goBack();
  await expect(page.getByRole("dialog", { name: "Search" })).toHaveCount(0);
  expect(await path(page)).toBe("/apps");
});

// Bringing a cell here and the emergency sheet are for a cell without a backup most of all.
test("a new cell without a backup reaches what brings another one here", async ({ page }) => {
  await answers(page, { "GET /v0/backups": [] });
  await page.goto("/backups");
  await page.getByRole("button", { name: /^Restore something/ }).first().click();
  await sheet(page).getByRole("button", { name: /^Everything/ }).click();
  await sheet(page).getByRole("button", { name: "Move or bring a cell here" }).click();
  await expect(sheet(page).getByRole("heading", { name: "Bring a cell here", exact: true })).toBeVisible();
});
