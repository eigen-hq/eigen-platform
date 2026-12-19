import { expect, test } from "@playwright/test";
import { env, signIn, watchErrors } from "./helpers";

// People, groups and who may open what. The test account is in cell-admins,
// so that group is always there; adding people and groups is left to the API
// tests, since the identity keeps what a run creates.
test("the admin sees the team, invites someone and opens a group", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  // The old address leads to Team.
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), "/organization");
  await expect(page).toHaveURL(/\/team$/);
  await expect(page.getByRole("heading", { level: 1 })).not.toHaveText(/^Looking at/);
  const cards = page.getByRole("group", { name: "View" });
  await cards.getByRole("button", { name: "Cards" }).click();
  await expect(page.getByRole("button", { name: /: open$/ }).first()).toBeVisible();

  await page.getByRole("button", { name: /^Invite someone/ }).first().click();
  const sheet = page.getByRole("dialog", { name: "Invite someone" });
  await expect(sheet.getByRole("button", { name: "Invite", exact: true })).toBeDisabled();
  await sheet.getByLabel("Name or mail address").fill("jana.mueller@example.com");
  await expect(sheet.getByRole("button", { name: "Invite Jana" })).toBeEnabled();
  await sheet.getByText("jana.mueller@example.com").click();
  await expect(sheet.getByLabel("Sign-in name")).toHaveValue("jana");
  await sheet.getByRole("button", { name: "Close" }).click();
  await expect(sheet).toHaveCount(0);

  // A group opens from its address; nothing is saved by looking.
  await page.goto("/access/cell-admins");
  const group = page.getByRole("dialog", { name: "Admins" });
  await expect(group.getByRole("group", { name: "Who is in cell-admins" })).toBeVisible();
  await group.getByRole("button", { name: "Close" }).click();
  await expect(group).toHaveCount(0);

  // A new group needs a name before it can be made.
  await page.getByRole("button", { name: "New group" }).click();
  const made = page.getByRole("dialog", { name: "New group" });
  await expect(made.getByRole("button", { name: "Make the group" })).toBeDisabled();
  await made.getByPlaceholder("sales").fill("draft");
  await expect(made.getByRole("button", { name: "Make the group" })).toBeEnabled();
  await made.getByRole("button", { name: "Close" }).click();
  await expect(made).toHaveCount(0);
  expect(errors).toEqual([]);
});
