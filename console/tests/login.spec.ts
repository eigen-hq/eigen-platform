import { expect, test } from "./helpers";

test("a sign-in the API refuses at once ends in words, not in a loop of sign-ins", async ({ page }) => {
  await page.route("**/v0/whoami", (route) => route.fulfill({ status: 401, json: { error: "invalid token: test" } }));
  let trips = 0;
  // The identity knows them still and sends them straight back.
  await page.route("**/v0/identity?*", (route) => (trips++, route.fulfill({ status: 302, headers: { Location: `/?code=made-up&state=${new URL(route.request().url()).searchParams.get("state")}` } })));
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "I could not open the console." })).toBeVisible();
  await page.waitForTimeout(1500);
  expect(trips).toBe(1);
});

test("a sign-out keeps no token, also when the sign-in does not answer", async ({ page }) => {
  await page.goto("/me");
  const token = () => page.evaluate(() => sessionStorage.getItem("cell.tokens"));
  expect(await token()).not.toBeNull();
  await page.route("**/v0/login", (route) => route.fulfill({ status: 503, json: { error: "down" } }));
  await page.getByRole("button", { name: "Sign out", exact: true }).last().click();
  await expect(page.getByRole("heading", { name: "I could not open the console." })).toBeVisible();
  expect(await token()).toBeNull();
});
