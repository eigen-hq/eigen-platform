import { answers, expect, made, seen, test } from "./helpers";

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
  await page.goto("/team");
  await page.getByRole("button", { name: "Send a new link" }).click();
  await expect(page.getByRole("heading", { name: /On its way to Nora\..*Erik/ })).toBeVisible();
  await expect(seen(page, "only-this-once")).toBeVisible();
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
  await page.goto("/access");
  const board = page.getByRole("group", { name: "Who can use which app" });
  await board.getByRole("button", { name: /^BookStack: change/ }).click();
  await board.getByRole("button", { name: "Finance: may not open it" }).click();
  await board.getByRole("button", { name: "Give access" }).click();
  await board.getByRole("button", { name: "Try again" }).click();
  await expect.poll(() => asked.length).toBe(2);
  expect(asked[0]).toContain("finance");
  expect(asked[1]).toEqual(asked[0]);
});

test("sign-in rules changed outside the platform say so, and go back or stay", async ({ page }) => {
  const was = { secondFactorRequired: true, passwordMinLength: 12 }, now = { secondFactorRequired: false, passwordMinLength: 12 };
  let rules: object = { ...now, changed: { at: new Date(Date.now() - 5 * 864e5).toISOString(), by: "somebody with the platform's own key", was } };
  const set: object[] = [];
  await answers(page, { "GET /v0/login-policy": () => rules, "PUT /v0/login-policy": (r: object) => (set.push(r), (rules = r)) });
  await page.goto("/access");
  const offer = page.getByRole("group", { name: "Two-factor sign-in was turned off outside the platform." });
  await expect(offer).toContainText("by somebody with the platform's own key");
  await offer.getByRole("button", { name: "Turn it back on" }).click();
  await expect(seen(page, "Two-factor sign-in is required again.")).toBeVisible();
  expect(set).toEqual([was]);

  rules = { ...now, changed: { at: new Date().toISOString(), by: "anna", was } };
  await page.reload();
  await page.getByRole("button", { name: /^Signing in/ }).click();
  await expect(seen(page, /by Anna/).first()).toBeVisible();
  await page.getByRole("button", { name: "Keep it like this" }).click();
  await expect(seen(page, "It stays like this.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Keep it like this" })).toHaveCount(0);
  expect(set).toEqual([was, now]);

  // Both rules, and a colleague puts them back while this page is open.
  const both = { secondFactorRequired: false, passwordMinLength: 8 };
  rules = { ...both, changed: { at: new Date().toISOString(), by: "anna", was } };
  await page.goto("/access");
  await expect(page.getByRole("group", { name: "The sign-in rules were changed outside the platform." })).toContainText("Two-factor sign-in is off, and new passwords need 8 characters, not 12.");
  await page.getByRole("button", { name: /^Signing in/ }).click();
  rules = was;
  await page.waitForTimeout(2600); // what was read a moment ago is not asked again (memory.ts)
  await page.getByRole("button", { name: "Keep it like this" }).click();
  await expect(page.getByRole("button", { name: "Keep it like this" })).toHaveCount(0);
  expect(set).toEqual([was, now]);

  // A length the platform never sets only goes back.
  rules = { secondFactorRequired: true, passwordMinLength: 0, changed: { at: new Date().toISOString(), by: "anna", was } };
  await page.goto("/access");
  await expect(page.getByRole("group", { name: "New passwords need 0 characters now, not 12." })).toBeVisible();
  await page.getByRole("button", { name: /^Signing in/ }).click();
  await expect(seen(page, /by Anna/).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Keep it like this" })).toHaveCount(0);
});
