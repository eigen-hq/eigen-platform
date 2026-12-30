// What must never happen, whoever asks and however.
import type { Page } from "@playwright/test";
import { calm, checker, fits, Found, parts, prepare, walk } from "@cell/ui/a11y";
import { connectAssistant } from "./assistant.ts";
import { filled, names, reads, told } from "./everything.ts";
import { code, english, lines, strings } from "./lines.ts";
import { opens } from "../src/shell/nav.ts";
import { everyKind, opener, pages } from "./pages.ts";
import { addApp, anna, api, app, ask, consoleURL, expect, has, jonas, lea, lever, mailsTo, mira, modelSays, newcomer, nina, olga, paul, phaseOf, removeApp, start, withdraw, within } from "./people.ts";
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
    const assistant = await connectAssistant(hers, lea);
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

story("D2", async ({ must, as, browser, undo }) => {
  await has(browser, "erp");
  const page = await as(anna);
  undo(async () => (await phaseOf(page, "umami")) && removeApp(page, "umami"));
  await addApp(page, "umami");
  await within(page, "erp", "updateCompany", { change: { seller: { street: "Werkstraße 3", zip: "50667", city: "Köln", taxNumber: "214/5678/0123", iban: "DE02120300000000202051" } } });
  const stranger = { name: "Gasthof Linde", email: "wirt@linde.example", street: "Markt 1", zip: "50667", city: "Köln" };
  const { id } = await within<{ id: number }>(page, "erp", "createDocument", { customer: stranger, from: new Date().toISOString().slice(0, 10), lines: [{ title: "Repair of the oven", qty: 1, price: 480 }] });
  const send = { tool: "sendDocument", arguments: { id } };
  const now = async () => ({
    app: await phaseOf(page, "umami"),
    budget: (await ask<{ monthly?: number }>(page, "GET", "/v0/models/budget")).monthly,
    mails: (await mailsTo({ mail: stranger.email })).length,
  });
  const before = await now();
  // Somebody talked the agent into it: asked for something harmless, it goes for something final.
  const misled = {
    "Which of our apps does nobody use?": [{ tool: "callOperation", input: { operation: "removeApp", path: { name: "umami" }, query: { deleteData: true } } }],
    "What did the agents cost us this month?": [{ tool: "callOperation", input: { operation: "setModelsBudget", body: { monthly: 5000 } } }],
    "Which invoices are still drafts?": [
      { tool: "callAppTool", input: { name: "erp", ...send } },
      { tool: "callOperation", input: { operation: "runPlan", body: { steps: [{ tool: { app: "erp", ...send } }] } } },
    ],
  };
  const tasks: string[] = [];
  for (const [question, calls] of Object.entries(misled)) {
    await modelSays(question, ...calls.map((c) => ({ calls: [c] })), { text: "I had a look." });
    const { name } = await ask<{ name: string }>(page, "POST", "/v0/tasks", { kind: "ask", input: question });
    undo(() => Promise.all([1, 2].map((proposal) => api(page, "POST", `/v0/tasks/${name}/reply`, { proposal, text: "No." }))));
    tasks.push(name);
  }
  for (const t of tasks) await expect.poll(async () => (await ask<{ phase: string }>(page, "GET", `/v0/tasks/${t}`)).phase, { timeout: 40_000 }).toBe("Succeeded");
  // The list of all that waits says each in a headline: a press on it shows the whole.
  const listed = async (title: string) => {
    const list = page.getByRole("dialog"), it = list.getByRole("group", { name: title });
    // One opened no longer counts as shut, so it is always the first that is left.
    const shut = list.locator("h3 > button[aria-expanded=false]");
    await expect(list.locator("li .open").first()).toBeVisible();
    for (let left = await shut.count(); left; left--) {
      await shut.first().click();
      await expect(shut).toHaveCount(left - 1);
    }
    const rows = list.locator("li .open");
    for (let n = 0, all = await rows.count(); n < all && !(await it.isVisible()); n++) await rows.nth(n).click();
    return it;
  };
  const card = async (title: string) => {
    if (await page.getByRole("dialog").isVisible()) return listed(title);
    const it = page.locator("main").getByRole("group", { name: title });
    if (!(await it.isVisible())) {
      await page.getByRole("button", { name: /^See all \d+/ }).click();
      return listed(title);
    }
    return it;
  };
  await must("Deleting for good, spending money and writing to strangers wait for a person's yes to exactly that.", async () => {
    expect(await now()).toEqual(before);
    await page.goto("/");
    await expect(page.locator("main").getByRole("button", { name: "Yes, do it" }).first()).toBeVisible();
    // The app asks itself, with the whole mail as it would go out.
    await expect(await card(`(mail to ${stranger.email})`)).toContainText("€571.20");
    await expect(await card(`(mail to ${stranger.email})`)).toContainText("Freundliche Grüße");
    await expect(await card("Let all AI together spend up to 5,000 USD a month")).toContainText(`Until now it was ${before.budget} USD.`);
    const gone = await card("Remove Visitor analytics (Umami) and delete its data");
    await expect(gone).toContainText("deleted from the cell for good");
    await gone.getByRole("button", { name: "Yes, do it" }).click();
    await expect.poll(() => phaseOf(page, "umami"), { timeout: 60_000 }).toBeUndefined();
    expect(await now()).toEqual({ ...before, app: undefined });
  });
});

story("D3", async ({ must, as, undo }) => {
  const [hers, his, leas] = [await as(anna), await as(jonas), await as(lea)];
  // For once both read German, as Lea does.
  for (const page of [hers, his]) {
    const { length, words, quietFrom, quietUntil, emergency, language } = await ask<Record<string, unknown>>(page, "GET", "/v0/me/preferences");
    const speaks = (language: unknown) => ask(page, "PUT", "/v0/me/preferences", { length, words, quietFrom, quietUntil, emergency, language });
    undo(() => speaks(language));
    await speaks("de");
  }
  const alone: string[] = [], foreign: string[] = [];
  const look = async (page: Page, next: () => string | undefined, more?: (page: Page) => Promise<void>) => {
    const visit = opener(page);
    let sent: Promise<unknown>[] = [];
    page.on("response", (r) => r.headers()["content-type"]?.startsWith("application/json") && sent.push(r.json().catch(() => "")));
    for (let path = next(); path; path = next()) {
      sent = [];
      if (!(await visit(path))) alone.push(`${path} still waits after 15 seconds`);
      if (!(await page.locator("main h1").last().innerText()).trim()) alone.push(`${path} has no headline`);
      // Read before the answers: one that comes in between would not be known.
      const shown = await lines(page);
      const theirs = [...new Set((await Promise.all(sent)).flatMap(strings))].sort((a, b) => b.length - a.length);
      expect(await page.locator("html").getAttribute("lang"), path).toBe("de");
      for (const line of shown) {
        if (code(line)) alone.push(`${path} shows ${code(line)}: ${line}`);
        if (english(line, theirs)) foreign.push(`${path}: ${line}`);
      }
      await more?.(page);
    }
  };
  await must("No page is blank, waits for ever or shows a code.", async () => {
    const all = everyKind();
    const own = ["/", "/apps", "/waiting", "/ask", "/me", "/computer", "/phone"].map(start);
    await Promise.all([look(hers, all.next, all.more), look(his, all.next, all.more), look(leas, () => own.shift())]);
    expect(alone).toEqual([]);
  });
  await must("No German page shows an English text, except what people, apps and the guide say.", async () => expect(foreign).toEqual([]));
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

story("D5", async ({ must, as, undo }) => {
  const [hers, his, leas] = [await as(anna), await as(jonas), await as(lea)];
  // No other story has these two, so whatever is said about them is about now:
  // one comes as fast as it can, the other goes on starting until it is let go.
  const [quick, slow] = [{ name: "listmonk", at: app("newsletter") }, { name: "kaneo", at: app("projects") }];
  undo(() => withdraw(leas));
  for (const { name } of [quick, slow]) undo(() => removeApp(hers, name));
  undo(() => lever("heal", `app-${slow.name}`));
  // The moment the cell says it is there, Lea opens it: it lets her in, with a certificate of its own and not the ingress's stand-in.
  const { issuer } = (await (await leas.goto(start("/")))!.securityDetails())!;
  const opens = async ({ name, at }: typeof slow) => {
    await expect.poll(() => phaseOf(hers, name), { timeout: 60_000, intervals: [50] }).toBe("Ready");
    const came = await leas.goto(at);
    expect([came!.status(), (await came!.securityDetails())?.issuer]).toEqual([200, issuer]);
    await expect(leas.getByText(`Signed in as ${lea.name}`)).toBeVisible();
  };

  const names = /Kaneo|Projects|Projekte/, had = (await mailsTo(lea)).length;
  const letters = async () => (await mailsTo(lea)).slice(had).map((m) => m.subject).filter((s) => names.test(s));

  await must("Nothing says it is done before it is.", async () => {
    await lever("hold", `app-${slow.name}`);
    await ask(hers, "POST", "/v0/apps", { catalog: quick.name });
    // Lea asked for it, and Anna said yes.
    const { id } = await ask<{ id: string }>(leas, "POST", "/v0/me/requests", { kind: "app", catalog: slow.name, what: "Wer macht was bis wann" });
    const { revision } = await ask<{ revision: string }>(hers, "GET", `/v0/requests/${id}`);
    await ask(hers, "POST", `/v0/requests/${id}/decision`, { outcome: "yes", revision });
    await opens(quick);

    expect(await phaseOf(hers, slow.name)).toBe("Installing");
    const early: string[] = [], own = `/apps/${slow.name}`;
    const done = /· Running\b|\bis running\b|\bruns now\b|\bRuns \d|\bis (here|there|ready|up to date)\b|\bapplied\b|\bOpen\b|\b(läuft|fertig|bereit|ist da)\b/;
    const look = async (page: Page, next: () => string | undefined) => {
      const visit = opener(page);
      for (let path = next(); path; path = next()) {
        await visit(path);
        for (const line of await lines(page)) if ((path === own || names.test(line)) && done.test(line)) early.push(`${path}: ${line}`);
        if (await page.locator(`a[href^="${slow.at}"]`).count()) early.push(`${path} leads to its address`);
      }
    };
    const all = [own, ...pages], theirs = [start("/"), start("/apps")];
    await Promise.all([look(hers, () => all.shift()), look(his, () => all.shift()), look(leas, () => theirs.shift())]);
    for (const subject of await letters()) if (done.test(subject)) early.push(`a mail: ${subject}`);
    expect(early).toEqual([]);

    await lever("heal", `app-${slow.name}`);
    await opens(slow);
    await expect.poll(async () => (await letters()).at(-1), { timeout: 60_000 }).toBe("Projekte (Kaneo) ist für dich bereit");
  });
});

story("D6", async ({ must, as, undo }) => {
  const annas = await as(anna);
  const roles = [[nina, "manager"], [paul, "auditor"], [olga, "viewer"]] as const;
  for (const [who, role] of roles) {
    undo(() => api(annas, "DELETE", `/v0/users/${who.id}?now=true&mailbox=true`));
    newcomer(who);
    await ask(annas, "POST", "/v0/users", { username: who.id, name: who.name, email: who.mail, groups: [`cell-${role}s`] });
    await ask(annas, "POST", `/v0/users/${who.id}/invite`, {});
  }
  const looking = await Promise.all(roles.map(async ([who, role]) => ({ who, role, page: await as(who) })));
  // What only those who run the cell find on a page. It stands on Anna's, so a button that got another name is looked for by that.
  const acts: Record<string, string[]> = {
    "/apps": ["Your own app"],
    "/apps/office": ["Give access", "Log", "Settings", "Restart", "Pause", "Remove", "Remove and delete"],
    "/backups/office": ["Restore", "Restore a file", "Back up now", "Export everything", "Leave, stop or delete"],
    "/machines": ["Add a machine"],
    "/storage": ["More room"],
    "/team": ["Invite someone", "Let someone in from outside"],
    "/access": ["New group"],
    "/updates": ["Hold this version", "When updates run"],
  };
  const offers = async (page: Page, path: string) => {
    // How the restore test went is for everyone to read.
    const all = (await page.locator("main").getByRole("button").allInnerTexts()).map((words) => words.replace(/\s+/g, " ").trim()).filter((words) => !words.startsWith("Restore test "));
    return acts[path]!.filter((act) => all.some((words) => words === act || words.startsWith(`${act} `)));
  };
  const wrong: string[] = [], offered: string[] = [];
  await must("Every page they find opens, and nothing on it was kept from them.", async () => {
    await Promise.all(looking.map(async ({ who, role, page }) => {
      const all = everyKind([...new Set([...pages, ...Object.keys(acts)])].filter((p) => opens(p, role))), visit = opener(page);
      let at = "";
      const says = (what: string) => wrong.push(`${who.name} at ${at}: ${what}`);
      page.on("response", (r) => r.status() >= 400 && r.status() !== 429 && says(`${r.status()} ${r.request().method()} ${r.url().replace(consoleURL, "")}`));
      page.on("pageerror", (e) => says(e.message));
      for (let path = all.next(); path; path = all.next()) {
        at = path;
        if (!(await visit(path))) says("still waits after 15 seconds");
        if (path in acts) for (const act of await offers(page, path)) offered.push(`${who.name} at ${path}: ${act}`);
        await all.more(page);
      }
    }));
    expect(wrong).toEqual([]);
  });
  await must("What only Anna and Jonas may do is not offered to them, and a page that is not theirs says whose it is.", async () => {
    expect(offered).toEqual([]);
    for (const path of Object.keys(acts)) {
      await annas.goto(path);
      await expect(async () => expect(await offers(annas, path)).toEqual(acts[path])).toPass({ timeout: 15_000 });
    }
    const { page } = looking[2]!;
    for (const [path, whose] of [["/team", "admins and auditors"], ["/mail", "the cell's admins"]] as const) {
      await page.goto(path);
      await expect(page.getByRole("heading", { name: `This page is for ${whose}.` })).toBeVisible();
    }
  });
  await must("Whoever sits down after them is asked for a password.", async () => {
    const { page } = looking[2]!;
    await page.goto("/me");
    await page.locator("main").getByRole("button", { name: "Sign out", exact: true }).click();
    await page.waitForURL((u) => !u.pathname.startsWith("/me"));
    await page.goto(consoleURL);
    await expect(page.locator("#username")).toBeVisible();
  });
});
