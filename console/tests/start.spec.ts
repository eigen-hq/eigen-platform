import { expect, test } from "@playwright/test";
import { env, signIn, watchErrors } from "./helpers";

// Start (E-552): the one answer to whether all is well, a tile per area that
// opens its detail one click deeper, and from there the area's page.
test("start answers whether all is well and opens each area", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"));
  await page.waitForURL(`${baseURL}/`);
  await expect(page.getByRole("heading", { level: 1 })).not.toHaveText(/^Looking at your cell/);
  await expect(page.getByRole("navigation", { name: "Start" }).getByRole("link", { name: "Overview" })).toHaveAttribute("aria-current", "page");
  for (const name of [/^Apps:/, /^Backups:/, /^Security:/, /^Team:/, /^Storage:/, /^Changes:/]) {
    await expect(page.getByRole("button", { name })).toBeVisible();
  }
  await page.getByRole("button", { name: /^Changes:/ }).click();
  const sheet = page.getByRole("dialog", { name: "Changes" });
  await expect(sheet).toBeVisible();
  await sheet.getByRole("link", { name: "Open page ›" }).click();
  await expect(page).toHaveURL(/\/changes$/);
  expect(errors).toEqual([]);
});

// A yes on Start names the app as the person saw it (E-247), and the card
// then says what happens instead of asking again.
test("yes on a waiting change approves it as seen", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  const change = {
    name: "cr-a", app: "notes", action: "update", requester: { kind: "Agent", name: "ops" }, reason: "a newer version", risk: "low",
    patch: { version: "2" }, approval: { required: true, at: null }, phase: "WaitingForApproval", revision: "r7",
    createdAt: new Date().toISOString(), startedAt: null, finishedAt: null, mayDecide: true, checks: [],
  };
  await page.route("**/v0/changes", (route) => route.fulfill({ json: [change] }));
  let sent: unknown;
  await page.route("**/v0/changes/cr-a/approve", async (route) => {
    sent = route.request().postDataJSON();
    await route.fulfill({ json: { ...change, phase: "Pending" } });
  });
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"));
  await expect(page.getByText("a newer version")).toBeVisible();
  await page.getByRole("button", { name: "Yes", exact: true }).click();
  await expect(page.getByText(/on its way/)).toBeVisible();
  expect(sent).toEqual({ revision: "r7" });
  expect(errors).toEqual([]);
});
