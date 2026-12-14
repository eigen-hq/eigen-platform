import { expect, test } from "@playwright/test";
import { env, signIn, watchErrors } from "./helpers";

// The auditor and the manager each see what their role reads, and every view
// they open loads without a refused call: a 403 shows up as a console error.
// Deciding as a manager is left to the API test (TestRoles), which sets up an
// app open only to the manager's department.
test("an auditor reads people and the audit log and changes nothing", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  await signIn(page, env("CONSOLE_AUDITOR_USER"), env("CONSOLE_ADMIN_PASSWORD"), "/audit");
  await expect(page.getByText("Who did what", { exact: true })).toBeVisible();
  // The run made the test accounts, so the record has entries.
  await expect(page.locator("button.prow").first()).toBeVisible();
  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: "Export as a table" }).click();
  expect((await download).suggestedFilename()).toMatch(/^audit-.+\.csv$/);

  // People are under Team in the sidebar, to read.
  await page.getByRole("navigation", { name: "Main" }).getByRole("link", { name: /^Team/ }).click();
  await expect(page).toHaveURL(/\/team$/);
  await expect(page.getByRole("heading", { level: 1 })).not.toHaveText(/^Looking at/);
  const main = page.getByRole("main");
  await expect(main.getByRole("button", { name: /^Invite someone/ })).toHaveCount(0);
  await expect(main.getByRole("button", { name: "New group" })).toHaveCount(0);

  // The role's line is on Start; Changes is a tab of Start.
  await page.getByRole("link", { name: "Back to Start" }).click();
  await expect(page.getByRole("status").filter({ hasText: /the audit log .*and change nothing/ })).toBeVisible();
  await page.getByRole("navigation", { name: "Start" }).getByRole("link", { name: "Changes" }).click();
  await expect(page.getByRole("group", { name: "Who made it" })).toBeVisible();
  for (const name of ["Yes", "No"]) await expect(main.getByRole("button", { name, exact: true })).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("a manager sees the cell and the changes, not people or the record", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  await signIn(page, env("CONSOLE_MANAGER_USER"), env("CONSOLE_ADMIN_PASSWORD"));
  await expect(page.getByRole("status").filter({ hasText: "apps open only to your departments" })).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).not.toHaveText(/^Looking at your cell/);
  const nav = page.getByRole("navigation", { name: "Main" });
  await expect(nav.getByRole("link", { name: /^Apps/ })).toBeVisible();
  for (const name of [/^Team/, /^Security/, /^AI/, /^Addresses/]) await expect(nav.getByRole("link", { name })).toHaveCount(0);
  await page.getByRole("navigation", { name: "Start" }).getByRole("link", { name: "Changes" }).click();
  await expect(page).toHaveURL(/\/changes$/);
  await expect(page.getByRole("group", { name: "Who made it" })).toBeVisible();
  expect(errors).toEqual([]);
});
