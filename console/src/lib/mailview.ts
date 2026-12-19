// The Mail page's facts (E-552), from the API only: how the own mail
// server stands as one statement and rows (the words of mailStates), and
// what went out today.
import type { components } from "./api/schema";
import type { IconName } from "../ds/icons";
import { mailStates } from "./mailhealth.ts";

type S = components["schemas"];
export type Tone = "ok" | "warn" | "neutral";
export type MailRow = { key: string; icon: IconName; title: string; note: string; tone: Tone; links?: { href: string; label: string }[] };

// mailStates speaks the old icon names; the new set has its own.
const ICON: Record<string, IconName> = { alert: "warn", shield: "shield", mail: "mail", server: "server", check: "check", lock: "lock", key: "key", clock: "log", users: "team", globe: "globe" };

function title(key: string, tone: Tone): string {
  if (key.startsWith("list-")) return "On a blocklist";
  switch (key) {
    case "unknown":
      return "Not checked this time";
    case "trust":
      return tone === "ok" ? "Receivers trust your mail" : "Receivers may not trust your mail";
    case "mx":
      return tone === "ok" ? "Mail to your domain comes here" : "Mail to your domain goes elsewhere";
    case "name":
      return "The server's name and address";
    case "lists":
      return "Blocklists";
    case "sts":
      return "Delivery policy";
    case "cert":
      return "Certificate for mail apps";
    default:
      return "Last check";
  }
}

/** How the own mail server's mail arrives, as the Delivery section says it. */
export function delivery(s: S["MailServer"], now = Date.now()): { statement: string; tone: Tone; rows: MailRow[] } {
  const rows = mailStates(s, now)
    .filter((m) => m.key !== "check")
    .map((m) => ({ key: m.key, icon: ICON[m.icon] ?? "info", title: title(m.key, m.tone), note: m.text, tone: m.tone, links: m.links }));
  const warn = rows.filter((r) => r.tone === "warn");
  const statement = rows.some((r) => r.key.startsWith("list-"))
    ? `${s.domain} is on a blocklist`
    : warn.some((r) => r.key === "trust")
      ? "Receivers may file your mail as spam"
      : warn.length
        ? warn.length === 1
          ? "One thing keeps mail from arriving well"
          : `${warn.length} things keep mail from arriving well`
        : "Receivers trust your mail";
  return { statement, tone: warn.length ? "warn" : "ok", rows };
}

/** What the senders sent today and how much came back. The API lists the 20 busiest senders, so a cell with more counts those. */
export function outToday(today: SenderDay[]): { sent: number; bounced: number } {
  return today.reduce((t, x) => ({ sent: t.sent + x.sent, bounced: t.bounced + x.bounced }), { sent: 0, bounced: 0 });
}

/** The senders with a limit of their own (E-541); 0 is no limit. */
export function ownLimits(s: S["MailSenders"] | undefined): { address: string; hour: number; day: number }[] {
  return (s?.own ?? []).flatMap((o) => (typeof o.address === "string" ? [{ address: o.address, hour: Number(o.hour) || 0, day: Number(o.day) || 0 }] : []));
}

/** A person's initials, for a face. */
export const initials = (n: string) =>
  n
    .split(/[\s.@_-]+/)
    .filter(Boolean)
    .map((w) => w[0]!.toUpperCase())
    .join("")
    .slice(0, 2) || "?";

/** A sender's day as listMailSenders writes it (its items are open objects in the schema). */
export type SenderDay = { address: string; sent: number; bounced: number; usual: number };
const num = (v: unknown) => (typeof v === "number" && Number.isFinite(v) ? v : 0);
export const senderDays = (today: Record<string, unknown>[] | undefined): SenderDay[] =>
  (today ?? []).flatMap((x) => (typeof x.address === "string" ? [{ address: x.address, sent: num(x.sent), bounced: num(x.bounced), usual: num(x.usual) }] : []));

// People who could have a mailbox and have none: active, not a script's or
// an agent's account, and not the account whose mailbox became a shared one
// of its name (E-573): that name is the shared mailbox's now.
export const withoutMailbox = <U extends { username: string; active: boolean; machine?: boolean; groups: string[] }>(users: U[], boxes: { name: string }[], shared: { name: string }[]): U[] =>
  users.filter((u) => u.active && !u.machine && !u.groups.includes("cell-agents") && !boxes.some((m) => m.name === u.username) && !shared.some((s) => s.name === u.username));

// Who of a shared mailbox's people the server lets in now (E-573): a locked
// person, or one without a mailbox of their own here, stays in its record
// but reads and sends nothing.
export function sharedUse(people: { sends: boolean; state: string }[]): { reads: number; sends: number } {
  const live = people.filter((p) => p.state === "reads");
  return { reads: live.length, sends: live.filter((p) => p.sends).length };
}
