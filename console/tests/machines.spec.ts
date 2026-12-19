import { expect, test } from "@playwright/test";
import { env, signIn, watchErrors } from "./helpers";

// The machines of the cell and the join command (E-44), on a cell of one
// machine or more. The join answers are the browser's own: the API's refusal
// and a real key are its tests' (nodes_test.go), and a run makes no key.
test("the admin sees the machines and gets a join command", async ({ page, baseURL }) => {
  const errors = watchErrors(page, baseURL!);
  // A login started on /machines comes back to /machines.
  await signIn(page, env("CONSOLE_ADMIN_USER"), env("CONSOLE_ADMIN_PASSWORD"), "/machines");
  await expect(page.getByRole("navigation", { name: "Storage" }).getByRole("link", { name: "Machines" })).toHaveAttribute("aria-current", "page");
  await expect(page.getByText("Health and failure", { exact: true })).toBeVisible();
  // A machine opens in a sheet; the version of the cell's base waits one click deeper.
  await page.getByRole("button", { name: /the cell itself$/ }).first().click();
  const sheet = page.getByRole("dialog");
  await expect(sheet.getByText("Kubernetes")).toHaveCount(0);
  await sheet.getByRole("button", { name: "Show for technicians" }).click();
  await expect(sheet.getByText("Kubernetes")).toBeVisible();
  await sheet.getByRole("button", { name: "Close" }).click();
  await expect(sheet).toHaveCount(0);

  // A cell that takes no more machines refuses a join; the console says why.
  await page.route("**/v0/nodes/joins", (route) =>
    route.fulfill({ status: 409, contentType: "application/json", body: JSON.stringify({ error: "this cell takes no more machines (it runs on one machine only)" }) }),
  );
  await page.getByRole("button", { name: /^Add a machine/ }).click();
  await expect(page.getByRole("alert").filter({ hasText: "this cell takes no more machines" })).toBeVisible();

  // The key comes apart from the command, to paste when it asks (E-64).
  const command = "curl -fsSL https://api.cell.example/v0/nodes/join.sh | bash";
  const key = `abcdef.${"x".repeat(16)}`;
  await page.unroute("**/v0/nodes/joins");
  await page.route("**/v0/nodes/joins", (route) =>
    route.fulfill({ status: 201, contentType: "application/json", body: JSON.stringify({ command, key, expiresAt: "2030-01-01T12:00:00Z" }) }),
  );
  await page.getByRole("button", { name: /^Add a machine/ }).click();
  await expect(page.getByText(command, { exact: true })).toBeVisible();
  await expect(page.getByText(key, { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Copy", exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Copy key" })).toBeVisible();
  await page.getByRole("button", { name: "Done" }).click();
  await expect(page.getByRole("button", { name: /^Add a machine/ })).toBeVisible();

  // A reload keeps the view (the console routes in the browser).
  await page.reload();
  await expect(page.getByText("Health and failure", { exact: true })).toBeVisible();
  // The browser reports the refused join (409) itself; nothing else may fail.
  expect(errors.filter((e) => !e.includes("status of 409"))).toEqual([]);
});
