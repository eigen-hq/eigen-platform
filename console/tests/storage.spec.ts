import { answers, expect, made, test } from "./helpers";

// The small ones that stand together on a disk are apps, what removed apps left and the assistants: each one counted there is in the list.
test("the smaller ones on a disk are all in their list, and what a removed app left can go from there", async ({ page }) => {
  const GB = 2 ** 30, node = { ...made.nodes.find((n) => n.ready)!, disk: 400 * GB, diskUsed: 200 * GB };
  await answers(page, {
    "GET /v0/nodes": [node],
    "GET /v0/storage": { measured: true, apps: made.apps.slice(0, 9).map((a, i) => ({ app: a.name, files: (i < 7 ? 20 - i : 0.3) * GB, database: 0 })), leftovers: [{ app: "survey", size: 0.2 * GB }], assistants: { on: [{ machine: node.name, bytes: 0.1 * GB }] } },
  });
  await page.goto("/storage");
  const few = page.getByRole("button", { name: /smaller ones/ });
  const n = Number((await few.innerText()).match(/(\d+) smaller/)![1]);
  await few.click();
  const sheet = page.getByRole("dialog");
  await expect(sheet.locator(".prow")).toHaveCount(n);
  await expect(sheet.getByText("Personal assistants")).toBeVisible();
  await sheet.getByRole("group", { name: "survey" }).getByRole("button", { name: "Delete" }).click();
  await expect(page.getByRole("button", { name: "Delete the data" })).toBeVisible();
});
