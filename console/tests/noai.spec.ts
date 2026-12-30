import { answers, expect, made, test } from "./helpers";
import type { Page } from "@playwright/test";

/** A cell without an AI; a question put to it waits until one is connected (E-1870). */
async function noAI(page: Page, role = "admin") {
  const cell = { ai: false, saved: undefined as Record<string, unknown> | undefined, stopped: false };
  const who = { username: "anna", name: "Anna Weber", role, groups: [], agentReady: false };
  const ask = made.tasks.find((x) => x.name.startsWith("ask-lea-wiki"))!;
  const task = () => ({
    ...ask, name: "ask-early", app: null, input: "What is a DNS entry?", requester: { kind: "Human", name: "anna" }, private: false, todos: [], rights: [], proposal: null, startedAt: null, finishedAt: null, answer: null, result: "", createdAt: new Date().toISOString(),
    ...(cell.stopped ? { phase: "Failed", stopped: { by: "anna", at: new Date().toISOString() } } : cell.ai ? { phase: "Succeeded", finishedAt: new Date().toISOString(), result: "It says where your name leads.", answer: { ...ask.answer, summary: "It says where your name leads.", blocks: [] } } : { phase: "Pending" }),
  });
  const models = () => ({ ...made.models, configured: cell.ai, pending: false, providers: cell.ai ? made.models.providers : [], model: undefined });
  await answers(page, {
    "GET /v0/whoami": () => ({ ...who, agentReady: cell.ai }),
    "GET /v0/models": models,
    "GET /v0/duty": {},
    "POST /v0/tasks": task,
    "GET /v0/tasks": () => [task()],
    "GET /v0/tasks/ask-early": task,
    "GET /v0/tasks/ask-early/items": [],
    "POST /v0/tasks/ask-early/stop": () => ((cell.stopped = true), task()),
    "PUT /v0/models": (b: Record<string, unknown>) => ((cell.saved = b), (cell.ai = true), models()),
  });
  return cell;
}
async function ask(page: Page) {
  await page.locator(".dock .me").click();
  const talk = page.getByRole("dialog", { name: "Conversation with the agent" });
  await talk.getByLabel("Message to the agent").fill("What is a DNS entry?");
  await page.keyboard.press("Enter");
  return talk;
}

test("a question asked before there is an AI connects one right there and is answered", async ({ page }) => {
  const cell = await noAI(page);
  await page.goto("/");
  const talk = await ask(page);
  await expect(talk.getByText("I need an AI to answer this.")).toBeVisible();
  for (const way of [/Anthropic/, /Another provider/, /Your own cell/, /Your own assistant/]) await expect(talk.getByRole("radio", { name: way })).toBeAttached();
  await talk.getByRole("button", { name: "I have the key already" }).click();
  await expect(talk.getByLabel("Key")).toBeFocused();
  await talk.getByLabel("Key").fill("sk-ant-1");
  await talk.getByRole("button", { name: "Connect", exact: true }).click();
  await expect(talk.getByText("I need an AI to answer this.")).toHaveCount(0);
  // The question was kept as it was: nobody asks it twice.
  await page.goto("/agents/ask-early");
  await expect(page.getByText("It says where your name leads.").first()).toBeVisible();
  expect(cell.saved).toMatchObject({ provider: "anthropic", apiKey: "sk-ant-1" });
});

test("who may not connect one leaves the question there or takes it back", async ({ page }) => {
  await noAI(page, "none");
  await page.goto("/");
  const talk = await ask(page);
  await expect(talk.getByText(/Your admins know/)).toBeVisible();
  await expect(talk.getByText("Where do the answers come from?")).toHaveCount(0);
  await talk.getByRole("button", { name: "Withdraw the question" }).click();
  await expect(talk.getByText(/Your admins know/)).toHaveCount(0);
});

test("what fails for want of an AI connects one and goes on", async ({ page }) => {
  const cell = await noAI(page);
  await page.route(/\/v0\/changes(\?|$)/, (r) => (cell.ai ? r.fallback() : r.fulfill({ status: 409, json: { error: "No AI is connected yet", code: "no-ai", detail: "Agents need a model to think with.", next: [{ text: "An admin connects one under AI", operation: "setModels" }] } })));
  await page.goto("/changes");
  await page.getByRole("button", { name: "Connect an AI" }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByRole("button", { name: "I have the key already" }).click();
  await sheet.getByLabel("Key").fill("sk-ant-1");
  await sheet.getByRole("button", { name: "Connect", exact: true }).click();
  await expect(sheet).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Waits for you" })).toBeVisible();
});
