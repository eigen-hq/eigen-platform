// What the company's apps are for, for the mock (E-464): the fixed list read
// from internal/capability as the API has it, and a made-up company whose
// three wikis and two video call apps overlap.
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";

type S = components["schemas"];
type Id = S["Capability"];
type Job = S["AppJob"];

const source = readFileSync(fileURLToPath(new URL("../../internal/capability/capability.go", import.meta.url)), "utf8");
const text = (entry: string, field: string) => new RegExp(`${field}:\\s+"((?:[^"\\\\]|\\\\.)*)"`).exec(entry)?.[1];
const groups = [...source.split("var Groups")[1]!.split("\n}\n")[0]!.matchAll(/\{"([a-z]+)", "([^"]+)"\}/g)].map(([, id, title]) => ({ id: id!, title: title! }));
const entries = source.split("var List")[1]!.split("\n}\n")[0]!.split("\n\t{ID:").slice(1).map((e) => `ID:${e}`);
const list: S["CapabilityMap"]["capabilities"] = entries.map((e) => {
  const cell = text(e, "Cell");
  return { id: text(e, "ID") as Id, group: text(e, "Group")!, title: text(e, "Title")!, says: text(e, "Says")!, ...(cell ? { cell } : {}) };
});
const goesWith = new Map(entries.map((e) => [text(e, "ID") as Id, text(e, "With") as Id | undefined]));
const words = new Map(entries.map((e) => [text(e, "ID") as Id, [...(/words: \[\]string\{([^}]*)\}/.exec(e)?.[1] ?? "").matchAll(/"([^"]+)"/g)].map((m) => m[1]!)]));

/** Each job with its title and every phrase that asks for it, as the setup's plan reads them (plan.ts). */
export const jobsWords = list.map((c) => ({ id: c.id, title: c.title, cell: c.cell, with: goesWith.get(c.id), words: [c.id as string, c.title, ...(words.get(c.id) ?? [])] }));

const job = (id: Id, file?: string): Job => ({ capability: id, title: list.find((c) => c.id === id)!.title, ...(file ? { file } : {}) });
export const jobs = (...ids: Id[]) => list.filter((c) => ids.includes(c.id)).map((c) => job(c.id));

/** The jobs a text asks for, as the API finds them: whole words, of a link the project's name. */
export function asked(t: string): Id[] {
  const split = (x: string) => ` ${x.toLowerCase().split(/[^\p{L}\p{N}]+/u).filter(Boolean).join(" ")} `;
  const said = split(t.split(/\s+/).map((p) => (/^[a-z]+:\/\/|^[^/]+\.[^/]+\//i.test(p) ? p.replace(/^[a-z]+:\/\//i, "").split("/").slice(1).slice(-1)[0] ?? "" : p)).join(" "));
  return list.filter((c) => [c.title, c.id, ...(words.get(c.id) ?? [])].some((w) => said.includes(split(w)))).map((c) => c.id);
}

const catalogJobs: Record<string, Id[]> = {
  forgejo: ["code", "builds", "issues", "packages"],
  nextcloud: ["calendar", "contacts", "file-storage"], "uptime-kuma": ["monitoring"], umami: ["analytics"], langfuse: ["ai-quality"],
  documenso: ["e-signature"], kaneo: ["projects"], listmonk: ["newsletter"], paperless: ["document-archive"], penpot: ["design"], service: ["helpdesk"], vaultwarden: ["passwords"],
  crm: ["crm"], erp: ["invoices", "expenses"], erpnext: ["accounting", "erp"],
  hr: ["time-tracking", "staff", "absences", "recruiting"],
  office: ["mail", "video-calls", "file-storage", "office-editing"],
};
export const jobsOf = (entry: string) => jobs(...(catalogJobs[entry] ?? []));

const read = (basis: S["AppPurpose"]["basis"], capabilities: Job[], gaps: S["CapabilityGap"][] = []): S["AppPurpose"] => ({ basis, capabilities, gaps });
const purposes = (): Record<string, S["AppPurpose"]> => ({
  forgejo: read("catalog", jobs(...catalogJobs.forgejo!)),
  nextcloud: read("catalog", jobs(...catalogJobs.nextcloud!)),
  memos: read("docs", jobs("notes")),
  bookstack: read("docs", jobs("wiki")),
  outline: read("docs", jobs("wiki")),
  handbook: read("source", [job("wiki", "README.md")]),
  meet: read("docs", jobs("video-calls")),
  huddle: read("source", [job("chat", "README.md"), job("video-calls", "README.md")]),
  paperless: read("docs", jobs("document-archive")),
  polls: read("source", [job("forms", "README.md")], [{ what: "finds the day most people can come", file: "src/match.js" }]),
  vaultwarden: read("none", []),
  survey: read("catalog", jobs("forms")),
  umami: read("catalog", jobs("analytics")),
});

/** Says of the mock's apps, catalog and deploys what they are for. */
export function say(c: Cell): Cell {
  c.purposes = purposes();
  for (const e of c.catalog) e.capabilities = jobs(...(catalogJobs[e.name] ?? []));
  const reads: Record<string, S["AppPurpose"]> = {
    "office-r5t8": read("source", [job("mail", "README.md"), job("calendar", "README.md"), job("file-storage", "README.md"), job("office-editing", "docs/architecture.md")], [{ what: "shows every app of the cell in one place", file: "README.md" }]),
    "wiki-x7k2": read("source", [job("wiki", "README.md")]),
  };
  for (const d of c.deploys) if (reads[d.name]) d.purpose = reads[d.name];
  return c;
}
/** What was read of an app, without a person's word. */
export const unsaid = (app: string) => purposes()[app]!;

const uses: Record<string, [mayOpen: number, signedIn: number, days: number, memory: number, storage: number]> = {
  forgejo: [9, 9, 310, 420, 10], nextcloud: [23, 21, 290, 470, 60], memos: [23, 8, 120, 64, 2], bookstack: [9, 8, 200, 310, 4], outline: [23, 3, 48, 540, 11],
  handbook: [4, 0, 64, 90, 1], meet: [23, 17, 150, 380, 0], huddle: [23, 5, 40, 210, 5], paperless: [5, 4, 180, 610, 25], polls: [23, 11, 70, 120, 1], vaultwarden: [23, 19, 220, 48, 1],
  survey: [23, 2, 400, 0, 1],
};
const overlaps: S["CapabilityOverlap"][] = [
  {
    capabilities: ["wiki"], keep: "bookstack", why: ["Most people use it."],
    others: [
      { app: "handbook", advice: "remove", why: ["BookStack does every job it does.", "Nobody signed in to it within 30 days.", "4 people who may open it may not open BookStack yet."] },
      { app: "outline", advice: "merge", why: ["BookStack does every job it does.", "14 people who may open it may not open BookStack yet."] },
    ],
  },
  {
    capabilities: ["video-calls"], keep: "meet", why: ["Most people use it."],
    others: [{ app: "huddle", advice: "agree", why: ["It also does what Meet does not: Team chat."] }],
  },
];

export function map(apps: S["App"][], said: Record<string, S["AppPurpose"]>): S["CapabilityMap"] {
  const shown = apps
    .filter((a) => !a.owner && !a.copyOf && said[a.name])
    .map((a) => {
      const [mayOpen, signedIn, days, memory, storage] = uses[a.name] ?? [23, 0, 1, 100, 1];
      return {
        app: a.name, title: a.title || a.name, url: a.url, ...said[a.name]!,
        use: { open: false, mayOpen, signedIn, memory: memory * 1024 ** 2, storage: storage * 1024 ** 3, installedAt: new Date(Date.now() - days * 86_400_000).toISOString() },
      };
    })
    .sort((x, y) => x.title.localeCompare(y.title));
  const does = (app: string, id: Id) => !!shown.find((a) => a.app === app)?.capabilities.some((j) => j.capability === id);
  return {
    groups, capabilities: list, apps: shown,
    // A correction takes an app out of an overlap, as the API's rules would.
    overlaps: overlaps
      .map((o) => ({ ...o, others: o.others.filter((x) => o.capabilities.every((id) => does(x.app, id))) }))
      .filter((o) => o.others.length && o.capabilities.every((id) => does(o.keep, id))),
  };
}
