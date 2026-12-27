// A company's move from Microsoft 365 or Google Workspace (E-960) in words
// and pictures: what comes along, how far everyone is, and what stands at
// the company's domain. Where the move stands, and what to do about it, the
// API says itself. Pure, for the tests.
import type { components, paths } from "./api/schema";
import type { IconName } from "@cell/ui/icons";
import { bytes } from "./change.ts";

export type Switchover = components["schemas"]["Switchover"];
export type Move = NonNullable<Switchover["move"]>;
export type Provider = Move["provider"];
export type Person = Move["people"][number];
export type Team = Move["teams"][number];
export type Entry = Move["records"][number];
/** What an administrator brings back from the old provider. */
export type Give = paths["/v0/switchover/access"]["put"]["requestBody"]["content"]["application/json"];

export const PROVIDERS: { id: Provider; title: string; logo: string; files: string }[] = [
  { id: "microsoft", title: "Microsoft 365", logo: "microsoft", files: "OneDrive and SharePoint" },
  { id: "google", title: "Google Workspace", logo: "google", files: "Google Drive" },
];
export const providerOf = (id: Provider) => PROVIDERS.find((p) => p.id === id)!;

export const many = (n: number) => n.toLocaleString("en");
const counted = (n: number, one: string, more: string) => `${many(n)} ${n === 1 ? one : more}`;

/** The four stops of the way, and where the move is on it. */
export const STOPS = ["Let me in", "Choose", "Copy", "Switch"] as const;
const REACHED: Record<Move["stage"], number> = { connect: 0, look: 1, choose: 1, copy: 2, switch: 3, trail: 3, done: 4 };
export const reached = (m: Pick<Move, "stage" | "here" | "missing">) => (m.stage === "copy" && m.here && !m.missing ? 3 : REACHED[m.stage]);

/** A company comes over from here with all it has, by the name the API gives a mail provider. */
export const movable = (at?: string) => PROVIDERS.some((p) => at === p.title || at === p.title.split(" ")[0]);

/** What a page proposes where the caller's mail is at one of them and no move has begun. */
export function moveOffer(s?: Switchover) {
  if (!s?.found || s.move) return undefined;
  const from = providerOf(s.found).title;
  return { key: `move-${s.found}`, say: `I can bring your company here from ${from}.`, why: "People, mail, calendars, contacts and files. I only copy, and nobody notices until you say when.", yes: "Show me how", href: "/move" };
}

/** One kind of thing that comes along, as a stop between the old place and the new one. */
export type Kind = { key: "people" | "mail" | "dates" | "files"; icon: IconName; title: string; note: string; state: "rest" | "runs" | "waits" };

export function kindsOf(m: Move, mail: boolean): Kind[] {
  const t = m.totals, on = m.stage === "copy" || m.stage === "switch" || m.stage === "trail", over = m.stage === "done";
  const runs = on ? "runs" : "rest";
  const mails = Math.max(t.mails, t.mailsHere);
  const out: Kind[] = [{ key: "people", icon: "team", title: counted(t.people, "person", "people"), note: t.shared ? `and ${counted(t.shared, "shared address", "shared addresses")}` : "with their accounts", state: runs }];
  out.push(
    !mail && !over
      ? { key: "mail", icon: "mail", title: "Mail", note: "stays where it is", state: "waits" }
      : { key: "mail", icon: "mail", title: counted(mails, "mail", "mails"), note: on || over ? `${many(t.mailsHere)} here` : bytes(t.mailBytes), state: runs },
  );
  out.push({ key: "dates", icon: "clock", title: "Calendars, contacts", note: t.events || t.contacts ? `${counted(t.events, "appointment", "appointments")}, ${counted(t.contacts, "contact", "contacts")}` : "everyone's", state: runs });
  if (t.fileBytes) {
    const note = m.filesThere && over ? `still at ${m.title}` : !m.app && !over ? "wait for an app" : m.waitsFor && !t.filesHere ? `wait for ${m.waitsFor}` : on || over ? `${counted(t.filesHere, "file", "files")} here` : `from ${providerOf(m.provider).files}`;
    out.push({ key: "files", icon: "files", title: `${bytes(t.fileBytes)} of files`, note, state: m.filesThere || (!over && (!m.app || m.waitsFor)) ? "waits" : runs });
  }
  return out;
}

/** What needs a look first, then what moves, then what waits; who is here comes last. */
const ORDER: Person["state"][] = ["trouble", "copying", "waiting", "here", "stays"];
/** Within a state in the order they came in, so people stay together. */
export const byState = <T extends { state: Person["state"] }>(xs: T[]): T[] => [...xs].sort((a, b) => ORDER.indexOf(a.state) - ORDER.indexOf(b.state));

const KIND: Record<Person["kind"], string> = { person: "", shared: "shared mailbox", group: "mailing list" };

/** What one brings along, in a line: "4,180 mails, 2.1 GB of files". */
export function brings(p: Person): string {
  const parts = [KIND[p.kind], p.mails ? counted(p.mails, "mail", "mails") : "", p.fileBytes ? `${bytes(p.fileBytes)} of files` : "", p.kind === "group" && p.members?.length ? counted(p.members.length, "member", "members") : ""].filter(Boolean);
  return parts.join(", ") || "nothing there yet";
}

/** How far one is, in a line. */
export function progress(p: Person): string {
  if (p.says) return p.says;
  if (p.state === "waiting") return "Waits its turn";
  const mails = p.mail && (p.mails || p.mail.here) ? `${many(p.mail.here)}${p.state === "here" ? "" : ` of ${many(Math.max(p.mails, p.mail.here))}`} ${p.mails === 1 && p.mail.here === 1 ? "mail" : "mails"}` : "";
  const files = p.files && (p.files.here || p.fileBytes) ? counted(p.files.here, "file", "files") : "";
  return [mails, files].filter(Boolean).join(", ") || (p.kind === "group" ? "The list is here" : p.state === "here" ? "Here" : "On the way");
}

export type Piece = { key: string; icon: IconName; title: string; note: string; left: string[]; more: number; failed: boolean };
/** The parts of one, for who looks closer. */
export function partsOf(p: Pick<Person, "mail" | "files" | "dates">): Piece[] {
  const out: Piece[] = [];
  const add = (key: string, icon: IconName, title: string, x: Person["mail"], done: string) => {
    if (!x) return;
    const left = x.left ?? [];
    out.push({ key, icon, title, note: x.short ? "does not come over yet" : x.at || x.here ? done : "not begun yet", left, more: Math.max(0, (x.leftOver ?? 0) - left.length), failed: !!x.short });
  };
  add("mail", "mail", "Mail", p.mail, `${counted(p.mail?.here ?? 0, "mail", "mails")} here`);
  add("dates", "clock", "Calendar and contacts", p.dates ?? (p.mail?.events || p.mail?.contacts ? { ...p.mail, state: "done", left: [], leftOver: 0 } : undefined), `${counted((p.dates ?? p.mail)?.events ?? 0, "appointment", "appointments")}, ${counted((p.dates ?? p.mail)?.contacts ?? 0, "contact", "contacts")}`);
  add("files", "files", "Files", p.files, `${counted(p.files?.here ?? 0, "file", "files")} here`);
  return out;
}

/** Entries as the form of a domain's provider asks for them: the name without the domain, "@" for the domain itself. */
export function entryName(name: string, domain: string): string {
  const n = name.replace(/\.$/, "");
  return n === domain ? "@" : n.endsWith(`.${domain}`) ? n.slice(0, -domain.length - 1) : n;
}

/** What to mind with an entry, where a mistake would cost mail. */
export function entryNote(e: Entry, title: string): string {
  if (e.type === "MX") return `Take the entries of ${title} away in the same step: only this one stays.`;
  if (e.value.startsWith("v=spf1")) return "There is one that begins with v=spf1 already? Change that one: a second one breaks both.";
  if (e.name.startsWith("_dmarc.")) return "There is one already? Leave it as it is.";
  return "";
}

export const missingEntries = (m: Move, when: Entry["when"]) => m.records.filter((r) => r.when === when && !r.set);
