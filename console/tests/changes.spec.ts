import { answers, expect, made, test } from "./helpers";

// Where the change log and the approvals stood before, people's mails and bookmarks still lead.
test("the old addresses of changes and approvals lead to Changes", async ({ page }) => {
  for (const old of ["/history", "/approvals"]) {
    await page.goto(old);
    await expect(page).toHaveURL(/\/changes$/);
    await expect(page.getByRole("group", { name: "Who made it" })).toBeVisible();
  }
});

test("a no to a change asks once more and takes a reason along, and Keep it leaves it waiting", async ({ page }) => {
  await page.goto("/changes/paperless-nas-7h3c");
  await page.getByRole("button", { name: "Decline", exact: true }).click();
  await expect(page.getByRole("textbox", { name: /^Why, optional/ })).toBeVisible();
  await page.getByRole("button", { name: "Keep it" }).click();
  await expect(page.getByRole("button", { name: "Approve", exact: true })).toBeVisible();
});

test("the changes narrow to who made them and go out as a table", async ({ page }) => {
  await page.goto("/changes");
  const who = page.getByRole("group", { name: "Who made it" });
  await who.getByRole("button", { name: "Agents" }).click();
  await expect(who.getByRole("button", { name: "Agents" })).toHaveAttribute("aria-pressed", "true");
  const file = page.waitForEvent("download");
  await page.getByRole("button", { name: "Export as a record" }).click();
  expect((await file).suggestedFilename()).toMatch(/^changes-\d{4}-\d{2}-\d{2}\.csv$/);
});

// What became another change meanwhile asks again (E-247), on its own page and in the list.
test("a yes is for the change as it was seen", async ({ page }) => {
  const change = { ...made.changes.find((c) => c.phase === "WaitingForApproval")!, name: "made-up", revision: "r7", mayDecide: true };
  let sent: unknown;
  await answers(page, {
    "GET /v0/changes": [change],
    "GET /v0/changes/made-up": change,
    "POST /v0/changes/made-up/approve": (body: unknown) => ((sent = body), { ...change, phase: "Pending" }),
  });
  for (const at of ["/changes/made-up", "/changes"]) {
    sent = undefined;
    await page.goto(at);
    await page.getByRole("button", { name: "Approve", exact: true }).click();
    await expect.poll(() => sent, at).toEqual({ revision: "r7" });
  }
});
