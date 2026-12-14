import { expect, test } from "@playwright/test";
import { env, signIn, watchErrors } from "./helpers";

// The Changes tab: what waits for a decision and this week's log. The local
// cell's changes differ from run to run, so the test works with whatever is
// there: with a waiting change it checks that Decline asks first, deciding
// nothing; with a logged one it exports the log and opens that change.
test("the admin sees the changes, filters them and opens one", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  // The old address of the change log leads to the Changes tab.
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), "/history");
  await expect(page).toHaveURL(/\/changes$/);
  await expect(page.getByRole("navigation", { name: "Start" }).getByRole("link", { name: "Changes" })).toHaveAttribute("aria-current", "page");
  const who = page.getByRole("group", { name: "Who made it" });
  await expect(who).toBeVisible();

  // A waiting change: Yes and No sit on its row; the plan, with Decline asking first, on its page.
  const yes = page.getByRole("button", { name: "Yes", exact: true });
  if ((await yes.count()) > 0) {
    await page.locator(".prow").filter({ has: yes }).first().getByRole("link").click();
    await expect(page).toHaveURL(/\/changes\/[a-z0-9-]+$/);
    const slip = page.getByRole("article");
    await slip.getByRole("button", { name: "Decline" }).click();
    await expect(slip.getByRole("button", { name: "Yes, decline" })).toBeVisible();
    await slip.getByRole("button", { name: "Keep it" }).click();
    await page.getByRole("link", { name: "All changes" }).click();
    await expect(page).toHaveURL(/\/changes$/);
  }

  await who.getByRole("button", { name: "Agents" }).click();
  await expect(who.getByRole("button", { name: "Agents" })).toHaveAttribute("aria-pressed", "true");
  await who.getByRole("button", { name: "All" }).click();

  const rows = page.locator('.rail a.nm[href^="/changes/"]');
  if ((await rows.count()) > 0) {
    const download = page.waitForEvent("download");
    await page.getByRole("button", { name: "Export as a record" }).click();
    expect((await download).suggestedFilename()).toMatch(/^changes-\d{4}-\d{2}-\d{2}\.csv$/);

    await rows.first().click();
    await expect(page).toHaveURL(/\/changes\/[a-z0-9-]+$/);
    await expect(page.getByText("Where it stands", { exact: true })).toBeVisible();
    await expect(page.getByText("Steps", { exact: true })).toBeVisible();
    await page.getByRole("link", { name: "All changes" }).click();
    await expect(page).toHaveURL(/\/changes$/);
  }
  expect(errors).toEqual([]);
});

test("the old approvals address leads to the Changes tab", async ({ page }) => {
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), "/approvals");
  await expect(page).toHaveURL(/\/changes$/);
  await expect(page.getByRole("group", { name: "Who made it" })).toBeVisible();
});
