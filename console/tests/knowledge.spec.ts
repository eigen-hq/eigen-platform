import { expect, test } from "@playwright/test";
import { env, signIn, watchErrors } from "./helpers";

// A link the API takes but the browser cannot open (an IPv6 zone) shows as
// text, and a change of the title keeps it (E-147). In the list, which says
// the same as the cloud (E-468).
test("a person shares a link, changes the title and keeps the link", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  await page.addInitScript(() => localStorage.setItem("cell.knowledge", "list"));
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), "/knowledge");
  const ref = "https://[fe80::1%25en0]/";
  const title = `e2e link ${Date.now()}`;
  const drawer = page.getByRole("dialog", { name: /something|Change/ });
  const entry = page.getByRole("dialog", { name: "Entry" });

  await page.getByRole("button", { name: "Share something" }).click();
  await drawer.getByLabel("Title").fill(title);
  // A link is counted as sent, trimmed, and never cut short.
  const share = drawer.getByRole("button", { name: "Share", exact: true });
  await drawer.getByLabel("Link").fill(` https://example.com/${"a".repeat(2029)}`);
  await expect(drawer.getByText("At most 2,048 bytes; this has 2,049.")).toBeVisible();
  await expect(share).toBeDisabled();
  await drawer.getByLabel("Link").fill(ref);
  // A group narrows who reads it: Everyone is no longer picked.
  const everyone = drawer.getByLabel("Everyone in the cell");
  const group = drawer.locator("fieldset.who input").nth(1);
  await group.check();
  await expect(everyone).not.toBeChecked();
  await everyone.check();
  await expect(group).not.toBeChecked();
  await everyone.uncheck();
  await share.click();
  await expect(drawer).toHaveCount(0);

  // What one shared opens at once; its address keeps it.
  const shows = async (name: string) => {
    await expect(entry.getByRole("heading", { name, exact: true })).toBeVisible();
    await expect(entry.getByText(ref, { exact: true })).toBeVisible();
    await expect(entry.getByRole("link", { name: ref })).toHaveCount(0);
  };
  await shows(title);
  await entry.getByRole("button", { name: "Change" }).click();
  await drawer.getByLabel("Title").fill(`${title} changed`);
  await drawer.getByRole("button", { name: "Save the change" }).click();
  await expect(drawer).toHaveCount(0);
  await shows(`${title} changed`);
  await page.reload();
  await shows(`${title} changed`);

  await entry.getByRole("button", { name: "Delete" }).click();
  await entry.getByRole("button", { name: "Yes, delete for good" }).click();
  await expect(entry).toHaveCount(0);
  await expect(page.getByRole("button", { name: new RegExp(title) })).toHaveCount(0);
  expect(errors).toEqual([]);
});
