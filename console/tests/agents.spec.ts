import { expect, test } from "@playwright/test";
import { conversation, env, made, signIn, watchErrors } from "./helpers";

// The agents, their work and one task with every step. The local cell may
// have no tasks yet; with one, the test opens its page from the work list
// and closes it again.
test("the admin sees the agents and the work and opens a task", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), "/agents");
  await expect(page.getByRole("navigation", { name: "AI" }).getByRole("link", { name: "Agents" })).toHaveAttribute("aria-current", "page");
  await expect(page.getByText("Their work", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: /agent: open\b/ }).first()).toBeVisible();
  await expect(page.getByRole("textbox", { name: "Something for the agents?" })).toBeVisible();

  const tasks = page.locator('a.prow[href^="/agents/"]');
  if ((await tasks.count()) > 0) {
    await tasks.first().click();
    await expect(page).toHaveURL(/\/agents\/[a-z0-9-]+$/);
    const sheet = page.getByRole("dialog");
    // The page opens at Summary; Evidence adds every step, Raw the
    // conversation (E-107), and the pick stays for the next task.
    const depth = sheet.getByRole("group", { name: "Depth" });
    await expect(depth.getByRole("button", { name: "Summary" })).toHaveAttribute("aria-pressed", "true");
    await expect(sheet.getByRole("heading", { name: /^Every step/ })).toHaveCount(0);
    await depth.getByRole("button", { name: "Evidence" }).click();
    await expect(sheet.getByRole("heading", { name: /^Every step/ })).toBeVisible();
    await expect(sheet.getByRole("heading", { name: /^The conversation/ })).toHaveCount(0);
    await depth.getByRole("button", { name: "Raw" }).click();
    await expect(sheet.getByRole("heading", { name: /^The conversation/ })).toBeVisible();
    await page.reload();
    await expect(page.getByRole("dialog").getByRole("group", { name: "Depth" }).getByRole("button", { name: "Raw" })).toHaveAttribute("aria-pressed", "true");
    await page.getByRole("dialog").getByRole("button", { name: "Close" }).click();
    await expect(page).toHaveURL(/\/agents$/);
  }
  expect(errors).toEqual([]);
});

// Stop (E-101): the admin hands off a question, follows it and stops it.
// The e2e pauses Ops, so the task still waits for it when the click lands.
// The task shows who stopped it and offers no second stop.
test("the admin stops a task", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  const user = env("CONSOLE_ADMIN_USER");
  await signIn(page, user, env("CONSOLE_ADMIN_PASSWORD"), "/agents");
  const ask = page.locator("section.dask");
  await ask
    .getByRole("textbox", { name: "Something for the agents?" })
    .fill("Check the pods and the logs of every app in detail and tell me whether anything looks off.");
  await ask.getByRole("button", { name: "Send" }).click();
  await ask.getByRole("button", { name: "Stop", exact: true }).click();
  await expect(ask.getByText(`Stopped by ${user}.`, { exact: true }).first()).toBeVisible();
  await expect(ask.getByRole("button", { name: "Stop", exact: true })).toHaveCount(0);
  expect(errors).toEqual([]);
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
