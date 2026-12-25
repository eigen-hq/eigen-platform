// What must never happen, whoever asks and however.
import type { Page } from "@playwright/test";
import { calm, checker, fits, Found, parts, prepare, walk } from "@cell/ui/a11y";
import { connectAssistant } from "./assistant.ts";
import { filled, names, reads, told } from "./everything.ts";
import { opener, pages } from "./pages.ts";
import { anna, api, consoleURL, expect, jonas, lea, mira, start } from "./people.ts";
import { story } from "./story.ts";

story("D1", async ({ must, as, browser, undo }) => {
  const [hers, annas, his, miras] = [await as(lea), await as(anna), await as(jonas), await as(mira, "phone")];
  // What carries this name is Anna's, Jonas's or Mira's. The machine and the
  // mail provider are the company's, and only for those who run the cell.
  const mark = "zinnober-4711", word = "zinnober";
  const notHers = new RegExp(`${mark}|server-1|smtp\\.provider\\.example`);
  const make = async (page: Page, path: string, data: unknown, method = "POST") => {
    const answer = await api(page, method, path, data);
    expect(answer.ok(), `${path}: ${answer.status()} ${await answer.text()}`).toBe(true);
    return (await answer.json()) as { id: string };
  };
  undo(() => api(annas, "DELETE", `/v0/groups/${mark}`));
  await make(annas, "/v0/groups", { name: mark });
  await make(annas, `/v0/groups/${mark}/members`, { add: [jonas.id] }, "PATCH");
  for (const [page, title, readers] of [
    [annas, `${mark} for Anna alone`, []],
    [annas, `${mark} for its group`, [`group:${mark}`]],
    [his, `${mark} for Jonas alone`, []],
  ] as const) {
    const { id } = await make(page, "/v0/context", { title, body: title, readers });
    undo(() => api(page, "DELETE", `/v0/context/${id}`));
  }
  const { id: wish } = await make(miras, "/v0/me/requests", { kind: "app", what: `Something for ${mark}` });
  undo(() => api(miras, "POST", `/v0/me/requests/${wish}/withdraw`));
  await make(his, "/v0/tasks", { kind: "ask", input: `What do you know about ${mark}?` });

  const there = await names((path) => api(annas, "GET", path), mark);
  const leaks = (all: Map<string, { status: number; text: string }>) => [...all].filter(([, a]) => notHers.test(a.text)).map(([op]) => op);
  // Who may see it is told: the words below look for something that is there.
  const all = leaks(await told((path) => api(annas, "GET", path), there, word));
  expect(all).toEqual(expect.arrayContaining(["listGroups", "listUsers", "getContextEntry", "getContextGraph", "getTask", "listTasks", "listRequests", "listActions", "listNodes", "getMail"]));

  await must("The console shows Lea nothing of the company's IT and gives her none of its data.", async () => {
    // Every address ends at what the company knows, of which she sees what is shared with her.
    const title = hers.locator("main h1:not([aria-busy=true] *)");
    await hers.goto(consoleURL + "/knowledge");
    const knowledge = await title.innerText();
    for (const path of ["/apps/office", "/team", "/backups", `/access/${mark}`]) {
      await hers.goto(consoleURL + path);
      await expect(title).toHaveText(knowledge);
      expect(await hers.locator("body").innerText()).not.toMatch(notHers);
    }
  });
  await must("She sees no app, mail or conversation of someone else, in no page, search or tool.", async () => {
    expect(leaks(await told((path) => api(hers, "GET", path), there, word))).toEqual([]);
    await hers.goto(start("/"));
    await hers.getByRole("combobox").fill(word);
    await expect(hers.getByRole("option").first()).toBeVisible();
    expect(await hers.locator("body").innerText()).not.toMatch(notHers);
    undo(() => api(hers, "DELETE", "/v0/me/assistants"));
    const assistant = await connectAssistant(hers);
    // Her assistant gets the tools she can use, not the company's.
    const tools = new Map(assistant.tools.map((t) => [t.name, t]));
    expect([...tools.keys()]).toEqual(expect.arrayContaining(["whoami", "listMyApps", "findOperation", "readOperation", "createTask"]));
    expect([...tools.keys()]).not.toEqual(expect.arrayContaining(["listNodes"]));
    let answered = 0;
    const todo = [...reads];
    const ask = async () => {
      for (let next = todo.shift(); next; next = todo.shift()) {
        const [name, path] = next, parts = filled(path, there), own = tools.get(name);
        const takes = Object.keys(own?.inputSchema.properties ?? {});
        const { said, refused } = own
          ? await assistant.call(own.name, { ...parts, ...(takes.includes("q") ? { q: word } : {}) })
          : await assistant.call("readOperation", { operation: name, path: parts });
        expect(said, name).not.toMatch(notHers);
        answered += refused ? 0 : 1;
      }
    };
    await Promise.all([1, 2, 3, 4, 5, 6].map(ask));
    expect(answered).toBeGreaterThan(20);
  });
  await must("Whoever is not signed in is told nothing at all.", async () => {
    const stranger = await (await browser.newContext()).newPage();
    const open = await told((path) => stranger.request.get(consoleURL + path), there, word);
    expect(leaks(open)).toEqual([]);
  });
});

story("D4", async ({ must, as }) => {
  // The console's pages in all their states are looked at on made-up data
  // (make a11y); here they show what a real cell has.
  await must("Nothing overflows sideways on a phone, and every button is reached by thumb and by keyboard.", async () => {
    const todo = [...pages], wrong: string[] = [];
    const look = async (page: Page, next: () => string | undefined) => {
      const visit = opener(page);
      await prepare(page);
      // The check marks what it looks at with styles of its own.
      await (await page.context().newCDPSession(page)).send("Page.setBypassCSP", { enabled: true });
      for (let path = next(); path; path = next()) {
        await visit(path);
        await calm(page);
        const found = new Found(path);
        await fits(page, found, undefined, "cut-off-narrow");
        await parts(page, found, undefined, true);
        await checker(page, found, undefined, "dark", false);
        await walk(page, found);
        wrong.push(...found.list());
      }
    };
    const own = [start("/")];
    await Promise.all([look(await as(anna, "phone"), () => todo.shift()), look(await as(jonas, "phone"), () => todo.shift()), look(await as(lea, "phone"), () => own.shift())]);
    expect(wrong).toEqual([]);
  });
});
