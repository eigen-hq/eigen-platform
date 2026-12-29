import { expect, test } from "./helpers";

// E-1740: "that page" was read as the console, whose address is never localhost.
test("the address from Microsoft: asked for once its tab is open, and pasting it is enough", async ({ page, context }) => {
  await context.addCookies([{ name: "mock-move", value: "link", url: test.info().project.use.baseURL! }]);
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await context.route("https://login.microsoftonline.com/**", (r) => r.fulfill({ body: "Microsoft" }));
  await page.goto("/move");
  const field = page.getByLabel("The address of the error page");
  await expect(page.getByRole("link", { name: "Open Microsoft" })).toBeVisible();
  await expect(field).toBeHidden();
  await page.getByRole("link", { name: "Open Microsoft" }).click();
  await page.bringToFront();
  await expect(field).toBeVisible();

  // What is no such address stays in the field, for the person to see.
  await page.evaluate(() => navigator.clipboard.writeText("https://console.example.com/move"));
  await page.getByRole("button", { name: "Paste the address" }).click();
  await expect(field).toHaveValue("https://console.example.com/move");
  await field.fill("");

  const sent = page.waitForRequest((r) => r.method() === "PUT" && r.url().endsWith("/v0/switchover/access"));
  await page.evaluate(() => navigator.clipboard.writeText("http://localhost/?code=abc&session_state=x"));
  await page.getByRole("button", { name: "Paste the address" }).click();
  expect((await sent).postDataJSON()).toEqual({ address: "http://localhost/?code=abc&session_state=x" });
});
