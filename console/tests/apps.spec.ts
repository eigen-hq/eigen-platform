import { expect, test } from "@playwright/test";
import { answers, env, made, signIn, watchErrors } from "./helpers";

// The apps of the cell and one app on its own page. Which apps the local
// cell runs differs, so the test opens whichever comes first.
test("the admin sees the apps and one app on its page", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), "/apps");
  await expect(page.getByRole("heading", { level: 1 })).not.toHaveText(/^Looking at/);
  await expect(page.getByRole("link", { name: /^New app/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Your own app/ })).toBeVisible();

  const apps = page.locator('a.ov[href^="/apps/"]');
  if ((await apps.count()) > 0) {
    await apps.first().click();
    await expect(page).toHaveURL(/\/apps\/[a-z0-9-]+$/);
    await expect(page.getByText("Who can use it")).toBeVisible();
    await expect(page.getByText("Version and updates", { exact: true })).toBeVisible();
    // A new version is asked for like any change; the form opens in a sheet.
    await page.getByRole("button", { name: "Choose ›" }).click();
    const sheet = page.getByRole("dialog", { name: /^Update / });
    await expect(sheet.getByLabel("New version")).toBeVisible();
    await sheet.getByLabel("New version").fill("");
    await expect(sheet.getByRole("button", { name: "Ask for the update" })).toBeDisabled();
    await sheet.getByRole("button", { name: "Close" }).click();
    await expect(sheet).toHaveCount(0);
    // A container opens over the page with its log, followed live.
    const log = page.getByRole("button", { name: "Log ›" });
    if ((await log.count()) > 0) {
      await log.first().click();
      const panel = page.getByRole("dialog");
      await expect(panel.getByRole("log")).toBeVisible();
      await panel.getByRole("button", { name: "Close" }).click();
      await expect(panel).toHaveCount(0);
    }
    // Restarting and removing ask first.
    await page.getByRole("button", { name: "Restart", exact: true }).click();
    await expect(page.getByRole("button", { name: "Yes, restart" })).toBeVisible();
    await page.getByRole("button", { name: "Cancel" }).click();
    await page.getByRole("button", { name: "Remove", exact: true }).last().click();
    await expect(page.getByRole("button", { name: /^Yes, remove/ })).toBeVisible();
    await page.getByRole("button", { name: "Cancel" }).click();
    await page.getByRole("navigation", { name: "Apps" }).getByRole("link", { name: "Your apps" }).click();
    await expect(page).toHaveURL(/\/apps$/);
  }
  expect(errors).toEqual([]);
});

// The box for an app of one's own needs something to read; nothing is sent before that.
test("the deploy box needs a link, files or a Compose file", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), "/apps");
  await page.getByRole("button", { name: /^Your own app/ }).click();
  const sheet = page.getByRole("dialog", { name: "Bring your own app" });
  // It finds an app by its name, also while the field is empty (E-319), and reads a file.
  const submit = sheet.getByRole("button", { name: /^(Find|Read) it$/ });
  await expect(submit).toBeDisabled();
  await sheet.getByRole("button", { name: "A file" }).click();
  await sheet.getByLabel("Its text").fill("services:\n  wiki:\n    image: ghcr.io/requarks/wiki:2.5\n");
  await expect(submit).toBeEnabled();
  expect(errors).toEqual([]);
});

test("the last seven days are read again after they could not be", async ({ page }) => {
  let away = true;
  await answers(page, {
    "GET /v0/apps": [made.apps.find((a) => a.name === "bookstack")!],
    "GET /v0/apps/bookstack/usage": () => (away ? undefined : { step: 3600, points: [] }),
  });
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), "/apps");
  const missed = page.locator("p.missed").filter({ hasText: "the last seven days" });
  await expect(missed).toBeVisible();
  away = false;
  await missed.getByRole("button", { name: "Try again" }).click();
  await expect(missed).toHaveCount(0, { timeout: 5000 });
});

test("an app that was cut off leads to its backups", async ({ page }) => {
  const alert = made.sensor.alerts.find((x) => x.state === "cut")!;
  const app = { ...made.apps.find((a) => a.name === alert.app)!, lastBackup: { name: "nightly", at: new Date().toISOString() } };
  await answers(page, {
    "GET /v0/apps": [app],
    [`GET /v0/apps/${app.name}`]: app,
    [`GET /v0/apps/${app.name}/backups`]: made.backups.slice(0, 1).map((b) => ({ ...b, app: app.name })),
    "GET /v0/alerts": { ...made.sensor, alerts: [alert] },
    [`GET /v0/alerts/${alert.name}`]: { alert, others: [] },
  });
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), `/malware/${alert.name}`);
  await page.getByRole("link", { name: "Restore a backup" }).click();
  await expect(page.getByRole("dialog", { name: /backups/i })).toBeVisible();
});
