import { answers, expect, made, test } from "./helpers";

// A further provider opens at OpenAI: another kind keeps neither its name, which replaced the provider and its key, nor its address, which got the key.
test("a provider of another kind takes nothing from the one shown first", async ({ page }) => {
  let asked: Record<string, unknown> | undefined, saved: Record<string, unknown> | undefined;
  await answers(page, {
    "POST /v0/models/offered": (b: Record<string, unknown>) => ((asked = b), { name: "claude", models: [] }),
    "PUT /v0/models": (b: Record<string, unknown>) => ((saved = b), made.models),
  });
  await page.goto("/ai");
  await page.getByRole("button", { name: "Connect a provider" }).click();
  const sheet = page.getByRole("dialog");
  await expect(sheet.getByRole("radio", { name: /Another provider/ })).toBeChecked();
  await sheet.getByRole("radio", { name: /Anthropic/ }).check({ force: true });
  await sheet.getByLabel("Name").fill("claude");
  await sheet.getByLabel("Key").fill("sk-ant-1");
  await sheet.getByRole("button", { name: "See its models" }).click();
  await expect.poll(() => asked).toEqual({ name: "claude", provider: "anthropic", apiKey: "sk-ant-1" });
  await sheet.getByRole("radio", { name: /Another provider/ }).check({ force: true });
  await sheet.getByRole("radio", { name: /Your own cell/ }).check({ force: true });
  await sheet.getByRole("button", { name: "Save" }).click();
  await expect.poll(() => saved?.provider).toBe("cell");
  expect(saved).not.toHaveProperty("name");
});
