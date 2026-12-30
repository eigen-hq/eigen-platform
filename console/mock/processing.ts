// The record of processing (E-1262) of the made-up cell: what its apps hold,
// who outside gets some of it, and what people said.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";
import { boundary } from "./boundary.ts";
import { evidence } from "./evidence.ts";

type S = components["schemas"];
type View = S["Processing"];
const EEA = "AT BE BG HR CY CZ DK EE FI FR DE GR HU IE IS IT LI LV LT LU MT NL NO PL PT RO SE SI SK ES".split(" ");
const HOLDS: Record<string, [string, string]> = {
  nextcloud: ["Staff, customers and partners who appear in the files", "Files, and whatever stands in them about people"],
  crm: ["Customers, prospects and the people who write for them", "Names, contact details, and what was asked, offered and agreed"],
  erpnext: ["Customers, suppliers and staff with expenses", "Names, addresses, bank details, invoices and payments"],
  vaultwarden: ["Staff", "Names, accounts and passwords, each locked with its owner's key"],
  kaneo: ["Staff and the partners who work along", "Names, tasks, messages and appointments"],
};
export const said: { contact: string; officer: string; apps: Record<string, { purpose?: string; people?: string; data?: string; keeps?: string }>; contracts: Record<string, string> } = {
  contact: "Mueller Bau GmbH, Hauptstr. 12, 10115 Berlin, privacy@example.com", officer: "", apps: {}, contracts: { backup: "2026-03-01" },
};

export function processing(c: Cell, expected: Parameters<typeof boundary>[2]): View {
  const b = boundary(c, Date.now(), expected);
  const recipients: View["recipients"] = [];
  const add = (key: string, kind: View["recipients"][number]["kind"], name: string, data: string, more: { host?: string; country?: string } = {}) => {
    const on = said.contracts[key], needs = ["hosting", "model", "backup", "mail", "agent", "tool"].includes(kind);
    recipients.push({ key, kind, name, data, ...more, outside: !!more.country && !EEA.includes(more.country), contract: !needs || on === "none" ? "notNeeded" : on ? "signed" : "missing", ...(on && on !== "none" ? { signed: on } : {}) });
  };
  add("hosting", "hosting", "Where your machines stand", "Everything on the cell lies on their disks");
  const models = b.models.providers.filter((p) => !p.inside && p.name);
  for (const p of models) add(`model/${p.name}`, "model", p.name, "What people and apps write to the AI, and what it reads to answer", { host: p.host, country: p.country });
  const agents = models.map((p) => `model/${p.name}`);
  for (const e of b.exits) {
    if (["web", "assistant", "support"].includes(e.kind) || (e.kind === "mail" && !e.host) || e.name === "ping") continue;
    const key = e.kind === "backup" || e.kind === "mail" ? e.kind : `${e.kind}/${e.name}`;
    if (e.kind === "agent" || e.kind === "tool") agents.push(key);
    add(key, e.kind as "backup", e.name, e.data, { host: e.host });
  }
  const kept = recipients.some((r) => r.key === "backup") ? ["backup"] : [];
  const activities: View["activities"] = c.apps.filter((a) => !a.owner && !a.copyOf).map((a) => {
    const s = said.apps[a.name], h = HOLDS[a.name];
    return {
      key: `app/${a.name}`, app: a.name, title: a.title || a.name, purpose: s?.purpose || a.usedFor || "", people: s?.people || h?.[0] || "", data: s?.data || h?.[1] || "", keeps: s?.keeps || "Until somebody deletes it in the app",
      to: [...models.filter((p) => p.users.some((u) => u.kind === "app" && u.name === a.name)).map((p) => `model/${p.name}`), ...(a.lastBackup ? kept : [])],
      says: s ? "person" as const : h ? "rule" as const : "nobody" as const, ...(s ? { by: "anna", saidAt: new Date().toISOString() } : {}),
    };
  });
  const own = (key: string, title: string, purpose: string, people: string, data: string, keeps: string, to: string[] = []) => activities.push({ key, title, purpose, people, data, keeps, to: [...to, ...kept], says: "platform" });
  own("accounts", "Accounts and sign-in", "So everyone gets into their apps, and nobody else does", "Staff and guests", "Names, mail addresses, groups, and when and from where each signed in", "An account goes 20 days after somebody left, sign-ins after 120 days");
  own("agents", "Conversations with the agents", "So people get help with their IT", "Staff and whoever they write about", "What was asked and answered, files, and what an agent noted about a person", "A year after the last word, files 30 days; everyone can delete theirs sooner", agents);
  own("audit", "Who changed what", "So it can be settled later who did what", "Staff, guests and support", "Names, what each did and when", "This year and the three before it");
  const open: View["open"] = [];
  if (!said.contact) open.push({ kind: "contact", text: "How can someone reach your company about their data?" });
  for (const a of activities) if (a.says === "nobody") open.push({ kind: "app", key: a.key, text: `Whose data does ${a.title} hold?` });
  for (const r of recipients) if (r.contract === "missing") open.push({ kind: "contract", key: r.key, text: r.key === "hosting" ? "Is there a data processing contract with the company that hosts your machines?" : `Is there a data processing contract with ${r.name}?${r.outside ? " They are based outside Europe, so it has to cover that too." : ""}` });
  if (!said.officer) open.push({ kind: "officer", text: "Who looks after data protection at your company?" });
  return {
    at: new Date().toISOString(), company: "Mueller Bau GmbH", contact: said.contact, officer: said.officer, activities, recipients, open,
    measures: [
      { title: "Encrypted on the way", says: "Pages, apps and mail between servers that can do it are reached over encrypted connections only.", fix: 0 },
      { title: "Each app kept apart", says: "Each app runs in a space of its own and reaches only what it needs.", fix: 0 },
      { title: "Backups encrypted", says: "Backups are encrypted before they leave.", fix: 0 },
      ...evidence(c, new Date(Date.now() - 90 * 86_400_000).toISOString(), null, []).sections.map((x) => ({ title: (!x.gaps.length && { changes: "Every change can be traced", audit: "Every action is recorded", backups: "Backups checked by restoring them", access: "Second factor on, no unused accounts", patches: "Updates come by themselves", vulnerabilities: "Known gaps closed where a fix exists" }[x.key as string]) || x.title, says: x.says, fix: x.gaps.length, ...(x.gaps[0] ? { page: x.gaps[0].page } : {}) })),
    ],
  };
}
