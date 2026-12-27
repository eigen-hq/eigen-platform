import { expect, test, type Page } from "@playwright/test";
import { answers, env, made, signIn, watchErrors } from "./helpers";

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

const signInTo = (page: Page, at: string) => signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), at);

test("a new invitation that cannot be mailed shows the password to hand over", async ({ page }) => {
  const users = [
    ...["erik", "nora"].map((username) => ({ ...made.users.find((u) => u.username === "erik")!, username, name: `${username === "erik" ? "Erik" : "Nora"} Sommer` })),
    made.users.find((u) => u.username === "anna")!,
  ];
  const invited = (u: object) => Object.assign(users.find((x) => x === u)!, { invite: { state: "pending", sentAt: new Date().toISOString(), by: "anna" } });
  await answers(page, {
    "GET /v0/users": () => users,
    "GET /v0/groups": made.groups,
    "GET /v0/apps": made.apps,
    "POST /v0/users/erik/invite": () => (invited(users[0]!), { mailed: false, link: "https://console.example", password: "only-this-once" }),
    "POST /v0/users/nora/invite": () => (invited(users[1]!), { mailed: true }),
  });
  await signInTo(page, "/team");
  await page.getByRole("button", { name: "Send a new link" }).click();
  await expect(page.getByRole("heading", { name: /On its way to Nora\..*Erik/ })).toBeVisible();
  await expect(page.getByText("only-this-once")).toBeVisible();
});

test("trying again who may open an app asks for the same groups", async ({ page }) => {
  const a = made.apps.find((x) => x.name === "bookstack")!;
  const asked: string[][] = [];
  const change = { ...made.changes[0]!, name: "made-up", app: a.name, phase: "RolledBack", message: "It did not come up, so I took it back." };
  await answers(page, {
    "GET /v0/users": made.users,
    "GET /v0/groups": made.groups,
    "GET /v0/apps": [a],
    "PUT /v0/apps/bookstack/access": ({ groups }: { groups: string[] }) => (asked.push(groups), { ...change, phase: "Running" }),
    "GET /v0/changes/made-up": change,
  });
  await signInTo(page, "/access");
  const board = page.getByRole("group", { name: "Who can use which app" });
  await board.getByRole("button", { name: /^BookStack: change/ }).click();
  await board.getByRole("button", { name: "Finance: may not open it" }).click();
  await board.getByRole("button", { name: "Let them in" }).click();
  await board.getByRole("button", { name: "Try again" }).click();
  await expect.poll(() => asked.length).toBe(2);
  expect(asked[0]).toContain("finance");
  expect(asked[1]).toEqual(asked[0]);
});
