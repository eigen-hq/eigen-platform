// Months later. Whoever comes and goes here is somebody of the story's own.
import { connectAssistant } from "./assistant.ts";
import { anna, api, app, comeIn, expect, fresh, lea, newcomer, shutOut, signIn, tom } from "./people.ts";
import { story } from "./story.ts";

story("C1", async ({ must, as, browser, undo }) => {
  const hers = await as(anna);
  const ask = async (method: string, path: string, data: unknown = {}) => {
    const answer = await api(hers, method, path, method === "GET" ? undefined : data);
    expect(answer.ok(), `${method} ${path}: ${answer.status()} ${await answer.text()}`).toBe(true);
    return answer;
  };
  undo(() => api(hers, "DELETE", "/v0/users/lea/mailbox"));
  undo(() => api(hers, "DELETE", "/v0/shared-mailboxes/tom"));
  undo(() => api(hers, "DELETE", "/v0/users/tom?now=true&mailbox=true"));
  newcomer(tom);
  await ask("POST", "/v0/users", { username: tom.id, name: tom.name, email: tom.mail });
  for (const what of ["tom/invite", "tom/mailbox", "lea/mailbox"]) await ask("POST", `/v0/users/${what}`);
  const his = await fresh(browser, tom);
  await comeIn(his, tom);
  await his.goto(app("passwords"));
  await expect(his.getByText(`Signed in as ${tom.name}`)).toBeVisible();
  const assistant = await connectAssistant(his);
  expect((await assistant.call("cell-api_whoami")).said).toContain(tom.id);

  // Anna says it once.
  await hers.goto("/team");
  await hers.getByRole("button", { name: tom.name }).first().click();
  const sheet = hers.getByRole("dialog");
  await sheet.getByRole("button", { name: "Tom is leaving" }).click();
  await sheet.getByRole("button", { name: /^\w+ 31 \w+ 18:00$/ }).click();
  await sheet.getByRole("button", { name: "Lea reads it on" }).click();
  await sheet.getByRole("button", { name: "Set the date" }).click();
  await sheet.getByRole("button", { name: "Tom stays" }).waitFor();
  // And the day comes.
  await ask("PUT", "/v0/users/tom/leave", { at: new Date(Date.now() + 2000), mailbox: "shared", reader: lea.id });

  await must("On that day his account, his apps and his assistant close by themselves.", async () => {
    await shutOut(his, tom, "passwords");
    await expect(assistant.call("cell-api_whoami")).rejects.toThrow("signed-out");
  });
  await must("His mailbox goes to the colleague Anna chose.", async () => {
    const { shared } = (await (await ask("GET", "/v0/mailboxes")).json()) as { shared: { name: string; people: { username: string }[] }[] };
    expect(shared.find((box) => box.name === tom.id)?.people.map((p) => p.username)).toEqual([lea.id]);
  });
  await must("It can be undone for 20 days.", async () => {
    await hers.goto("/team");
    await hers.getByRole("button", { name: tom.name }).first().click();
    await expect(sheet.getByText("20 days")).toBeVisible();
    await sheet.getByRole("button", { name: "Restore" }).click();
    await sheet.getByRole("button", { name: "Tom is leaving" }).waitFor();
    await his.goto(app("passwords"));
    await signIn(his, tom);
    await expect(his.getByText(`Signed in as ${tom.name}`)).toBeVisible();
  });
});
