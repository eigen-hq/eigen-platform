import { conversation, expect, made, test } from "./helpers";

test("a task that is stopped says who stopped it and offers no second stop", async ({ page }) => {
  await page.goto("/agents/ask-m3-disk-p9wn");
  await page.getByRole("button", { name: "Stop", exact: true }).click();
  await expect(page.getByText(/Stopped by (you|Anna Weber|anna)/).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Stop", exact: true })).toHaveCount(0);
});

test("a budget set in a conversation keeps the limits set since", async ({ page }) => {
  const budget = { ...made.modelsBudget, apps: {} as Record<string, number> };
  let sent: typeof budget | undefined;
  await conversation(page, { blocks: [{ id: "budget", component: "Budget" }] }, {
    "GET /v0/models/budget": () => budget,
    "GET /v0/models/spend": { currency: "EUR", timeZone: "UTC", thisMonth: [], lastMonth: [], models: [] },
    "PUT /v0/models/budget": (b: typeof budget) => ((sent = b), { ...budget, ...b }),
  });
  await page.getByRole("group", { name: "Budget a month" }).getByRole("button", { name: "More" }).click();
  budget.apps = { nextcloud: 5 };
  await page.getByRole("button", { name: "Apply" }).click();
  await expect.poll(() => sent?.apps).toEqual({ nextcloud: 5 });
});

test("access given in a conversation keeps what was set since, and never opens an app to everyone", async ({ page }) => {
  const app = { ...made.apps.find((a) => a.name === "bookstack")!, groups: ["engineering"] };
  let sent: string[] | undefined;
  await conversation(page, { blocks: [{ id: "finance", component: "Access", subject: "bookstack", group: "finance" }] }, {
    "GET /v0/apps/bookstack": () => app,
    "GET /v0/groups": made.groups,
    "PUT /v0/apps/bookstack/access": ({ groups }: { groups: string[] }) => {
      app.groups = sent = groups;
      return { ...made.changes[0]!, phase: "Running", approval: "auto" };
    },
  });
  const give = page.getByRole("button", { name: "Give access" });
  await expect(give).toBeVisible();
  app.groups = ["engineering", "sales"];
  await give.click();
  await expect.poll(() => sent).toEqual(["engineering", "sales", "finance"]);

  // Meanwhile the others were taken away: an app without a group is open to everyone.
  const back = page.getByRole("button", { name: "Take back" });
  await expect(back).toBeVisible();
  app.groups = ["finance"];
  await back.click();
  await expect(page.getByText(/^Finance is the only group/)).toBeVisible();
  expect(sent).toEqual(["engineering", "sales", "finance"]);
});

test("a tap on a choice leaves what one was writing", async ({ page }) => {
  let sent: { text: string } | undefined;
  await conversation(page, { followUps: ["Show me the log"] }, { "POST /v0/tasks/ask-made-up/reply": (b: { text: string }) => ((sent = b), {}) });
  const box = page.getByRole("textbox", { name: "Message to the agent" }).last();
  await box.fill("And what about Mira");
  await page.getByRole("button", { name: "Show me the log" }).click();
  await expect.poll(() => sent?.text).toBe("Show me the log");
  await expect(box).toHaveValue("And what about Mira");
});
