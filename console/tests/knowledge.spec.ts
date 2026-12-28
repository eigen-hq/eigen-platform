import { expect, test } from "./helpers";

// A link the API takes and a browser cannot open (an IPv6 zone) shows as text,
// and a change of the title keeps it (E-147).
test("what one shares keeps its link when only the title changes", async ({ page }) => {
  await page.goto("/knowledge");
  const ref = "https://[fe80::1%25en0]/", title = `A link ${Date.now()}`;
  const sheet = page.getByRole("dialog", { name: /something|Change/ });
  const entry = page.getByRole("complementary", { name: "The entry" });
  await page.getByRole("button", { name: "Share something", exact: true }).first().click();
  await sheet.getByLabel("Title").fill(title);
  // A link is counted as sent, trimmed, and never cut short.
  const share = sheet.getByRole("button", { name: "Share", exact: true });
  await sheet.getByLabel("Link").fill(` https://example.com/${"a".repeat(2029)}`);
  await expect(sheet.getByText("At most 2,048 bytes; this has 2,049.")).toBeVisible();
  await expect(share).toBeDisabled();
  await sheet.getByLabel("Link").fill(ref);
  // One group is not everyone (E-468).
  const everyone = sheet.getByLabel("Everyone in the cell"), group = sheet.getByRole("checkbox", { name: /^Engineering/ });
  await group.check();
  await expect(everyone).not.toBeChecked();
  await everyone.check();
  await expect(group).not.toBeChecked();
  await share.click();
  await expect(sheet).toHaveCount(0);

  const shows = async (name: string) => {
    await expect(entry.getByRole("heading", { name, exact: true })).toBeVisible();
    await expect(entry.getByText(ref, { exact: true })).toHaveCount(1);
    await expect(entry.getByRole("link", { name: ref })).toHaveCount(0);
  };
  await shows(title);
  await entry.getByRole("button", { name: "Change" }).click();
  await sheet.getByLabel("Title").fill(`${title} changed`);
  await sheet.getByRole("button", { name: "Save the change" }).click();
  await expect(sheet).toHaveCount(0);
  await shows(`${title} changed`);

  // It goes for good, and only after a second press.
  const gone = page.waitForRequest((r) => r.method() === "DELETE");
  await entry.getByRole("button", { name: "Delete", exact: true }).click();
  await entry.getByRole("button", { name: "Yes, delete for good" }).click();
  expect(new URL((await gone).url()).pathname).toMatch(/^\/v0\/context\/[^/]+$/);
  await expect(page.getByText(`${title} changed`)).toHaveCount(0);
});

// Before anybody shared a thing there is no space to draw, and a search still
// says what it found, or that it found nothing.
test("a search answers also while nothing is shared yet", async ({ page }) => {
  await page.route("**/v0/context/graph", (r) => r.fulfill({ json: { entries: [], links: [] } }));
  let hits: object[] = [];
  await page.route("**/v0/context?*", (r) => r.fulfill({ json: hits }));
  await page.goto("/knowledge");
  const search = page.getByRole("searchbox", { name: "Search the knowledge" });
  const found = page.getByRole("complementary", { name: "Found" });
  await search.fill("sick note");
  await expect(found.getByText("Nothing shared with you matches.")).toBeVisible();
  hits = [{ id: "7", title: "Guide: Restore a file", body: "", kind: "guide", owner: "platform", readers: ["*"], mine: false, createdAt: "2026-12-01T00:00:00Z", updatedAt: "2026-12-01T00:00:00Z" }];
  await search.fill("restore");
  await expect(found.getByRole("link", { name: /Restore a file/ })).toBeVisible();
});
