// What is known of mailboxes and of what sends mail, for the page that sets them.
import type { components } from "./api/schema";

type S = components["schemas"];
export type Own = S["Mailbox"];
export type Shared = S["Mailboxes"]["shared"][number];
export type Senders = S["MailSenders"];
/** One address: a person's, a shared one, or one that only sends, such as an app's. */
export type Box = { key: string; address: string; name: string; own?: Own; shared?: Shared };

type Limit = { address: string; hour: number; day: number };
type Day = { address: string; sent: number; bounced: number; usual: number };
export const limitOf = (s: Senders | undefined, address: string) => (s?.own as Limit[] | undefined)?.find((o) => o.address === address);
export const todayOf = (s: Senders | undefined, address: string) => (s?.today as Day[] | undefined)?.find((o) => o.address === address);
export const heldOf = (s: Senders | undefined, address: string) => s?.held?.find((h) => h.address === address);
/** Every address that sends without a mailbox of its own. */
export function sendOnly(s: Senders | undefined, boxes: string[]): Box[] {
  const all = [...(s?.held ?? []), ...((s?.own ?? []) as Limit[]), ...((s?.today ?? []) as Day[])].map((x) => x.address!).filter((a) => a && !boxes.includes(a));
  return [...new Set(all)].sort().map((a) => ({ key: a, address: a, name: a.split("@")[0]! }));
}
/** What people type before the @: small letters, digits, and a few signs between them. */
export const local = (text: string) => text.trim().toLowerCase().split("@")[0]!;
export const works = (name: string) => /^[a-z0-9]([a-z0-9._-]*[a-z0-9])?$/.test(name);
