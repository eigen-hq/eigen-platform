import { answers, expect, made, test } from "./helpers";

test("the box for an app of one's own starts once there is something to read", async ({ page }) => {
  await page.goto("/apps");
  await page.getByRole("button", { name: "Your own app" }).click();
  const sheet = page.getByRole("dialog", { name: "Bring your own app" });
  await expect(sheet.getByRole("button", { name: "Find it" })).toBeDisabled();
  await sheet.getByRole("button", { name: "A Compose file" }).click();
  const read = sheet.getByRole("button", { name: "Read it" });
  await expect(read).toBeDisabled();
  await sheet.getByLabel("Its text").fill("services:\n  wiki:\n    image: ghcr.io/requarks/wiki:2.5\n");
  await expect(read).toBeEnabled();
});

test("the last seven days are read again after they could not be", async ({ page }) => {
  let away = true;
  await answers(page, {
    "GET /v0/apps": [made.apps.find((a) => a.name === "bookstack")!],
    "GET /v0/apps/bookstack/usage": () => (away ? undefined : { step: 3600, points: [] }),
  });
  await page.goto("/apps");
  const missed = page.locator("p.missed").filter({ hasText: "the last seven days" });
  await expect(missed).toBeVisible();
  away = false;
  await missed.getByRole("button", { name: "Try again" }).click();
  await expect(missed).toHaveCount(0, { timeout: 5000 });
});

test("an app that was disconnected leads to its backups", async ({ page }) => {
  const alert = made.sensor.alerts.find((x) => x.state === "cut")!;
  const app = { ...made.apps.find((a) => a.name === alert.app)!, lastBackup: { name: "nightly", at: new Date().toISOString() } };
  await answers(page, {
    "GET /v0/apps": [app],
    [`GET /v0/apps/${app.name}`]: app,
    [`GET /v0/apps/${app.name}/backups`]: made.backups.slice(0, 1).map((b) => ({ ...b, app: app.name })),
    "GET /v0/alerts": { ...made.sensor, alerts: [alert] },
    [`GET /v0/alerts/${alert.name}`]: { alert, others: [] },
  });
  await page.goto(`/malware/${alert.name}`);
  await page.getByRole("link", { name: "Restore a backup" }).click();
  await expect(page.getByRole("dialog", { name: /backups/i })).toBeVisible();
});

test("a paused app that starts again says so until it is up", async ({ page }) => {
  const app = { ...made.apps.find((a) => a.phase === "Paused")! };
  const asked = { ...made.changes.find((c) => c.app === app.name && "paused" in Object(c.patch))!, phase: "Running", finishedAt: null };
  let now: Record<string, unknown>[] = [];
  await answers(page, {
    "GET /v0/apps": () => [now[0]],
    [`GET /v0/apps/${app.name}`]: () => now[0],
    "GET /v0/changes": () => now.slice(1),
  });
  const { paused: _, ...running } = app;
  for (const [is, paused, title, says] of [
    [app, false, "Start it again", "It starts in a moment"],
    [{ ...running, phase: "Progressing" }, false, "Start it again", "It starts in a moment"],
    [{ ...running, phase: "Ready" }, true, "Pause it", "A pause is on its way"],
    [app, true, "Pause it", "A pause is on its way"],
  ] as const) {
    now = [is, { ...asked, patch: { paused } }];
    await page.goto(`/apps/${app.name}`);
    await expect(page.getByRole("group", { name: title })).toContainText(says);
  }
});

test("an app that is being set up does not say that it runs", async ({ page }) => {
  const app = { ...made.apps.find((a) => a.name === "bookstack")!, phase: "Installing", runningVersion: "" };
  await answers(page, { "GET /v0/apps": [app], [`GET /v0/apps/${app.name}`]: app, "GET /v0/changes": [] });
  await page.goto(`/apps/${app.name}`);
  const version = page.locator("section").filter({ has: page.getByRole("heading", { name: "Version" }) });
  await expect(version).toContainText("It is being set up");
  await expect(version).toContainText("coming now");
  await expect(version).not.toContainText(/Runs|newest/);
});

test("why a restore test could not run ends with one full stop", async ({ page }) => {
  const app = made.apps.find((a) => a.name === "bookstack")!;
  await answers(page, { "GET /v0/apps": [{ ...app, restoreTestHeld: { ...app.restoreTestHeld!, message: "there is no room for a copy of it right now. It needs 2 GB of memory, and 909 MB is free." } }] });
  await page.goto("/backups#tests");
  await expect(page.getByText("and 909 MB is free. I try again in a day.")).toBeVisible();
});

test("the installs count the apps there are and call them by their title", async ({ page }) => {
  const polls = made.deploys.find((d) => d.name === "polls-h2v7")!, gone = made.deploys.find((d) => d.name === "outline-r5t1")!, moving = made.deploys.find((d) => d.name === "survey-n5c2")!;
  await answers(page, {
    "GET /v0/deploys": [{ ...moving, manifest: { title: "Survey Trial" } }, polls, gone],
    "GET /v0/apps": made.apps.map((a) => (a.name === "outline" ? { ...a, uid: "installed-anew" } : a)),
  });
  await page.goto("/deploys");
  const arrived = page.locator("section", { has: page.getByRole("heading", { name: "Arrived" }) });
  await expect(arrived).toContainText("1 app");
  await expect(arrived.locator(`a[href="/deploys/${polls.name}"]`)).toBeVisible();
  await expect(page.getByRole("button", { name: /Survey Trial/ })).toBeVisible();
  await expect(page.locator(`a[href="/deploys/${gone.name}"]`)).toHaveCount(0);
});
