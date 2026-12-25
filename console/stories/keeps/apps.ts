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
};
