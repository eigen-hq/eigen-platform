// What somebody does in each app of the catalog, and how they see that it is
// still there. Each works in the app as its own pages do, signed in with the
// cell's account.
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import type { Page } from "@playwright/test";
import { anna, expect, lea, type Person } from "../people.ts";

/** A page of the app for somebody who comes in over the cell's sign-in; Lea, unless it says who. */
export type Comes = (who?: Person) => Promise<Page>;
export type Work = {
  /** The version the company has before the update. */
  before: string;
  /** What it fetches from the internet at its first start, which this cell does not have: the archives that go into a folder of its volume, or the one file and its name there. */
  fetches?: { image: string; volume: string; into: string; from: string[]; as?: string };
  /** Puts something into the app, a file among it, and says what. */
  fill(comes: Comes): Promise<unknown>;
  /** Finds it again. */
  see(comes: Comes, has: never): Promise<void>;
};

const sum = (data: Buffer) => createHash("sha256").update(data).digest("hex");

/** A PDF of one page that says this. */
export function pdf(text: string): Buffer {
  const says = `BT /F1 18 Tf 60 760 Td (${text}) Tj ET`;
  const parts = ["<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R]/Count 1>>", "<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>",
    `<</Length ${says.length}>>stream\n${says}\nendstream`, "<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>"];
  let out = "%PDF-1.4\n";
  const starts = parts.map((p, i) => {
    const start = out.length;
    out += `${i + 1} 0 obj${p}endobj\n`;
    return start;
  });
  const table = out.length;
  out += `xref\n0 6\n0000000000 65535 f \n${starts.map((s) => `${String(s).padStart(10, "0")} 00000 n \n`).join("")}trailer<</Size 6/Root 1 0 R>>\nstartxref\n${table}\n%%EOF`;
  return Buffer.from(out, "latin1");
}

let count = 0;
/** A word no other thing in the cell has. */
const word = (of: string) => `${of}${Date.now().toString(36)}${++count}`;

const papers = async (page: Page) => {
  await page.waitForURL(/archive/);
  const token = async () => ({ "X-CSRFToken": (await page.context().cookies(page.url())).find((c) => c.name === "csrftoken")!.value, referer: page.url() });
  const ok = async (r: Awaited<ReturnType<Page["request"]["get"]>>) => (expect(r.ok(), `${r.url()}: ${r.status()} ${await r.text().catch(() => "")}`).toBe(true), r);
  const to = (path: string) => new URL(path, page.url()).href;
  return {
    get: async (path: string) => ok(await page.request.get(to(path))),
    post: async (path: string, how: object) => ok(await page.request.post(to(path), { headers: await token(), ...how })),
  };
};
type Paper = { id: number; title: string; notes: { note: string }[] };

const master = "Tresor-fuer-Mueller-2026";
/** Lea in her vault, which she gets a master password for the first time. */
async function vault(comes: Comes) {
  const page = await comes();
  await page.locator("input[type=email]:visible").fill(lea.mail);
  await page.getByRole("button", { name: "Single Sign-On verwenden" }).click();
  const set = page.getByRole("button", { name: "Konto erstellen" });
  await set.or(page.getByRole("button", { name: "Entsperren" })).waitFor();
  const first = await set.isVisible();
  for (const field of await page.locator("input[type=password]:visible").all()) await field.fill(master);
  // It asks a service in the internet, which this cell does not have.
  if (first) await page.getByRole("checkbox", { name: /Datendiebst/ }).uncheck();
  await page.keyboard.press("Enter");
  // What the vault recommends to somebody new.
  for (const later of [page.getByRole("button", { name: "Später hinzufügen" }), page.getByRole("link", { name: "Zur Web-App springen" }), page.getByRole("button", { name: "Überspringen", exact: true })])
    await page.addLocatorHandler(later, () => later.click());
  await page.locator("#newItemDropdown").click({ trial: true });
  return page;
}

/** Nextcloud's files as its own page talks to them. */
async function files(page: Page) {
  await page.waitForURL(/\/apps\//);
  const requesttoken = (await page.locator("head").getAttribute("data-requesttoken"))!;
  const me = (await page.locator("head").getAttribute("data-user"))!;
  return async (method: string, path: string, body?: Buffer | object) => {
    const sent = body && (Buffer.isBuffer(body) ? [...body] : JSON.stringify(body));
    const [status, got] = await page.evaluate(async ([method, path, requesttoken, sent]) => {
      const headers = { requesttoken, "OCS-APIRequest": "true", Accept: "application/json", ...(typeof sent === "string" && { "Content-Type": "application/json" }) };
      const r = await fetch(path, { method, headers, body: Array.isArray(sent) ? new Uint8Array(sent) : sent });
      return [r.status, [...new Uint8Array(await r.arrayBuffer())]] as const;
    }, [method, path.replace("{me}", me), requesttoken, sent] as const);
    const answer = Buffer.from(got);
    expect(status, `${method} ${path}: ${answer.toString().slice(0, 500)}`).toBeLessThan(300);
    return answer;
  };
}

/** The smallest picture there is. */
const dot = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");

/** Kaneo as its own page talks to it, from within the page: a picture goes from the browser straight to the bucket. */
async function board(page: Page) {
  await page.waitForURL(/\/dashboard\/workspace\//);
  return async <T>(method: string, path: string, body?: object) =>
    (await page.evaluate(async ([method, path, body]) => {
      const r = await fetch(`/api/${path}`, { method, headers: { "Content-Type": "application/json" }, body });
      if (!r.ok) throw new Error(`${path}: ${r.status} ${await r.text()}`);
      return r.json();
    }, [method, path, body && JSON.stringify(body)] as const)) as T;
}

/** An app as its own page talks to it, by the session it has. */
function pageOf(page: Page) {
  const to = (path: string) => new URL(path, page.url()).href;
  const ok = async (r: Awaited<ReturnType<Page["request"]["get"]>>) => (expect(r.ok(), `${r.url()}: ${r.status()} ${(await r.text().catch(() => "")).slice(0, 1000)}`).toBe(true), r);
  return {
    get: async (path: string) => ok(await page.request.get(to(path))),
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    post: async (path: string, how: object): Promise<any> => (await ok(await page.request.post(to(path), how))).json(),
  };
}

/** One of our own products as its page talks to it: every operation is a tool of its AI, too. */
async function ours(page: Page) {
  await page.getByRole("heading", { level: 1 }).first().waitFor();
  const { get, post } = pageOf(page);
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  const ask = <T = any>(operation: string, input: unknown = {}): Promise<T> => post(`/api/${operation}`, { data: input });
  return Object.assign(ask, {
    upload: async (name: string, buffer: Buffer) => (await post("/api/files", { multipart: { file: { name, mimeType: name.endsWith(".pdf") ? "application/pdf" : "image/png", buffer } } })).id as number,
    file: async (id: number) => (await get(`/api/files/${id}`)).body(),
  });
}

/** Umami as its own page talks to it, with the key the page keeps. A visit counts only from a browser somebody uses. */
async function counts(page: Page) {
  const auth = await page.waitForFunction(() => localStorage.getItem("umami.auth"));
  const Authorization = `Bearer ${JSON.parse((await auth.jsonValue())!)}`;
  return async <T>(method: string, path: string, data?: object) => {
    const r = await page.request.fetch(new URL(path, page.url()).href, { method, data, headers: { Authorization, "User-Agent": "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0" } });
    expect(r.ok(), `${path}: ${r.status()} ${(await r.text()).slice(0, 500)}`).toBe(true);
    return (await r.json()) as T;
  };
}

/** Says something to Uptime Kuma over the line its own page has open. */
async function kuma(page: Page, ...says: unknown[]) {
  const answer = await page.evaluate(
    (says) => new Promise<{ ok: boolean; msg?: string }>((done) => {
      const app = document.querySelector("#app") as unknown as { _vnode: { component: { proxy: { getSocket(): { emit(...a: unknown[]): void } } } } };
      app._vnode.component.proxy.getSocket().emit(...says, done);
    }), says);
  expect(answer.ok, `${says[0]}: ${answer.msg}`).toBe(true);
}

/** ERPNext as its own pages talk to it. */
async function books(page: Page) {
  await page.waitForURL(/\/(desk|app|apps|me)\b/);
  const token = await page.waitForFunction(() => (globalThis as unknown as { frappe?: { csrf_token?: string } }).frappe?.csrf_token);
  const headers = { "X-Frappe-CSRF-Token": await token.jsonValue() as string };
  const to = (path: string) => new URL(path, page.url()).href;
  const ok = async (r: Awaited<ReturnType<Page["request"]["get"]>>) => (expect(r.ok(), `${r.url()}: ${r.status()} ${(await r.text().catch(() => "")).slice(0, 2000)}`).toBe(true), r);
  return {
    get: async (path: string) => ok(await page.request.get(to(path))),
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    post: async (path: string, data: object, how: "data" | "multipart" = "data"): Promise<any> => (await ok(await page.request.post(to(path), { [how]: data, headers, timeout: 300_000 }))).json(),
  };
}

/** The signed document as somebody in the company downloads it, with the company's seal on it. */
async function signed(comes: Comes, name: string, who = lea) {
  const page = await comes(who);
  await page.waitForURL(/\/t\/company\/documents/);
  const row = page.getByRole("row", { name });
  await expect(async () => {
    await page.reload();
    await expect(row).toContainText(/Abgeschlossen|Completed/, { timeout: 3000 });
  }).toPass({ timeout: 60_000 });
  const signed = page.getByRole("dialog").getByRole("button", { name: /^Sign/ });
  await expect(async () => {
    await row.getByRole("button", { name: /Herunterladen|Download/ }).click();
    await signed.click({ timeout: 2000, trial: true });
  }).toPass();
  const down = page.waitForEvent("download");
  await signed.click();
  const file = readFileSync(await (await down).path());
  expect(file.includes("/ByteRange"), "it is sealed").toBe(true);
  return file;
}

export const apps: Record<string, Work> = {
  paperless: {
    before: "3.6.2",
    async fill(comes) {
      const has = { shared: word("Mietvertrag"), own: word("privat-Arbeitsvertrag"), note: word("Kündbar"), file: "" };
      const add = async (who: Person, name: string) => {
        const { get, post } = await papers(await comes(who));
        await post("/api/documents/post_document/", { multipart: { document: { name: `${name}.pdf`, mimeType: "application/pdf", buffer: pdf(`${name} der Mueller Bau`) } } });
        await expect.poll(async () => ((await (await get(`/api/documents/?title__icontains=${name}`)).json()) as { count: number }).count, { timeout: 180_000 }).toBe(1);
        const [paper] = ((await (await get(`/api/documents/?title__icontains=${name}`)).json()) as { results: Paper[] }).results;
        return { get, post, paper: paper! };
      };
      await add(anna, has.own);
      const { get, post, paper } = await add(lea, has.shared);
      await post(`/api/documents/${paper.id}/notes/`, { data: { note: has.note } });
      has.file = sum(await (await get(`/api/documents/${paper.id}/download/?original=true`)).body());
      return has;
    },
    async see(comes, has: { shared: string; own: string; note: string; file: string }) {
      for (const who of [lea, anna]) {
        const { get } = await papers(await comes(who));
        const find = async (name: string) => ((await (await get(`/api/documents/?query=${name}`)).json()) as { results: Paper[] }).results;
        const [paper] = await find(has.shared);
        expect(paper?.notes.map((n) => n.note), "the note at the paper").toEqual([has.note]);
        expect(sum(await (await get(`/api/documents/${paper!.id}/download/?original=true`)).body()), "the paper's file").toBe(has.file);
        expect((await find(has.own)).length, "Anna's private paper, for her alone").toBe(who === anna ? 1 : 0);
      }
    },
  },
  vaultwarden: {
    before: "1.37.4",
    async fill(comes) {
      const has = { name: word("Lieferantenportal"), password: word("Zange-44-Birne-"), file: word("Kundennummer ") };
      const page = await vault(comes);
      await page.locator("#newItemDropdown").click();
      await page.getByRole("menuitem", { name: "Zugangsdaten" }).click();
      await page.locator("input[formcontrolname=name]").fill(has.name);
      await page.locator("input[formcontrolname=password]").fill(has.password);
      await page.getByRole("button", { name: "Speichern" }).click();
      await page.getByRole("button", { name: "Bearbeiten", exact: true }).click();
      await page.getByRole("button", { name: "Anhänge" }).click();
      await page.locator("input[type=file]").setInputFiles({ name: "zugang.txt", mimeType: "text/plain", buffer: Buffer.from(has.file) });
      await page.getByRole("button", { name: "Hochladen" }).click();
      await expect(page.getByRole("button", { name: "Hochladen" })).toBeHidden();
      return has;
    },
    async see(comes, has: { name: string; password: string; file: string }) {
      const page = await vault(comes);
      await page.locator("[id^=cipher-btn-]", { hasText: has.name }).click();
      const item = page.getByRole("dialog");
      await item.getByRole("button", { name: "Sichtbarkeit umschalten" }).click();
      await expect(item.locator("#password")).toHaveValue(has.password);
      const down = page.waitForEvent("download");
      await item.getByRole("button", { name: /zugang\.txt/ }).and(item.getByRole("button", { name: /herunterladen/i })).click();
      expect(sum(readFileSync(await (await down).path())), "the file at the password").toBe(sum(Buffer.from(has.file)));
    },
  },
  documenso: {
    before: "2.22.0",
    async fill(comes) {
      const has = { name: word("Angebot-Meyer-"), file: "" };
      const page = await comes();
      await page.waitForURL(/\/t\/company\/documents/);
      await page.locator("input[type=file]").first().setInputFiles({ name: `${has.name}.pdf`, mimeType: "application/pdf", buffer: pdf(has.name) });
      await page.getByRole("button", { name: "Mich hinzufügen" }).click();
      await expect(page.getByPlaceholder("E-Mail").first()).toHaveValue(lea.mail);
      await page.getByRole("button", { name: /^Felder hinzufügen/ }).first().click();
      await page.getByRole("button", { name: "Unterschrift", exact: true }).click();
      // The paper is a picture to the page: she points at the same spot twice.
      const spot = async () => {
        const paper = page.locator("canvas").first();
        await paper.waitFor();
        const at = (await paper.boundingBox())!;
        await page.mouse.move(at.x + at.width * 0.32, at.y + at.height * 0.283, { steps: 5 });
        await page.mouse.down();
        await page.mouse.up();
      };
      await spot();
      await expect(page.getByText("1 Feld", { exact: true })).toBeVisible();
      await page.getByRole("button", { name: "Dokument senden" }).first().click();
      await page.getByRole("button", { name: "Senden", exact: true }).click();
      await page.getByRole("link", { name: "Unterschreiben" }).click();
      await page.getByRole("button", { name: "Nächstes Feld" }).click();
      const sure = page.getByRole("dialog");
      await expect(async () => {
        await spot();
        await expect(sure).toBeVisible({ timeout: 2000 });
      }).toPass();
      await sure.getByText("Tippen").click();
      await sure.locator("input").fill(lea.name);
      await sure.getByRole("button", { name: "Unterschreiben" }).click();
      await page.getByRole("button", { name: "Abschließen" }).first().click();
      await sure.getByRole("button", { name: "Unterschreiben" }).click();
      await page.waitForURL(/\/complete$/);
      has.file = sum(await signed(comes, has.name));
      return has;
    },
    async see(comes, has: { name: string; file: string }) {
      for (const who of [lea, anna]) expect(sum(await signed(comes, has.name, who)), "the signed document").toBe(has.file);
    },
  },
  kaneo: {
    before: "2.52.0",
    async fill(comes) {
      const page = await comes(lea);
      const ask = await board(page);
      const [, workspaceId] = /\/workspace\/([^/]+)/.exec(page.url())!;
      const has = { name: word("Halle "), project: "", task: "", note: word("Beton kommt um sieben "), picture: "", file: sum(dot) };
      has.project = (await ask<{ id: string }>("POST", "project", { name: has.name, slug: `H${word("").slice(-4)}`.toUpperCase(), icon: "Layout", workspaceId })).id;
      has.task = (await ask<{ id: string }>("POST", `task/${has.project}`, { title: "Fundament gießen", description: "", priority: "high", status: "in-progress" })).id;
      await ask("POST", `comment/${has.task}`, { content: has.note });
      const about = { filename: "Plan.png", contentType: "image/png", size: dot.length, surface: "description" };
      const up = await ask<{ key: string; uploadUrl: string; headers: Record<string, string> }>("PUT", `task/image-upload/${has.task}`, about);
      const sent = await page.evaluate(async ([url, headers, bytes]) => (await fetch(url, { method: "PUT", headers, body: new Uint8Array(bytes) })).status, [up.uploadUrl, up.headers, [...dot]] as const);
      expect(sent, "the picture's way into the bucket").toBe(200);
      // The way from the app to the bucket's public address may be a moment behind the app.
      await expect(async () => {
        has.picture = (await ask<{ url: string }>("POST", `task/image-upload/${has.task}/finalize`, { key: up.key, ...about })).url;
      }).toPass({ timeout: 60_000 });
      await ask("PUT", `task/description/${has.task}`, { description: `![Plan](${has.picture})` });
      return has;
    },
    async see(comes, has: { name: string; project: string; task: string; note: string; picture: string; file: string }) {
      for (const who of [lea, anna]) {
        const page = await comes(who);
        await board(page);
        await page.getByRole("link", { name: has.name }).or(page.getByRole("button", { name: has.name })).first().click();
        await page.getByText("Fundament gießen").first().click();
        await expect(page.getByText(has.note)).toBeVisible();
        expect(sum(await (await page.request.get(new URL(has.picture, page.url()).href)).body()), "the picture in the task").toBe(has.file);
      }
    },
  },
  nextcloud: {
    before: "34.0.5",
    fetches: {
      image: "nextcloud:34.0.6-apache",
      volume: "data",
      into: "custom_apps",
      from: ["user_oidc/releases/download/v8.13.0/user_oidc-v8.13.0.tar.gz", "files_antivirus/releases/download/v6.5.1/files_antivirus-v6.5.1.tar.gz"].map((f) => `https://github.com/nextcloud-releases/${f}`),
    },
    async fill(comes) {
      await files(await comes(anna)); // somebody can only be given a file once Nextcloud knows them
      const ask = await files(await comes(lea));
      const paper = pdf(word("Statik "));
      const has = { folder: word("Baustelle-"), file: sum(paper) };
      await ask("MKCOL", `/remote.php/dav/files/{me}/${has.folder}`);
      await ask("PUT", `/remote.php/dav/files/{me}/${has.folder}/Statik.pdf`, paper);
      await ask("POST", "/ocs/v2.php/apps/files_sharing/api/v1/shares", { path: `/${has.folder}`, shareType: 0, shareWith: anna.id, permissions: 1 });
      return has;
    },
    async see(comes, has: { folder: string; file: string }) {
      for (const who of [lea, anna]) {
        const ask = await files(await comes(who));
        expect(sum(await ask("GET", `/remote.php/dav/files/{me}/${has.folder}/Statik.pdf`)), `what ${who.name} gets`).toBe(has.file);
      }
    },
  },
  erpnext: {
    before: "16.62.0",
    async fill(comes) {
      const { get, post } = await books(await comes(anna));
      // The company sets itself up once, as the assistant of the first visit does.
      const { message: done } = (await (await get("/api/method/frappe.client.get_value?doctype=System%20Settings&fieldname=setup_complete")).json()) as { message: { setup_complete: string } };
      if (done.setup_complete !== "1")
        await post("/api/method/frappe.desk.page.setup_wizard.setup_wizard.setup_complete", {
          args: { language: "Deutsch", country: "Germany", timezone: "Europe/Berlin", currency: "EUR", company_name: "Mueller Bau", company_abbr: "MB", chart_of_accounts: "Standard", fy_start_date: "2026-01-01", fy_end_date: "2026-12-31", setup_demo: 0 },
        });
      const has = { customer: word("Familie Yilmaz "), invoice: "", file: "", url: "" };
      await post("/api/resource/Customer", { customer_name: has.customer, customer_type: "Individual" });
      const work = word("Dach decken ");
      await post("/api/resource/Item", { item_code: work, item_group: "Services", stock_uom: "Hour", is_stock_item: 0 });
      has.invoice = (await post("/api/resource/Sales Invoice", { customer: has.customer, company: "Mueller Bau", docstatus: 1, items: [{ item_code: work, qty: 12, rate: 68.5 }] })).data.name;
      const paper = pdf(`Aufmass ${has.customer}`);
      has.url = (await post("/api/method/upload_file", { is_private: "1", doctype: "Sales Invoice", docname: has.invoice, file: { name: "Aufmass.pdf", mimeType: "application/pdf", buffer: paper } }, "multipart")).message.file_url;
      has.file = sum(paper);
      return has;
    },
    async see(comes, has: { customer: string; invoice: string; file: string; url: string }) {
      const { get } = await books(await comes(anna));
      const { data: bill } = (await (await get(`/api/resource/Sales Invoice/${has.invoice}`)).json()) as { data: Record<string, unknown> };
      expect(bill).toMatchObject({ customer: has.customer, docstatus: 1, grand_total: 822, outstanding_amount: 822 });
      const booked = (await (await get(`/api/resource/GL Entry?filters=${encodeURIComponent(JSON.stringify([["voucher_no", "=", has.invoice]]))}&fields=${encodeURIComponent('["debit","credit"]')}`)).json()) as { data: { debit: number; credit: number }[] };
      expect(booked.data.map((e) => e.debit - e.credit).sort((a, b) => a - b), "what the books say of it").toEqual([-822, 822]);
      expect(sum(await (await get(has.url)).body()), "the paper at the invoice").toBe(has.file);
      const page = await comes(lea);
      await books(page);
      expect((await page.request.get(new URL(`/api/resource/Sales Invoice/${has.invoice}`, page.url()).href)).status(), "Lea, who does not keep the books").toBe(403);
    },
  },
  listmonk: {
    before: "6.1.0",
    async fill(comes) {
      const page = await comes(lea);
      await page.waitForURL(/\/admin/);
      const { post } = pageOf(page);
      const has = { list: word("Bauherren "), reader: `${word("leser")}@example.test`, letter: word("Winterpause "), body: word("Wir bauen weiter ab "), picture: "", file: sum(dot) };
      const list = (await post("/api/lists", { data: { name: has.list, type: "private", optin: "single" } })).data.id;
      await post("/api/subscribers", { data: { email: has.reader, name: "Familie Yilmaz", status: "enabled", lists: [list] } });
      has.picture = (await post("/api/media", { multipart: { file: { name: `${word("plan")}.png`, mimeType: "image/png", buffer: dot } } })).data.url;
      await post("/api/campaigns", { data: { name: has.letter, subject: has.letter, lists: [list], type: "regular", content_type: "html", body: `<p>${has.body}</p><img src="${has.picture}">`, messenger: "email" } });
      return has;
    },
    async see(comes, has: { list: string; reader: string; letter: string; body: string; picture: string; file: string }) {
      for (const who of [lea, anna]) {
        const page = await comes(who);
        await page.waitForURL(/\/admin/);
        const { get } = pageOf(page);
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        const all = async (path: string) => ((await (await get(path)).json()) as { data: { results: any[] } }).data.results;
        const [reader] = await all(`/api/subscribers?search=${has.reader}`);
        expect(reader?.lists.map((l: { name: string }) => l.name), "the reader in the list").toEqual([has.list]);
        const [letter] = await all(`/api/campaigns?query=${encodeURIComponent(has.letter)}`);
        expect(((await (await get(`/api/campaigns/${letter?.id}`)).json()) as { data: { body: string } }).data.body, "the letter").toContain(has.body);
        expect(letter?.from_email, "who it is from").toMatch(/^.+ <.+@.+>$/);
        expect(sum(await (await get(has.picture)).body()), "its picture").toBe(has.file);
      }
    },
  },
  umami: {
    before: "3.5.0",
    fetches: { image: "ghcr.io/umami-software/umami:3.5.1", volume: "geo", into: "", from: ["https://github.com/sapics/ip-location-db/releases/download/latest/iptoasn-country.mmdb"], as: "countries.mmdb" },
    async fill(comes) {
      const ask = await counts(await comes(anna));
      const has = { name: word("Mueller Bau "), site: "", path: `/${word("angebot-")}` };
      has.site = (await ask<{ id: string }>("POST", "/api/websites", { name: has.name, domain: "mueller-bau.example" })).id;
      const payload = { website: has.site, hostname: "mueller-bau.example", url: has.path, title: "Angebot", language: "de-DE", screen: "1280x720", referrer: "" };
      for (let i = 0; i < 3; i++) await ask("POST", "/api/send", { type: "event", payload });
      return has;
    },
    async see(comes, has: { name: string; site: string; path: string }) {
      const page = await comes(anna), ask = await counts(page);
      const all = `startAt=${Date.now() - 86_400_000}&endAt=${Date.now() + 60_000}`;
      expect(await ask<{ x: string; y: number }[]>("GET", `/api/websites/${has.site}/metrics?${all}&type=path`), "who saw the page").toEqual([expect.objectContaining({ x: has.path })]);
      expect((await ask<{ pageviews: number }>("GET", `/api/websites/${has.site}/stats?${all}`)).pageviews, "how often").toBe(3);
      await page.goto(new URL("/websites", page.url()).href);
      await expect(page.getByText(has.name)).toBeVisible();
    },
  },
  "uptime-kuma": {
    before: "2.5.12",
    async fill(comes) {
      const page = await comes(anna);
      await page.waitForURL(/\/dashboard/);
      const has = { name: word("Website "), slug: word("stand"), title: word("Mueller Bau "), file: sum(dot) };
      await page.goto(new URL("/add", page.url()).href);
      await page.locator("#name").fill(has.name);
      await page.locator("#url").fill("https://mueller-bau.example");
      await page.getByRole("button", { name: /^(Save|Speichern)$/ }).click();
      await page.waitForURL(/\/dashboard\/\d+/);
      const monitor = Number(/\d+$/.exec(new URL(page.url()).pathname)![0]);
      await kuma(page, "addStatusPage", has.title, has.slug);
      const config = { slug: has.slug, title: has.title, description: "", theme: "auto", published: true, showTags: false, domainNameList: [], customCSS: "", footerText: "", showPoweredBy: false, showCertificateExpiry: false, analyticsType: null, showOnlyLastHeartbeat: false, autoRefreshInterval: 300, rssTitle: "" };
      await kuma(page, "saveStatusPage", has.slug, config, `data:image/png;base64,${dot.toString("base64")}`, [{ name: "Website", monitorList: [{ id: monitor }] }]);
      return has;
    },
    async see(comes, has: { name: string; slug: string; title: string; file: string }) {
      const page = await comes(anna);
      await expect(page.getByText(has.name).first()).toBeVisible();
      await page.goto(new URL(`/status/${has.slug}`, page.url()).href);
      await expect(page.getByText(has.title).first()).toBeVisible();
      await expect(page.getByText(has.name).first()).toBeVisible();
      const logo = await page.locator("img.logo, .logo img").first().getAttribute("src");
      expect(sum(await (await page.request.get(new URL(logo!, page.url()).href)).body()), "its logo").toBe(has.file);
    },
  },
  penpot: {
    before: "2.19.5",
    async fill(comes) {
      const page = await comes(lea);
      await page.waitForURL(/dashboard/);
      const { post } = pageOf(page);
      const ask = (name: string, how: object) => post(`/api/rpc/command/${name}`, { headers: { Accept: "application/json" }, ...how });
      const has = { name: word("Flyer "), file: "", note: word("Logo größer "), picture: "", sum: sum(dot) };
      const { defaultProjectId } = await ask("get-profile", { data: {} });
      const made = await ask("create-file", { data: { name: has.name, projectId: defaultProjectId } });
      has.file = made.id;
      await ask("create-comment-thread", { data: { fileId: has.file, pageId: made.data.pages[0], position: { x: 10, y: 10 }, content: has.note, frameId: "00000000-0000-0000-0000-000000000000" } });
      has.picture = (await ask("upload-file-media-object", { multipart: { "file-id": has.file, "is-local": "true", name: "Logo.png", content: { name: "Logo.png", mimeType: "image/png", buffer: dot } } })).id;
      return has;
    },
    async see(comes, has: { name: string; file: string; note: string; picture: string; sum: string }) {
      const page = await comes(lea);
      await page.waitForURL(/dashboard/);
      await expect(page.getByText(has.name).first()).toBeVisible();
      const { get, post } = pageOf(page);
      const [thread] = await post("/api/rpc/command/get-comment-threads", { headers: { Accept: "application/json" }, data: { fileId: has.file } });
      expect(thread?.content, "the note at the drawing").toBe(has.note);
      expect(sum(await (await get(`/assets/by-file-media-id/${has.picture}`)).body()), "the picture in it").toBe(has.sum);
    },
  },
  crm: {
    before: "0.2.1",
    async fill(comes) {
      const ask = await ours(await comes(lea));
      const has = { name: word("Bäckerei Sommer "), company: 0, call: 0, said: word("Will im Mai die Fassade gestrichen haben "), file: 0, sum: sum(dot) };
      has.company = (await ask<{ id: number }>("createCompany", { name: has.name, city: "Köln" })).id;
      has.file = await ask.upload("Fassade.png", dot);
      has.call = (await ask<{ id: number }>("addMoment", { companyId: has.company, kind: "note", title: "Anruf", text: has.said, fileIds: [has.file] })).id;
      return has;
    },
    async see(comes, has: { name: string; company: number; call: number; said: string; file: number; sum: string }) {
      for (const who of [lea, anna]) {
        const ask = await ours(await comes(who));
        expect((await ask("getCompany", { id: has.company })).company.name, "the customer").toBe(has.name);
        expect((await ask("getMoment", { id: has.call })).text, "what they said").toBe(has.said);
        expect(sum(await ask.file(has.file)), "the picture they sent").toBe(has.sum);
      }
    },
  },
  erp: {
    before: "0.4.0",
    async fill(comes) {
      const ask = await ours(await comes(anna));
      const bill = pdf(word("Rechnung Baustoffe "));
      const has = { customer: word("Familie Yilmaz "), invoice: 0, file: 0, sum: sum(bill) };
      has.invoice = (await ask<{ id: number }>("createDocument", { kind: "invoice", customer: { name: has.customer, street: "Parkweg 12", zip: "50968", city: "Köln" }, lines: [{ title: "Dach decken", qty: 12, unit: "hour", price: 68.5 }] })).id;
      has.file = await ask.upload("Baustoffe.pdf", bill);
      await ask("takeIn", { files: [has.file] });
      return has;
    },
    async see(comes, has: { customer: string; invoice: number; file: number; sum: string }) {
      const ask = await ours(await comes(anna));
      const all = JSON.stringify(await ask("getDocument", { id: has.invoice }));
      expect(all, "the invoice").toContain(has.customer);
      expect(all, "its lines").toContain("Dach decken");
      expect(sum(await ask.file(has.file)), "the bill that came in").toBe(has.sum);
    },
  },
  hr: {
    before: "0.5.0",
    async fill(comes) {
      const ask = await ours(await comes(anna));
      const staff = async () => (JSON.stringify(await ask("listStaff")).match(new RegExp(`\\{[^{}]*${lea.name}[^{}]*\\}`)) ?? [])[0];
      if (!(await staff())) await ask("enterStaff", { people: [{ name: lea.name, mail: lea.mail, start: "2022-03-01", hours: 40, days: 5, leave: 30, left: 12 }] });
      const contract = pdf(word("Arbeitsvertrag "));
      const has = { person: (JSON.parse((await staff())!) as { id: string }).id, title: word("Arbeitsvertrag "), file: await ask.upload("Vertrag.pdf", contract), sum: sum(contract) };
      await ask("keepPaper", { person: has.person, kind: "contract", title: has.title, file: has.file });
      return has;
    },
    async see(comes, has: { person: string; title: string; file: number; sum: string }) {
      const ask = await ours(await comes(anna));
      expect(JSON.stringify(await ask("getPerson", { person: has.person })), "the contract in Lea's file").toContain(has.title);
      expect(sum(await ask.file(has.file)), "the contract").toBe(has.sum);
    },
  },
  service: {
    before: "0.7.0",
    async fill(comes) {
      const ask = await ours(await comes(lea));
      const has = { words: word("Wo bleibt mein Gerüst "), topic: word("Gerüste "), file: await ask.upload("Aufbau.png", dot), sum: sum(dot) };
      await ask("createRequest", { text: has.words, name: "Familie Yilmaz", email: "yilmaz@example.test", channel: "phone" });
      await ask("changeTopic", { title: has.topic, tell: "Ein Gerüst steht drei Wochen.", files: [has.file] });
      return has;
    },
    async see(comes, has: { words: string; topic: string; file: number; sum: string }) {
      for (const who of [lea, anna]) {
        const ask = await ours(await comes(who));
        expect(JSON.stringify(await ask("findRequests", { text: has.words })), "what the customer asked").toContain(has.words);
        expect(JSON.stringify(await ask("listTopics")), "what the company answers").toContain(has.topic);
        expect(sum(await ask.file(has.file)), "the picture that goes along").toBe(has.sum);
      }
    },
  },
  office: {
    before: "0.1.16",
    async fill(comes) {
      const page = await comes(lea);
      const { post } = pageOf(page);
      await page.waitForURL(/\/w\//);
      const home = page.url().split("/w/")[1]!.split("/")[0]!;
      const has = { note: "", words: word("Beim Richtfest an die Leiter denken "), file: "", sum: sum(dot) };
      const own = { headers: { Origin: new URL(page.url()).origin } };
      has.note = (await post(`/api/workspaces/${home}/cloud/notes`, { ...own, data: { text: `Richtfest\n${has.words}`, attachments: [] } })).id;
      has.file = (await post(`/api/workspaces/${home}/cloud/files?name=${word("Kran-")}.png`, { headers: { ...own.headers, "Content-Type": "image/png" }, data: dot })).node.id;
      return has;
    },
    async see(comes, has: { note: string; words: string; file: string; sum: string }) {
      const page = await comes(lea);
      await page.waitForURL(/\/w\//);
      const { get } = pageOf(page);
      expect(await (await get(`/api/cloud/nodes/${has.note}/content`)).text(), "Lea's note").toContain(has.words);
      expect(sum(await (await get(`/api/cloud/nodes/${has.file}/content`)).body()), "Lea's picture").toBe(has.sum);
    },
  },
  langfuse: {
    before: "4.102.0",
    async fill(comes) {
      const page = await comes(anna);
      await page.getByRole("button", { name: "cell account" }).click();
      await page.waitForURL(/\/(project|organization|setup)/);
      const { post } = pageOf(page);
      const key = (await post("/api/trpc/projectApiKeys.create", { data: { json: { projectId: "cell-agents", name: word("Shop ") } } })).result.data.json;
      const headers = { Authorization: `Basic ${Buffer.from(`${key.publicKey}:${key.secretKey}`).toString("base64")}` };
      const has = { headers, prompt: word("angebot-"), says: word("Antworte kurz und freundlich "), trace: crypto.randomUUID().replaceAll("-", ""), asked: word("Was kostet ein Dach ") };
      await post("/api/public/v2/prompts", { headers, data: { type: "text", name: has.prompt, prompt: has.says, labels: ["production"] } });
      const now = `${Date.now()}000000`, attributes = [{ key: "langfuse.observation.input", value: { stringValue: has.asked } }];
      await post("/api/public/otel/v1/traces", { headers, data: { resourceSpans: [{ scopeSpans: [{ spans: [{ traceId: has.trace, spanId: has.trace.slice(16), name: "Angebot", kind: 1, startTimeUnixNano: now, endTimeUnixNano: now, attributes }] }] }] } });
      return has;
    },
    async see(comes, has: { headers: Record<string, string>; prompt: string; says: string; trace: string; asked: string }) {
      const page = await comes(anna);
      await page.getByRole("button", { name: "cell account" }).click();
      await page.waitForURL(/\/(project|organization|setup)/);
      const read = async (path: string) => (await page.request.get(new URL(path, page.url()).href, { headers: has.headers })).text();
      expect(await read(`/api/public/v2/prompts/${has.prompt}`), "what the AI is told").toContain(has.says);
      await expect.poll(() => read(`/api/public/v2/observations?traceId=${has.trace}&fields=core,basic,io`), { message: "what somebody asked it", timeout: 60_000 }).toContain(has.asked);
    },
  },
};
