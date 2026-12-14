import { expect, test } from "@playwright/test";
import { env, signIn, watchErrors } from "./helpers";

// A viewer sees the state of the cell only (E-63). Every view a viewer can
// open loads without a refused call: a 403 shows up as a console error.
test("a viewer sees the state of the cell and nothing of people, agents or app internals", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  await signIn(page, env("CONSOLE_VIEWER_USER"), env("CONSOLE_ADMIN_PASSWORD"));
  await expect(page.getByRole("status").filter({ hasText: "You see the state of the cell" })).toBeVisible();
  const nav = page.getByRole("navigation", { name: "Main" });
  for (const name of [/^Team/, /^Security/, /^AI/, /^Addresses/]) await expect(nav.getByRole("link", { name })).toHaveCount(0);
  // Only admins hand the agent a task.
  await expect(page.getByRole("button", { name: "Ask the agent" })).toHaveCount(0);
  // Viewers read no people: Start shows apps, not who can open them.
  await expect(page.getByRole("button", { name: /^Apps:/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Storage:/ })).toBeVisible();
  await expect(page.getByRole("button", { name: /^Team:/ })).toHaveCount(0);

  // No action a viewer cannot perform shows up (the API refuses every write
  // of a viewer). Each view first shows something it renders only once its
  // data arrived, so an absent button is not just a view still loading.
  const main = page.getByRole("main");
  const none = async (...names: (string | RegExp)[]) => {
    for (const name of names) await expect(main.getByRole("button", { name, exact: true })).toHaveCount(0);
  };
  await none("Yes", "No");
  const side = (link: RegExp) => nav.getByRole("link", { name: link }).click();
  const tab = (area: string, name: string) => page.getByRole("navigation", { name: area }).getByRole("link", { name }).click();
  // [address, how to get there, what shows once loaded, check]
  const views: [string, () => Promise<void>, () => Promise<void>, () => Promise<void>][] = [
    ["/changes", () => tab("Start", "Changes"), () => expect(page.getByRole("group", { name: "Who made it" })).toBeVisible(), () => none("Yes", "No")],
    ["/machines", async () => (await side(/^Storage/), await tab("Storage", "Machines")), () => expect(page.getByText("Health and failure", { exact: true })).toBeVisible(), () => none(/^Add a machine/)],
    ["/backups", () => side(/^Backups/), () => expect(page.getByText("Copies", { exact: true })).toBeVisible(), () => none(/^Set a target|^Check the target|^Export now/)],
    ["/apps", () => side(/^Apps/), () => expect(page.getByRole("heading", { level: 1 })).not.toHaveText(/^Looking at/), () => none(/^New app/, /^Your own app/)],
  ];
  for (const [path, go, loaded, check] of views) {
    await go();
    await expect(page).toHaveURL(new RegExp(`${path}$`));
    await loaded();
    await check();
  }
  const apps = page.locator('a.ov[href^="/apps/"]');
  if ((await apps.count()) > 0) {
    await apps.first().click();
    await expect(page.getByText("Who can use it")).toBeVisible();
    // Reading is all a viewer can do on an app's page: no container log,
    // change, backup, restore, diagnosis or removal.
    await expect(page.getByText("What runs inside", { exact: true })).toHaveCount(0);
    await none(/^(Restart|Remove|Choose|Back up now|Update|Let Ops)/);
  }
  // A typed address of a page for others shows nothing of it, and says whose it is.
  await page.goto("/organization");
  await expect(page.getByRole("heading", { name: "This page is for admins and auditors." })).toBeVisible();
  expect(errors).toEqual([]);
});
