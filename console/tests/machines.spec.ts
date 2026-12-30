import { answers, expect, made, seen, test } from "./helpers";

test("a machine that cannot join is refused with the reason", async ({ page }) => {
  await page.route("**/v0/nodes/joins", (route) => route.fulfill({ status: 409, json: { error: "This cell takes no more machines", code: "one-machine", detail: "It was set up to run on one machine only.", next: [] } }));
  await page.goto("/machines");
  await page.getByRole("button", { name: /^Add a machine/ }).click();
  await page.getByRole("dialog").getByRole("button", { name: "I have one" }).click();
  await expect(seen(page, "This cell takes no more machines").first()).toBeVisible();
});

// The key is asked for on the machine, so it stays out of the machine's history of commands (E-64).
test("the key to join comes apart from the command", async ({ page }) => {
  const command = "curl -fsSL https://api.cell.example/v0/nodes/join.sh | bash", key = `abcdef.${"x".repeat(16)}`;
  await answers(page, { "POST /v0/nodes/joins": { command, key, expiresAt: new Date(Date.now() + 3_600_000).toISOString() } });
  await page.goto("/machines");
  await page.getByRole("button", { name: /^Add a machine/ }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByRole("button", { name: "I have one" }).click();
  await expect(sheet.getByText(command, { exact: true })).toBeVisible();
  await expect(sheet.getByText(key, { exact: true })).toBeVisible();
  await expect(sheet.getByRole("button", { name: "Copy key" })).toBeVisible();
});

test("on a phone every machine says how full it is", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/machines");
  for (const n of made.nodes.filter((n) => n.ready)) await expect(page.locator("section.m, .other").filter({ has: page.getByText(n.name, { exact: true }) })).toContainText(/(Memory|Disk).* of .*[GT]B/);
});
