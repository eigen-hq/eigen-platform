// A company's move from Microsoft 365 or Google Workspace (E-960) in the
// mock, in the API's own words: it goes from the code at Microsoft to the
// last mail in about two minutes. A cookie opens it at one place and holds
// it there: document.cookie = "mock-move=here; path=/", with one of code,
// expired, link, key, google, allow, keyfile, look, choose, full, start, copy,
// trouble, entry, here, almost, waits, switch, trail, arrives, done, stopped, nomail;
// without an app that keeps files: bare, baretrail, bareend; over with something left: rest.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";
import { Refused } from "./server.ts";

type S = components["schemas"];
type Move = NonNullable<S["Switchover"]["move"]>;
type Person = Move["people"][number];
const [SEC, MIN, HOUR, DAY, MB, GB] = [1000, 60_000, 3_600_000, 86_400_000, 1024 ** 2, 1024 ** 3];
const at = (ago: number) => new Date(Date.now() - ago).toISOString();
const D = "mueller-bau.de";
const PAGE = "http://localhost:5210/move";

const PEOPLE: [string, string, number, number, number][] = [
  ["anna", "Anna Weber", 18_420, 6.1, 14.2], ["jonas", "Jonas Keller", 9_214, 2.4, 3.1], ["mira", "Mira Schulz", 12_077, 3.9, 8.8], ["lea", "Lea Hoffmann", 4_180, 1.1, 0.6], ["nina", "Nina Koch", 7_902, 2.2, 1.9],
  ["erik", "Erik Sommer", 2_318, 0.4, 0.2], ["paul", "Paul Richter", 5_550, 1.3, 2.4], ["jana.mueller", "Jana Müller", 31_006, 11.8, 22.5], ["klaus.mueller", "Klaus Müller", 40_112, 14.2, 9.7], ["sofia.brandt", "Sofia Brandt", 3_004, 0.7, 0.9], ["ali.demir", "Ali Demir", 6_731, 1.6, 4.4],
];
const people = (): Person[] => [
  ...PEOPLE.map(([u, name, mails, mb, fb]): Person => ({ address: `${u}@${D}`, name, kind: "person", take: true, username: u, had: ["anna", "jonas"].includes(u), mails, mailBytes: mb * GB, fileBytes: fb * GB, state: "waiting" })),
  { address: `tom.brandt@${D}`, name: "Tom Brandt", kind: "person", take: false, why: "Can no longer sign in at Microsoft 365, so probably left the company.", mails: 8_120, mailBytes: 2.2 * GB, fileBytes: 1.4 * GB, state: "stays" },
  { address: `scanner@${D}`, name: "Scanner", kind: "person", take: false, why: "Has no mailbox and no files there.", mails: 0, mailBytes: 0, fileBytes: 0, state: "stays" },
  { address: `info@${D}`, name: "Info", kind: "shared", take: true, members: ["anna", "jana.mueller"], mails: 22_410, mailBytes: 5.4 * GB, fileBytes: 0, state: "waiting" },
  { address: `rechnung@${D}`, name: "Rechnung", kind: "shared", take: true, members: ["jonas"], mails: 11_904, mailBytes: 3.3 * GB, fileBytes: 0, state: "waiting" },
  { address: `alle@${D}`, name: "Alle", kind: "group", take: true, members: PEOPLE.map((p) => p[0]), mails: 0, mailBytes: 0, fileBytes: 0, state: "waiting" },
];
const teams = (): Move["teams"] => [
  { id: "t1", name: "Baustellen", take: true, fileBytes: 41.5 * GB, members: ["anna", "mira", "ali.demir", "jana.mueller"], keeper: "anna", state: "waiting" },
  { id: "t2", name: "Verwaltung", take: true, fileBytes: 8.2 * GB, members: ["jonas", "klaus.mueller"], keeper: "jonas", state: "waiting" },
];
const records = (set: number): Move["records"] => {
  const r: [string, string, string, "now" | "day"][] = [
    ["TXT", `202612r._domainkey.${D}`, "v=DKIM1; k=rsa; p=MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAuR2x9mWqk0tY5bV1fJ7cQpZ3nLs8dGhXoT6eKvMzPiYrUaBwCqDlEjFgHtNsVx", "now"],
    ["MX", D, "10 mail.mueller-bau.example", "day"],
    ["TXT", D, "v=spf1 mx -all", "day"],
    ["TXT", `_dmarc.${D}`, `v=DMARC1; p=none; rua=mailto:postmaster@${D}`, "day"],
  ];
  return r.map(([type, name, value, when], i) => ({ type, name, value, when, set: i < set }));
};

type Run = { provider: "microsoft" | "google"; way: "code" | "link" | "key"; stage: Move["stage"]; since: number; people: Person[]; teams: Move["teams"]; sets: number; allow?: boolean; expired?: boolean; copying?: number; here?: number; switched?: number; arrives?: number; ended?: number; stopped?: boolean; full?: boolean; bare?: boolean; miss?: boolean; /** No file has come: the app takes none. */ waits?: boolean; noMail?: boolean; held?: string; by: string };
let run: Run | null = null;

function fresh(provider: Run["provider"], way: Run["way"], by: string): Run {
  return { provider, way, stage: "connect", since: Date.now(), people: people(), teams: teams(), sets: 0, by };
}
/** The move at one place, for looking at it. */
function held(where: string): Run {
  const google = ["google", "allow", "keyfile"].includes(where), r = { ...fresh(google ? "google" : "microsoft", where === "link" ? "link" : where === "key" || where === "keyfile" ? "key" : "code", "anna"), held: where, since: Date.now() - 5 * MIN };
  const to = (stage: Run["stage"], more: Partial<Run> = {}) => Object.assign(r, { stage }, more);
  const c = Date.now() - 3 * HOUR;
  if (where === "expired") r.expired = true;
  if (where === "allow") r.allow = true;
  if (where === "look") to("look");
  if (where === "choose" || where === "full") to("choose", { full: where === "full" });
  if (where === "start") to("copy", { copying: Date.now() - 2 * MIN });
  if (where === "copy" || where === "trouble") to("copy", { copying: c });
  if (where === "entry") to("copy", { copying: c, here: c + HOUR });
  if (where === "here") to("copy", { copying: c, here: c + HOUR, sets: 1 });
  if (where === "almost") to("copy", { copying: c, here: c + HOUR, sets: 1, miss: true });
  if (where === "waits") to("copy", { copying: c, here: c + HOUR, miss: true, waits: true });
  if (where === "switch") to("switch", { copying: c, here: c + HOUR, sets: 1 });
  if (where === "trail") to("trail", { copying: c, here: c, switched: Date.now() - 40 * MIN, sets: 1 });
  if (where === "arrives") to("trail", { copying: c, here: c, switched: Date.now() - DAY, arrives: Date.now() - 20 * HOUR, sets: 4 });
  if (where === "done") to("done", { copying: c, here: c, switched: Date.now() - 9 * DAY, arrives: Date.now() - 8 * DAY, ended: Date.now() - DAY, sets: 4 });
  if (where === "stopped") to("done", { copying: c, ended: Date.now() - MIN, stopped: true });
  const over = { copying: c, here: c, switched: Date.now() - 9 * DAY, arrives: Date.now() - 8 * DAY, sets: 4 };
  if (where === "bare") to("copy", { copying: c, here: c + HOUR, bare: true });
  if (where === "baretrail") to("trail", { ...over, bare: true });
  if (where === "bareend") to("done", { ...over, ended: Date.now() - DAY, bare: true });
  if (where === "rest") to("done", { ...over, ended: Date.now() - DAY, miss: true });
  return r;
}

const LONG: Partial<Record<Move["stage"], number>> = { connect: 14 * SEC, look: 7 * SEC, switch: 9 * SEC };
const COPY = 50 * SEC;
/** What happens by itself, sped up. */
function pass(r: Run) {
  if (r.held) return;
  const t = Date.now(), gone = t - r.since;
  const to = (stage: Run["stage"]) => ((r.stage = stage), (r.since = t));
  if (r.stage === "connect" && r.way === "code" && gone > LONG.connect!) {
    if (r.provider === "google" && !r.allow) return void ((r.allow = true), (r.since = t));
    to("look");
  } else if (r.stage === "look" && gone > LONG.look!) to("choose");
  else if (r.stage === "copy") {
    if (gone > 25 * SEC) r.sets = Math.max(r.sets, 1);
    if (gone > COPY) r.here ??= t;
  } else if (r.stage === "switch" && gone > LONG.switch!) (to("trail"), (r.switched = t));
  else if (r.stage === "trail" && !r.arrives) {
    r.sets = Math.min(4, 1 + Math.floor(gone / (12 * SEC)));
    if (r.sets > 1) r.arrives = t;
  } else if (r.stage === "trail") r.sets = 4;
}

const count = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
const part = (here: number, over: boolean, more = {}): S["SwitchoverPart"] => ({ state: over ? "done" : "running", read: here, here, round: 1, ...(over && { at: at(MIN) }), ...more });

function view(r: Run): S["Switchover"] {
  pass(r);
  const google = r.provider === "google", title = google ? "Google Workspace" : "Microsoft 365";
  const k = !r.copying ? 0 : r.here || r.stage === "done" ? (r.stopped ? 0.4 : 1) : r.held === "start" ? 0 : r.held ? 0.42 : Math.min(0.99, (Date.now() - r.since) / COPY);
  // One after another comes over; what is large takes longer.
  const taken = r.people.filter((p) => p.take), n = taken.length + r.teams.filter((t) => t.take).length;
  const shareOf = (i: number) => Math.max(0, Math.min(1, k * (n / 3) - i / 3 + k));
  const each = r.people.map((p): Person => {
    if (!p.take) return { ...p, state: "stays" };
    if (!r.copying) return { ...p, state: "waiting" };
    const s = shareOf(taken.indexOf(p)), over = s >= 1, bad = (r.held === "trouble" || r.miss) && !r.waits && p.username === "mira";
    const out: Person = { ...p, state: bad ? "trouble" : over ? "here" : s > 0 ? "copying" : "waiting" };
    if (s > 0 && p.kind !== "group") {
      out.mail = part(Math.round(p.mails * s), over, over && p.username === "jana.mueller" ? { left: ["Offer Hansen (58 MB), larger than a mail may be"], leftOver: 1 } : {});
      if (p.kind === "person" && !r.bare) {
        out.files = r.waits ? { ...part(0, true), state: "failed", short: true } : bad ? { ...part(812, false), state: "failed", short: true } : part(Math.round(p.fileBytes / (3 * MB) * s), over);
        if (over) out.dates = part(120, true, { events: 90 + p.name.length * 11, contacts: 20 + p.name.length * 7 });
      }
    }
    if (r.held === "start") out.says = "Ready here, the copy comes next";
    if (r.waits && p.kind === "person") Object.assign(out, { state: "waiting", says: "The mail is here. The files wait for Nextcloud." });
    if (r.bare && p.fileBytes) Object.assign(out, { state: "waiting", says: r.stage === "done" ? `The mail is here. The files are still at ${title}.` : "The mail is here. The files wait for an app here." });
    if (bad) out.says = r.stage === "done" ? `Not all of it came over. It is still at ${title}, and people can bring it along by hand.` : "Something does not come over yet. The platform tries again every few minutes, and nothing is lost: it is still there.";
    if (r.switched) out.invited = new Date(r.switched).toISOString();
    return out;
  });
  const groups = r.teams.map((t, i) => {
    const s = shareOf(taken.length + i), over = s >= 1;
    return { ...t, state: !t.take ? ("stays" as const) : !r.copying || s <= 0 ? ("waiting" as const) : over ? ("here" as const) : ("copying" as const), ...(r.copying && s > 0 && t.take && { files: part(Math.round((t.fileBytes / (4 * MB)) * s), over) }), ...(r.waits && t.take && { state: "waiting" as const, says: "The files wait for Nextcloud.", files: { ...part(0, true), state: "failed" as const, short: true } }), ...(r.bare && t.take && { state: "waiting" as const, says: r.stage === "done" ? `The files are still at ${title}.` : "The files wait for an app here.", files: undefined }) };
  });
  const on = each.filter((p) => p.take), sum = (f: (p: Person) => number) => on.reduce((x, p) => x + f(p), 0);
  const totals: Move["totals"] = {
    people: on.filter((p) => p.kind === "person").length, shared: on.filter((p) => p.kind !== "person").length, teams: groups.filter((t) => t.take).length,
    mails: sum((p) => p.mails), mailBytes: sum((p) => p.mailBytes), fileBytes: sum((p) => p.fileBytes) + groups.filter((t) => t.take).reduce((x, t) => x + t.fileBytes, 0),
    mailsHere: sum((p) => p.mail?.here ?? 0), filesHere: sum((p) => p.files?.here ?? 0) + groups.reduce((x, t) => x + (t.files?.here ?? 0), 0),
    events: sum((p) => p.dates?.events ?? 0), contacts: sum((p) => p.dates?.contacts ?? 0),
  };
  const percent = Math.min(r.waits || r.bare ? 31 : r.miss ? 96 : 100, Math.round(k * 100)), proven = !!r.noMail || r.sets > 0;
  let [says, what] = ["", ""], next: Move["next"];
  const connect: Move["connect"] = r.stage !== "connect" ? undefined : google
    ? r.allow ? { way: "script", allow: "https://admin.google.com/ac/owl/domainwidedelegation?clientIdToAdd=1" } : r.way === "key" ? { way: "key" } : { way: "script", shell: "https://shell.cloud.google.com/?show=terminal", script: `bash <<'END'\n# Makes a key with which the server of Mueller Bau GmbH may read what moves.\nset -eu\nproject="move-$(date +%s)"\ngcloud projects create "$project" --name "Move" --quiet\ngcloud services enable gmail.googleapis.com drive.googleapis.com --project "$project"\n…\nEND` }
    : r.way === "link" ? { way: "link", link: "https://login.microsoftonline.com/organizations/oauth2/v2.0/authorize?client_id=x" } : r.way === "key" ? { way: "key" } : r.expired ? { way: "code" } : { way: "code", code: "GX7KQ2MPL", url: "https://login.microsoft.com/device", expires: at(-12 * MIN) };
  if (r.stage === "connect") {
    [says, what] = r.allow ? ["One click at Google is left", "The key is here. Google wants you to allow it once; the page it opens is filled in already."] : [`Let the cell in at ${title}`, `It only reads there. Nobody notices anything, and nothing changes at ${title}.`];
    next = { text: "Enter the code at Microsoft and sign in as an administrator. The platform goes on by itself." };
  } else if (r.stage === "look") [says, what] = ["Looking at what you have there", "Who works there, how much mail and which files. This takes a minute or two, longer for a large company. You can close this page."];
  else if (r.stage === "choose") {
    says = `${count(totals.people, "person", "people")} and ${count(totals.shared, "shared mailbox", "shared mailboxes")} can come along`;
    what = r.full ? "All of it needs about 212 GB, and 96 GB are free on this server. Connect or book another one first, or leave something out." : `Everything is copied in the background while everyone goes on working at ${title}. Nobody notices, and you decide later when to switch.`;
    next = { text: "Start copying", operation: "copySwitchover" };
  } else if (r.stage === "copy") {
    [says, what] = [`${percent} % is here`, `About 4 hours to go. Everyone goes on working at ${title}. What is new there comes over too. On the way right now: the mail of Jonas Keller, the files of Anna Weber and 3 more.`];
    if (!percent) [says, what] = ["Getting ready to copy", `The accounts and mailboxes here are ready. Now the part that copies is starting. How long it takes shows as soon as a little of it is here. You can close this page, and everyone goes on working at ${title}.`];
    if (r.waits) {
      what = `All mail is here. No file has arrived in Nextcloud yet. The platform tries again every few minutes. Nothing is lost, all of it is still at ${title}.`;
      next = { text: "Give it a little time. If it stays like this, let the assistant look into it." };
    } else if (r.miss) {
      [says, what] = ["Almost everything is here", `Still missing: the files of Mira Schulz. The platform tries again every few minutes. Nothing is lost, all of it is still at ${title}.`];
      next = { text: "Give it a little time. If it stays like this, let the assistant look into it." };
    } else if (r.here && r.bare) {
      [says, what] = ["Everything but the files is here", `The files are still at ${title}, since no app here keeps files yet. Once there is one, they follow by themselves. You can also switch before that.`];
      next = { text: "Set up Nextcloud for the files", operation: "installApp" };
    } else if (r.here && !proven) {
      [says, what] = ["Everything is here", `There is no hurry: what is new comes over too. Before you switch, ${D} needs one more entry, and somebody else can add it for you.`];
      next = { text: "Add the entry where you manage your domain. The platform sees it within a minute or two." };
    } else if (r.here) {
      [says, what] = ["Everything is here. Switch when it suits you", `What is new at ${title} keeps coming over until then. Evenings and Fridays are good moments: people find an invite in their mailbox and start here the next morning.`];
      next = { text: "Switch now", operation: "switchOver" };
    }
  } else if (r.stage === "switch") [says, what] = ["Bringing over the last of it", "Then everyone gets an invite in the mailbox they know. This takes up to half an hour."];
  else if (r.stage === "trail") {
    [says, what] = r.arrives ? ["Your company works here now", `New mail arrives here. What still lands at ${title} comes over for another week, then the platform removes its access there and the move is done.`] : ["Now send your mail here", `New mail from outside still arrives at ${title}, and the platform brings it over every few minutes. Change the entries at your domain, and it arrives here right away.`];
    if (!r.arrives) next = { text: "Change the entries where you manage your domain. The platform sees it by itself." };
    if (r.bare) {
      what = `New mail arrives here, and what still lands at ${title} comes over too. The files are still at ${title}, since no app here keeps files yet. Once there is one, they follow by themselves.`;
      next ??= { text: "Set up Nextcloud for the files", operation: "installApp" };
    }
  } else if (r.bare) {
    [says, what] = [`The move is done, but the files are still at ${title}`, "No app here kept them. Bring them over before you end the contract there: a new move takes them along, and nothing comes twice."];
    next = { text: "Set up Nextcloud for the files", operation: "installApp" };
  } else if (r.miss) {
    [says, what] = ["The move is done, but not all of it came over", `Still at ${title}: the files of Mira Schulz. Bring it over before you end the contract there: a new move tries it again, and nothing comes twice.`];
    next = { text: "Bring the rest over with a new move", operation: "startSwitchover" };
  } else [says, what] = r.stopped ? ["The move was stopped", `Who and what came over until then is here. At ${title} nothing has changed.`] : ["The move is done", `Everything that came along is yours and stays here. You can end the contract with ${title} when you are ready.`];
  return {
    mail: !r.noMail,
    page: PAGE,
    move: {
      provider: r.provider, title, folder: google ? "Google Drive" : "OneDrive", stage: r.stage, says, what, next, by: r.by, started: at(26 * HOUR), connect, company: "Müller Bau GmbH", domain: D, percent, totals,
      room: r.stage === "choose" ? (r.full ? { needs: 212 * GB, free: 96 * GB, fits: false } : { needs: 212 * GB, free: 640 * GB, fits: true }) : undefined,
      people: r.stage === "connect" || r.stage === "look" ? [] : each, teams: r.stage === "connect" || r.stage === "look" ? [] : groups, app: r.bare ? undefined : { name: "nextcloud", title: "Nextcloud", url: "https://nextcloud.localhost" }, suggest: r.bare ? { name: "nextcloud", title: "Nextcloud" } : undefined, filesThere: r.bare || undefined,
      stays: ["Passwords: everyone chooses a new one with their invite.", ...(google ? ["Messages in Google Chat, and Google Forms and Sites.", "Google Docs, Sheets and Slides come as Word, Excel and PowerPoint files."] : ["Messages in Teams.", "OneNote notebooks come as files, not as notes to open here."]), "Who else may open a single file or folder, and links for people outside: its owner shares it again here. Teams keep their files together.", "Bookable rooms and devices: Meeting room 1, Van."],
      records: r.stage === "connect" || r.stage === "look" ? [] : records(r.sets), proven, missing: (r.miss && r.stage !== "done") || undefined, waitsFor: r.waits ? "Nextcloud" : undefined, copying: r.copying ? new Date(r.copying).toISOString() : undefined, here: r.here ? new Date(r.here).toISOString() : undefined, switched: r.switched ? new Date(r.switched).toISOString() : undefined, arrives: r.arrives ? new Date(r.arrives).toISOString() : undefined,
      ends: r.stage === "trail" ? at(-((r.arrives && !r.bare ? 6 : 60) * DAY)) : undefined, ended: r.ended ? new Date(r.ended).toISOString() : undefined, stopped: r.stopped, left: r.stage === "done",
    },
  };
}

let shown: Run | undefined;
/** Answers /v0/switchover. */
export function switchover(c: Cell, method: string, b: string | undefined, body: Record<string, unknown>, me: string, cookie: string | undefined): S["Switchover"] | undefined {
  const where = /(?:^|;\s*)mock-move=([a-z]+)/.exec(cookie ?? "")?.[1];
  if (where && where !== "nomail") {
    if (shown?.held !== where) shown = held(where);
  } else shown = undefined;
  const none = { page: PAGE, mail: where !== "nomail" && !!c.mail.ownServer, move: null, ...(process.env.MOCK_FOUND && { found: process.env.MOCK_FOUND as "microsoft" }) };
  const r = shown ?? run, answer = () => view(shown ?? run!);
  if (method === "GET") return r ? answer() : none;
  if (method === "POST" && !b) {
    const next = fresh(body.provider as Run["provider"], (body.way as Run["way"]) ?? "code", me);
    if (shown) Object.assign(shown, next, { held: shown.held });
    else run = next;
    return answer();
  }
  if (!r) throw new Refused(409, "No move is under way | It ended, or nobody started one. | Start it first (startSwitchover)");
  const to = (stage: Run["stage"], more: Partial<Run> = {}) => Object.assign(r, { stage, since: Date.now(), held: undefined }, more);
  if (method === "DELETE") {
    if (r.stage === "done" || !r.copying) run = null;
    else to("done", { stopped: true, ended: Date.now() });
    return undefined;
  }
  switch (b) {
    case "access":
      if (r.provider === "microsoft" && r.way === "link" && !String(body.address).includes("code=")) throw new Refused(400, "This is not the address I need | It carries no code, so Microsoft did not send you back yet. | Sign in with the link, then copy the whole address of the page that does not load");
      to("look");
      break;
    case "people":
      for (const p of [...r.people, ...r.teams]) {
        const id = "address" in p ? p.address : p.id;
        if ((body.take as string[] | undefined)?.includes(id)) p.take = true;
        if ((body.leave as string[] | undefined)?.includes(id)) p.take = false;
      }
      break;
    case "copy":
      to("copy", { copying: Date.now() });
      break;
    case "switch":
      to("switch");
      break;
    case "finish":
      to("done", { ended: Date.now() });
      break;
    default:
      throw new Refused(404, `There is nothing here | The address is not one of the platform's. | raw: ${method} /v0/switchover/${b}`);
  }
  return answer();
}
