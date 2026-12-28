// The company's domains and the records they need, for the page that sets them.
import type { components } from "./api/schema";
import type { Standing } from "../parts/Stand.svelte";

type S = components["schemas"];
export type Rec = S["DNSStep"];
export type Zone = S["DNS"]["zones"][number];
/** One domain: the one the apps are at, the one mail comes from, one the platform may set records in. */
export type Domain = { name: string; apps: boolean; mail: boolean; zone?: Zone };

export const recordKey = (r: Pick<Rec, "type" | "name">) => `${r.type}-${r.name}`;
export const domainKey = (name: string) => `domain:${name}`;
/** A domain mail could move to, looked at before it does. */
export const mailKey = (name: string) => `mail:${name}`;

export const stands: Record<Rec["state"], Standing> = {
  set: { say: "Set" },
  add: { say: "Missing", tone: "look" },
  change: { say: "Holds something else", tone: "look" },
  hand: { say: "Set it by hand", tone: "look" },
  spare: { say: "Not needed" },
  unknown: { say: "Nobody answered" },
};
export function domains(dns: S["DNS"] | undefined, server: S["MailServer"] | undefined): Domain[] {
  const names = [...new Set([server?.cellDomain, server?.domain, ...(dns?.zones.map((z) => z.zone) ?? [])].filter((n) => n !== undefined))];
  return names.map((name) => ({ name, apps: name === server?.cellDomain, mail: name === server?.domain, zone: dns?.zones.find((z) => z.zone === name) }));
}
/** What people type or paste: "https://Example.com/" is example.com. */
export const typed = (text: string) => text.trim().toLowerCase().replace(/^[a-z]+:\/\//, "").replace(/^.*@/, "").replace(/[/?#].*$/, "").replace(/\.$/, "");
export const isDomain = (name: string) => /^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$/.test(name);
