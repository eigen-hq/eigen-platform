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
  await board.getByRole("button", { name: "Let them in" }).click();
  await board.getByRole("button", { name: "Try again" }).click();
  await expect.poll(() => asked.length).toBe(2);
  expect(asked[0]).toContain("finance");
  expect(asked[1]).toEqual(asked[0]);
});
