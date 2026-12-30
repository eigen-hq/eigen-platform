import { expect, test } from "./helpers";

// E-1740: "that page" was read as the console, whose address is never localhost.
test("the address from Microsoft: asked for once its tab is open, and pasting it is enough", async ({ page, context }) => {
  await context.addCookies([{ name: "mock-move", value: "link", url: test.info().project.use.baseURL! }]);
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await context.route("https://login.microsoftonline.com/**", (r) => r.fulfill({ body: "Microsoft" }));
  await page.goto("/move");
  const field = page.getByRole("textbox", { name: "The address of the error page" });
  await expect(page.getByRole("link", { name: "Open Microsoft" })).toBeVisible();
  await expect(field).toBeHidden();
  await page.getByRole("link", { name: "Open Microsoft" }).click();
  await page.bringToFront();
  await expect(field).toBeVisible();

  // The page asks how the move goes every few seconds: whoever comes back from Microsoft still finds the field, also after a reload.
  const round = () => page.waitForResponse((r) => r.url().endsWith("/v0/switchover") && r.request().method() === "GET", { timeout: 20_000 });
  for (let i = 0; i < 3; i++) await round();
  await page.waitForTimeout(500);
  await expect(field).toBeVisible({ timeout: 1000 });
  await page.reload();
  await expect(field).toBeVisible();

  // What is no such address stays in the field, for the person to see and change.
  await page.evaluate(() => navigator.clipboard.writeText("https://console.example.com/move"));
  await page.getByRole("button", { name: "Paste the address" }).click();
  await expect(field).toHaveValue("https://console.example.com/move");
  await expect(field).toBeFocused();
  await field.fill("");

  const sent = page.waitForRequest((r) => r.method() === "PUT" && r.url().endsWith("/v0/switchover/access"));
  await page.evaluate(() => navigator.clipboard.writeText("http://localhost/?code=abc&session_state=x"));
  await page.getByRole("button", { name: "Paste the address" }).click();
  expect((await sent).postDataJSON()).toEqual({ address: "http://localhost/?code=abc&session_state=x" });
});

test("the code at Microsoft: the word that the page waits stays while it asks", async ({ page, context }) => {
  await context.addCookies([{ name: "mock-move", value: "code", url: test.info().project.use.baseURL! }]);
  await context.route("https://login.microsoft.com/**", (r) => r.fulfill({ body: "Microsoft" }));
  await page.goto("/move");
  await page.getByRole("link", { name: "Copy it and open Microsoft" }).click();
  await page.bringToFront();
  const waits = page.getByText("I notice when you are signed in");
  await expect(waits).toBeVisible();
  for (let i = 0; i < 2; i++) await page.waitForResponse((r) => r.url().endsWith("/v0/switchover") && r.request().method() === "GET", { timeout: 20_000 });
  await page.waitForTimeout(500);
  await expect(waits).toBeVisible({ timeout: 1000 });
});

test("port 25 of the new server: asked, not called closed, before anything could try it", async ({ page }) => {
  await page.goto("/backups");
  await page.getByRole("button", { name: /^Move to a new server/ }).click();
  await page.getByRole("textbox", { name: "The new server's address" }).fill("203.0.113.77");
  await page.getByRole("button", { name: "Open port 25" }).click();
  await expect(page.getByText("Is port 25 open?")).toBeVisible();
  await expect(page.getByText("Port 25 is closed")).toHaveCount(0);
});
