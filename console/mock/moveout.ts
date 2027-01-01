// Move out with all data (E-507) and bring a cell here (E-508) in the mock:
// one complete export of this cell from last month, one being written on
// "Export everything", and the export of another cell in the same backup
// target, which a move brings in step by step; and the backups of a lost
// cell's apps in the same target (E-522), brought back the same way. Each
// app goes through its steps; one fails, to show how a failure reads.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";
import { Refused } from "./server.ts";

type S = components["schemas"];
const [MIN, DAY, MB, GB] = [60_000, 86_400_000, 1024 ** 2, 1024 ** 3];
const at = (ago: number) => new Date(Date.now() - ago).toISOString();
const stamp = (t: number, domain: string) => `${domain}-${new Date(t).toISOString().slice(0, 16).replace("T", "-").replace(":", "")}`;

type Part = S["Export"]["parts"][number];
type App = S["Export"]["apps"][number];

const apps = (): App[] => [
  { name: "bookstack", title: "BookStack", phase: "Completed", volumes: ["data"], files: 1_812, bytes: 412 * MB, database: "mariadb", databaseBytes: 38 * MB },
  { name: "forgejo", title: "Forgejo", phase: "Completed", volumes: ["data"], files: 48_210, bytes: 2.1 * GB, database: "postgres", databaseBytes: 96 * MB },
  { name: "nextcloud", title: "Nextcloud", phase: "Completed", volumes: ["data"], files: 92_455, bytes: 31.4 * GB, database: "postgres", databaseBytes: 410 * MB, keys: 2 },
  { name: "memos", title: "Memos", phase: "Completed", volumes: ["data"], files: 214, bytes: 61 * MB },
  { name: "paperless", title: "Paperless-ngx", phase: "Completed", volumes: ["data", "media"], files: 6_904, bytes: 3.8 * GB, database: "postgres", databaseBytes: 52 * MB },
  { name: "vaultwarden", title: "Vaultwarden", phase: "Completed", volumes: ["data"], files: 31, bytes: 9 * MB, keys: 1 },
  { name: "outline", title: "Outline", phase: "Completed", volumes: [], files: 0, bytes: 0, database: "postgres", databaseBytes: 74 * MB, bucket: true, bucketObjects: 1_208, bucketBytes: 880 * MB },
];
const parts = (): Part[] => [
  { name: "manifests", phase: "Completed", count: 12, bytes: 48_000 },
  { name: "people", phase: "Completed", count: 24, bytes: 9_800 },
  { name: "groups", phase: "Completed", count: 7, bytes: 2_100 },
  { name: "settings", phase: "Completed", count: 5, bytes: 900 },
  { name: "knowledge", phase: "Completed", count: 63, bytes: 410_000 },
  { name: "mail", phase: "Completed", count: 21, messages: 184_220, bytes: 11.2 * GB },
];
const left = (domain: string): S["ExportLeft"][] => [
  { what: "Every person's password and second factor", why: "nothing that signs in leaves a cell", todo: "On the new cell, press Send the invites: each person sets a new password and second factor" },
  { what: "The backup target and the backup key", why: "they belong to where this cell keeps its backups", todo: "Install the new cell with the same backup target to bring this export in; its backups then start anew" },
  { what: "The programs of standup, habits, huddle, polls, handbook", why: "they were built in this cell; their data and settings are in the export", todo: "On the new cell, deploy each again from its source under the same name before you bring the export in" },
  { what: `DNS records of outline.example.com, ${domain}`, why: "they point at this cell's address", todo: "Point them at the new cell: its Mail page and each app's page show every record" },
  { what: "The keys of your model providers", why: "they belong to your accounts there, and the cell never reads them back", todo: "Enter them again under AI on the new cell" },
];
const PAPERLESS_STOPPED =
  "The export of Paperless-ngx stopped after 38 minutes: the copy to the export made no progress for 10 minutes. Nothing in the app changed; this export holds no complete copy of it. Export again, or ask Ops. Details: copy: rclone: 2026/11/09 04:12:31 ERROR : media/documents/originals/0004812.pdf: Failed to copy: write tcp 10.42.1.18:44120->10.43.0.9:9000: i/o timeout\nWarnings: BackOff: Back-off restarting failed container copy"
const total = (x: S["Export"]) => x.apps.reduce((s, a) => s + (a.bytes ?? 0) + (a.databaseBytes ?? 0) + (a.bucketBytes ?? 0), 0) + x.parts.reduce((s, p) => s + (p.bytes ?? 0), 0);

let exports: S["Export"][] | undefined;
let every = "";
let run: S["MoveRun"] | null = null;
let moved: S["MoveApp"][] = [];
let waiting: string[] = [];
const other = { folder: "acme-old.example-2026-12-09-2210", cell: "acme-old.example" };
const HOUR = 60 * MIN;

// The backups of a lost cell's apps: three come back, one is locked with
// another backup key.
type Found = S["FoundBackups"];
const nightly = (app: string, n: number, size: number): Found["apps"][number]["backups"] =>
  Array.from({ length: n }, (_, i) => ({ name: `${(app.length * 40503 + i * 7919).toString(16)}c2a${i}`, at: at(5 * HOUR + i * DAY), bytes: Math.round(size * (1 - i / 50)), keys: true, database: app !== "uptimekuma" }));
const lostApps = (): Found["apps"] => [
  { name: "vikunja", title: "Vikunja", backups: nightly("vikunja", 7, 184 * MB) },
  { name: "etherpad", title: "Etherpad", backups: nightly("etherpad", 7, 62 * MB) },
  { name: "uptimekuma", title: "Uptime Kuma", backups: nightly("uptimekuma", 5, 21 * MB) },
  { name: "hedgedoc", title: "HedgeDoc", error: "its backups are locked with another backup key: install this cell with the lost cell's backup key (CELL_BACKUP_PASSWORD) to read them", backups: [] },
];
let found: Found | undefined;
function look(): Found {
  const apps = lostApps();
  return { checked: at(2 * MIN), looking: false, newest: apps[0]!.backups[0]!.at, bytes: apps.reduce((n, a) => n + (a.backups[0]?.bytes ?? 0), 0), apps };
}
const lostLeft: S["ExportLeft"][] = [
  { what: "People and groups", why: "they come back only while a cell is installed, and this one was installed without this backup target or found no accounts in it", todo: "Install this cell once more and name the backup target and the backup key right away: everyone then signs in as before. If the lost cell made an export into this target, you can bring that in instead. Otherwise add the people under Team: each app sees them as new, and an admin of the app gives them their old data" },
  { what: "The mailboxes", why: "their nightly copy is not an app's backup", todo: "On a cell with its own mail server, restore a copy under Backups, Mailboxes" },
  { what: "The knowledge and the cell's settings", why: "they come back with the people, or with an export", todo: "Share the knowledge again and set backups, updates and sign-in rules under their pages" },
  { what: "DNS records", why: "they point at the lost cell's address", todo: "Point them at this cell: each app's page shows its records" },
];
function lostPreview(f: Found): S["MoveInPreview"] {
  const apps = f.apps.map((a): S["MoveApp"] =>
    a.error ? { name: a.name, title: a.title, what: "skip", why: a.error, bytes: 0 } : { name: a.name, title: a.title, what: "bring", bytes: a.backups[0]!.bytes, data: true, backup: a.backups[0]!.name },
  );
  return { folder: "backups", from: "", completed: f.newest ?? at(0), apps, people: { total: 0, new: 0, here: [], admins: [] }, groups: 0, knowledge: 0, mail: { mailboxes: 0, messages: 0, bytes: 0 }, settings: false, left: lostLeft };
}

// Each app of a move walks its steps, one app at a time; failAt stops one
// at a step with its cause.
const appSteps = ["install", "keys", "files", "database", "start", "open"] as const;
const stepWords: Record<string, string> = { install: "installing the app", keys: "putting its keys back", files: "restoring its files", database: "loading its database", start: "starting it with its data" };
function walk(list: S["MoveApp"][], domain: string, failAt: Record<string, [string, string]> = {}) {
  const tick = setInterval(() => {
    const a = list.find((x) => x.phase === "Running" || x.phase === "Pending");
    if (!a) return clearInterval(tick);
    const fail = failAt[a.name];
    if (a.phase === "Pending") Object.assign(a, { phase: "Running", step: "install", message: stepWords.install });
    else if (fail && a.step === fail[0]) Object.assign(a, { phase: "Failed", message: fail[1] });
    else {
      const next = appSteps[appSteps.indexOf(a.step as (typeof appSteps)[number]) + 1]!;
      Object.assign(a, next === "open" ? { phase: "Succeeded", step: next, message: "", url: `https://${a.name}.${domain}` } : { step: next, message: stepWords[next] });
    }
  }, 1200);
}

function seed(domain: string): S["Export"][] {
  const t = Date.now() - 33 * DAY;
  const x: S["Export"] = { name: "export-1", folder: stamp(t, domain), phase: "Failed", message: "not complete: Paperless-ngx failed; the rest is in the folder", by: "anna", reason: "by anna", scheduled: false, started: at(33 * DAY), completed: at(33 * DAY - 41 * MIN), apps: apps(), parts: parts(), left: left(domain), bytes: 0 };
  // A copy that hung, as the watchdog ends it (E-520).
  x.apps[4] = { name: "paperless", title: "Paperless-ngx", phase: "Failed", message: PAPERLESS_STOPPED };
  x.bytes = total(x);
  return [x];
}

// A new export: the cell's parts at once, an app every few seconds.
function write(c: Cell, domain: string): S["Export"] {
  const t = Date.now();
  const x: S["Export"] = { name: `export-${t}`, folder: stamp(t, domain), phase: "Running", message: "copying", by: "anna", reason: "by anna", scheduled: false, started: at(0), apps: apps().map((a) => ({ name: a.name, title: a.title, phase: "Pending", message: "waiting for its turn" })), parts: [], left: [], bytes: 0 };
  const full = apps();
  let i = 0;
  const tick = setInterval(() => {
    if (i < full.length) {
      x.apps[i] = full[i]!;
      if (x.apps[i + 1]) x.apps[i + 1] = { ...x.apps[i + 1]!, phase: "Running", message: "copying its files" };
      if (i === 0) x.parts = parts();
      i++;
      x.bytes = total(x);
      return;
    }
    clearInterval(tick);
    Object.assign(x, { phase: "Completed", message: "complete", completed: new Date().toISOString(), left: left(domain), bytes: total(x) });
  }, 2500);
  void c;
  return x;
}

function preview(key = ""): S["MoveInPreview"] {
  return {
    folder: other.folder,
    from: other.cell,
    completed: at(3 * DAY),
    apps: [
      { name: "nextcloud", title: "Nextcloud", what: "here", why: "an app of this name runs here already: it stays as it is", bytes: 31.8 * GB },
      { name: "plane", title: "Plane", what: "bring", bytes: 1.2 * GB },
      { name: "mattermost", title: "Mattermost", what: "bring", bytes: 6.4 * GB },
      ...[["ben", "Mika"], ["carla", "Ada"]].map(([person, title]): S["MoveApp"] => ({ name: `assistant-${person}`, title: title!, bytes: 90 * MB, ...(key ? { what: "bring" } : { what: "skip", sealed: true, why: `it is locked, because it holds what ${person} told their assistant: enter the backup key of the old cell, from its emergency sheet, and it comes along` }) })),
      { name: "invoices", title: "invoices", what: "skip", why: "its program was built in the old cell: deploy it here again from its source; its data stays in the export", bytes: 220 * MB },
    ],
    people: { total: 9, new: 8, here: ["anna"], admins: ["anna", "ben"] },
    groups: 3,
    knowledge: 17,
    mail: { mailboxes: 9, messages: 42_180, bytes: 2.9 * GB },
    settings: true,
    left: left(other.cell).slice(0, 2),
  };
}

function start(by: string, domain: string): S["MoveRun"] {
  const steps: S["MoveRun"]["steps"] = (["groups", "people", "settings", "knowledge", "mail", "apps"] as const).map((name) => ({ name, phase: "Pending", done: 0, total: 0 }));
  const r: S["MoveRun"] = { folder: other.folder, from: other.cell, by, started: at(0), phase: "Running", steps };
  const totals = [3, 8, 3, 17, 42_180, 2];
  // The platform restarts while the mail comes in, and the move goes on (E-631).
  setTimeout(() => (r.resumed = 1), 8000);
  let i = 0;
  const tick = setInterval(() => {
    const st = r.steps[i];
    if (!st) {
      clearInterval(tick);
      r.phase = "Completed";
      r.ended = new Date().toISOString();
      return;
    }
    st.total = totals[i]!;
    st.phase = "Running";
    st.done = Math.min(st.total, st.done + Math.ceil(st.total / 2));
    if (st.done >= st.total) {
      st.phase = "Completed";
      if (st.name === "people") waiting = ["ben", "carla", "dina", "emil", "frida", "gus", "hanna", "ivo"];
      if (st.name === "apps") {
        moved = [
          { name: "plane", title: "Plane", what: "bring", bytes: 1.2 * GB, data: true, keys: 3, phase: "Pending", change: "plane-install-7xk2p", restore: "plane-move-in" },
          { name: "mattermost", title: "Mattermost", what: "bring", bytes: 6.4 * GB, data: true, keys: 1, phase: "Pending", change: "mattermost-install-q9d4m", restore: "mattermost-move-in" },
          { name: "invoices", title: "invoices", what: "skip", why: "its program was built in the old cell: deploy it here again from its source; its data stays in the export", bytes: 220 * MB },
        ];
        walk(moved, domain);
      }
      i++;
    }
  }, 1500);
  return r;
}

// A folder an export deleted halfway left behind (E-520).
let leftovers = [{ folder: "example.com-2026-12-12-060211", state: "unfinished", why: "It was never finished or was deleted halfway, or another cell is writing it right now." }, { folder: "example.com-2026-11-20-220129", state: "old", why: "It was made by an early version of the platform, which did not save the apps' keys yet.", cell: "example.com", completed: "2026-11-20T22:14:00Z" }];

/** Answers /v0/exports and /v0/move-in. */
export function moves(c: Cell, domain: string, method: string, a: string, b: string | undefined, d: string | undefined, body: Record<string, unknown>, me: string): unknown {
  exports ??= seed(domain);
  found ??= look();
  const key = `${method} ${[a, b && (b === "schedule" || b === "check" || b === "invites" || b === "backups" ? b : ":folder"), d].filter(Boolean).join("/")}`;
  switch (key) {
    case "GET exports":
      return { target: { configured: c.backupTarget.configured, where: c.backupTarget.where }, every, exports: c.sample ? [] : exports, found: run || !c.backupTarget.configured ? [] : [{ folder: other.folder, cell: other.cell, completed: at(3 * DAY), apps: 4, people: 9, mailboxes: 9, bytes: 42.6 * GB }], leftovers: c.sample ? [] : leftovers };
    case "POST exports": {
      if (exports.some((x) => x.phase === "Running")) throw new Refused(409, `export ${exports[0]!.folder} is still being written; wait until it ends`);
      const x = write(c, domain);
      exports.unshift(x);
      // The final export: from now on mail from outside waits at its senders (E-630).
      const own = c.mail.ownServer;
      if (body.final && own) c.mail = { ...c.mail, ownServer: { ...own, pausedSince: own.pausedSince ?? x.started } };
      return x;
    }
    case "PUT exports/schedule":
      every = String(body.every ?? "");
      return { every };
    case "GET exports/:folder":
      return exports.find((x) => x.folder === b) ?? (() => { throw new Refused(404, `This export is not there any more | It was deleted, or belongs to another cell. | Make a new one (createExport) | raw: folder ${b}`); })();
    case "DELETE exports/:folder":
      exports = exports.filter((x) => x.folder !== b);
      leftovers = leftovers.filter((x) => x.folder !== b);
      return undefined;
    case "POST exports/:folder/download":
      if (![...exports, ...leftovers].some((x) => x.folder === b)) throw new Refused(404, `This export is not there | Its folder was deleted, or the export never finished. | Make a new export (createExport) | raw: folder ${b}`);
      return undefined;
    case "GET move-in/backups":
      return c.backupTarget.configured ? found : { ...found, apps: [], bytes: 0, newest: undefined };
    case "POST move-in/backups":
      found.looking = true;
      setTimeout(() => (found = look()), 4000);
      return found;
    case "POST move-in/check":
      if (body.backups) return lostPreview(found);
      if (body.folder !== other.folder) throw new Refused(404, `export ${String(body.folder)} is not in the backup target, or did not complete: it has no export.json`);
      if (body.key === "wrong") throw new Refused(400, "This key does not open the assistants");
      return preview(body.key as string);
    case "POST move-in":
      if (run?.phase === "Running" || moved.some((x) => x.phase === "Running" || x.phase === "Pending")) throw new Refused(409, "another move is being brought in; wait until it ends");
      if (body.backups) {
        run = { folder: "backups", from: "", by: me, started: at(0), phase: "Completed", steps: [{ name: "apps", phase: "Completed", done: 3, total: 3 }] };
        moved = lostPreview(found).apps.map((x) => (x.what === "bring" ? { ...x, phase: "Pending", change: `${x.name}-install-${x.backup!.slice(0, 5)}`, restore: `${x.name}-move-in` } : x));
        walk(moved, domain, { etherpad: ["database", 'its database did not load: PostgreSQL refused the dump (role "etherpad" does not exist)'] });
        found = { ...found, apps: [] };
        return run;
      }
      run = start(me, domain);
      return run;
    case "GET move-in":
      return { run, apps: moved, waiting };
    case "POST move-in/invites": {
      if (!waiting.length) throw new Refused(409, "everyone the move brought in has signed in already, or no move ran since the platform last started");
      const out = waiting.map((username, i) => (i === 7 ? { username, mailed: false, link: `https://console.${domain}`, password: "QJ7RM2KXWT4HZ9PB" } : { username, mailed: true, expires: new Date(Date.now() + 7 * DAY).toISOString() }));
      waiting = [];
      return out;
    }
  }
  throw new Refused(404, `No route ${method} /v0/${[a, b, d].filter(Boolean).join("/")}.`);
}

const serverLast = (c: Cell) => [...c.nodes.filter((n) => n.role !== "server").map((n) => n.name).sort(), ...c.nodes.filter((n) => n.role === "server").map((n) => n.name)];

// Ending the cell (E-1430). An order that lets nothing stay fails after a
// few seconds, so that this can be seen too; the others stay under way.
let ending: S["EndPlan"]["ordered"];
// What each choice means, as internal/api/ending.go words it.
function endWays(c: Cell, backups: string, places: string[]): S["EndPlan"]["ways"] {
  const apps = `${c.apps.filter((a) => !a.owner && !a.copyOf).length} apps`, mail = c.mail.ownServer?.domain;
  const kept: S["EndPart"][] = backups
    ? [{ about: "backups", says: `The backups in ${backups}` }, ...(exports!.length ? [{ about: "exports" as const, says: exports!.length === 1 ? "1 export" : `${exports!.length} exports` }] : []), ...(places.length ? [{ about: "copies" as const, says: `The copies in ${places.join(", ")}` }] : [])]
    : [];
  const x = exports!.find((e) => e.completed), sheet = c.backupTarget.sheet;
  const paper = (says: string, needed: boolean): S["EndSave"][] => (backups && sheet ? [{ kind: "sheet", says, ready: !!sheet.current, at: sheet.at, needed }] : []);
  const rent: S["EndPart"] = { about: "rent", says: "Rented servers, storage and domains, until you cancel them" };
  return [
    {
      stays: "data", says: "You are about to stop the cell", final: false, back: "One command on the server restores everything, months later too. Keep the server: the data goes with it.",
      goes: [{ about: "apps", says: `${apps}, and the agents` }, { about: "people", says: "Sign-in for 24 people" }, ...(mail ? [{ about: "mail" as const, says: `Mail for ${mail}` }] : [])],
      remains: [{ about: "data", says: "All data, on the server" }, ...kept],
      save: paper("The emergency sheet. If this server breaks meanwhile, it restores everything on another.", false),
    },
    ...(backups
      ? [{
          stays: "backups" as const, says: "You are about to delete the cell from its servers", final: true, back: "The emergency sheet restores the cell from the backups, on any server. Without the sheet nobody can open them.",
          goes: [{ about: "data" as const, says: "All data on the servers" }, { about: "since" as const, says: "What people did since the last backup" }],
          remains: [...kept, rent],
          save: paper("The emergency sheet. It holds the only key to your backups.", true),
        }]
      : []),
    {
      stays: "nothing", says: "You are about to delete everything, for good", final: true, back: "Nobody can restore any of this, and neither can we.",
      goes: [{ about: "apps", says: `${apps}, with every file and entry in them` }, { about: "people", says: "The accounts of 24 people" }, ...(mail ? [{ about: "mail" as const, says: `The mailboxes of ${mail}` }] : []), ...kept],
      remains: [rent],
      save: backups
        ? [{ kind: "export", says: "Everything as one download: files, databases, mail and accounts, readable without the platform.", ready: !!x && Date.now() - Date.parse(x.completed!) < DAY, at: x?.completed, needed: false, folder: x?.folder, bytes: x?.bytes, running: exports!.some((e) => e.phase === "Running") }]
        : [],
    },
  ];
}
export function endPlan(c: Cell, domain: string, hosted: boolean, by: string, order?: { stays: "data" | "backups" | "nothing"; domain: string; withoutSheet?: boolean }): S["EndPlan"] {
  exports ??= seed(domain);
  if (order) {
    if (order.domain.toLowerCase() !== domain) throw new Refused(400, `That is not this cell's address | Typing it makes sure that the right cell ends. | Type ${domain} and try again.`);
    if (order.stays === "backups" && c.backupTarget.sheet && !c.backupTarget.sheet.current && !order.withoutSheet) throw new Refused(409, "Nobody could open the backups afterwards | Their key goes with the cell, and nobody has the emergency sheet that holds it. | Download the sheet first and keep it outside the cell (createEmergencySheet)");
    ending = { stays: order.stays, by, at: at(0) };
  }
  const failed = ending?.stays === "nothing" && Date.now() - Date.parse(ending.at) > 8000;
  const t = c.backupTarget;
  return {
    domain, machines: serverLast(c), backups: t.configured ? t.where : undefined, places: (t.places ?? []).map((p) => p.title || p.name), exports: exports.length,
    plan: hosted ? { name: "Example Hosting", url: "https://hosting.example/account" } : undefined,
    ways: endWays(c, t.where ?? "", (t.places ?? []).map((p) => p.title || p.name)),
    command: "curl -fsSL https://get.eigen-platform.com | bash",
    ordered: failed ? undefined : ending,
    failed: failed ? { what: "The storage did not delete all of the backups. The cell and its data are still here, part of the backups may be gone.", todo: "Look at the storage whether something protects them from being deleted, then try again. Or let the backups stay and delete them there yourself.", raw: "AccessDenied: object is locked until 2027-01-31" } : undefined,
  };
}

// The plan for moving the whole cell or leaving for good (E-616), as the
// API works it out: here from the newest complete export, this cell's two
// machines and its own mail server. With MOCK_HOSTED a host runs it, whose
// storage holds the backups and whose naming service gave it its address
// (E-651).
export function outPlan(c: Cell, domain: string, leave: boolean, hosted: boolean): S["MoveOutPlan"] {
  exports ??= seed(domain);
  const x = exports.find((e) => e.phase === "Completed");
  const takes: S["MoveOutPlan"]["takes"] = { apps: c.apps.length, people: 24, mailboxes: 0, bytes: 0 };
  let exportMin = 0;
  if (x) {
    takes.apps = x.apps.length;
    takes.bytes = total(x);
    takes.people = x.parts.find((p) => p.name === "people")?.count ?? 0;
    takes.mailboxes = x.parts.find((p) => p.name === "mail")?.count ?? 0;
    exportMin = Math.ceil((Date.parse(x.completed!) - Date.parse(x.started!)) / MIN);
    takes.export = { folder: x.folder, completed: x.completed!, minutes: exportMin };
  }
  const mail = c.mail.ownServer?.domain ?? "", paused = c.mail.ownServer?.pausedSince;
  const fresh = !!x && Date.now() - Date.parse(x.completed!) < DAY && (!mail || (!!paused && x.started! >= paused));
  const utc = (iso: string) => `${iso.slice(0, 16).replace("T", " ")} UTC`;
  const bring = 2 + Math.floor(takes.bytes / (30 * MB) / 60);
  const machines = serverLast(c);
  const steps: S["MoveOutPlan"]["steps"] = [
    {
      id: "export", title: "Take the final export", where: "here", minutes: exportMin, state: fresh ? "done" : "later",
      says:
        (fresh
          ? `Your export from ${utc(x!.completed!)} is complete. Export again right before you go on: what people changed since is not in it.`
          : `Tell people to stop working first: what they change after it stays behind.${mail && !paused ? " Mail from outside waits meanwhile, so none is lost." : ""}`) +
        (paused ? ` Mail from outside waits at its senders since ${utc(paused)}; they try again for a few days. If you stay after all, take mail again.` : ""),
    },
  ];
  const end = { id: "end" as const, where: "machines" as const, state: "later" as const, command: "sudo cell-remove --purge", machines: machines.slice(-1), minutes: 2 * machines.length,
    says: `It deletes the cell with all its data here${machines.length > 1 ? ", on the machines that joined too," : ""} and proves it. Your backups and exports stay.` };
  const host = "Example Hosting";
  if (hosted)
    steps.unshift({
      id: "target", title: "Set a backup target of your own", where: "here", state: "later",
      says: `Your backups and exports lie in storage of ${host}, which ends with your plan. Set one of your own under Backups first${leave ? ", or download the export below before you end the plan." : ": the final export goes there, and the new cell uses it too."}`,
    });
  const ends = (title: string): S["MoveOutPlan"]["steps"][number] =>
    hosted
      ? { id: "plan", title: `End your plan at ${host}`, where: "host", state: "later", says: `${leave ? `Your plan goes on until you end it there. ${host} then deletes` : `Look around the new cell first. Then end the plan there: ${host} deletes`} this cell with its servers and what is on them. On a machine of your own that joined this cell, run sudo cell-remove before.` }
      : { ...end, title };
  const people = `${takes.people} people`;
  let notice: string[], risks: string[];
  if (leave) {
    steps.push(
      { id: "keep", title: "Keep the export where you want it", where: "here", state: "later", says: "It lies beside your backups, and Download gives it to you as one zip. Its README says what is where." },
      ...(mail ? [{ id: "mail" as const, title: "Point your mail elsewhere", where: "dns" as const, state: "later" as const, says: `Set the MX record of ${mail} to your new mail provider within a day or two, so that waiting mail arrives there. Then bring the mailboxes there from the export's mail folder.` }] : []),
      ends("Remove the cell from your servers"),
    );
    notice = [`Sign-in and every app end for ${people}.`, ...(mail ? [`Mail to ${mail} waits a few days for your new mail provider. Without one, senders get it back.`] : [])];
    risks = ["The last step deletes the cell with all its data. Nobody can undo it: your backups and exports are what is left.", "What people change after the final export is lost."];
  } else {
    steps.push(
      { id: "server", title: "Get the new server ready", where: "new", state: "later", says: "Ubuntu 24.04 or 26.04 with root access, and at least as much memory and disk as this cell has. The installation guide names the ports." },
      hosted
        ? { id: "address", title: "Give the new server this cell's name", where: "new", state: "later", command: "sudo install -D -m 600 names.env /etc/cell/names.env", says: "Download names.env here and put it on the new server before you install there, or give it to your host. The install takes the name over: from then on it leads to the new server, this one leaves it alone, and this console is away." }
        : { id: "address", title: `Point ${domain} at the new server`, where: "dns", state: "later", says: `At your DNS provider, set *.${domain} to the new server's address (A, and AAAA if it has one). From then on this console is away.` },
      { id: "install", title: "Install the cell on the new server", where: "new", state: "later", minutes: 20, command: `curl -fsSL https://get.eigen-platform.com |${hosted ? "" : ` CELL_DOMAIN=${domain}`} bash`, says: "As root on the new server. Then set the same backup target in its console, under Backups. Your host can do both for you." },
      { id: "bring", title: "Bring everything in", where: "new", state: "later", minutes: bring, says: "In the new console: Backups, Restore something, Everything, Move or bring a cell here, your export, Bring it all in. Then Send the invites." },
      ends("End the cell here"),
    );
    const quiet = exportMin + 20 + bring;
    notice = [
      exportMin
        ? `Apps, sign-in and this console are away for about ${quiet < 60 ? `${quiet} minutes` : `${Math.floor(quiet / 60)} hour${quiet >= 120 ? "s" : ""} ${quiet % 60} minutes`}.`
        : "Apps, sign-in and this console are away until the new cell runs.",
      `Each of the ${people} sets a new password from an invite and connects their phone again.`,
      ...(mail ? [`Mail to ${mail} waits during the move and arrives at the new cell by itself.`] : []),
      hosted ? `The address ${domain} stays, when the new server gets this cell's name.` : `The address ${domain} stays.`,
    ];
    risks = ["What people change after the final export stays behind.", ...(mail ? [`Some senders wait only a day for an answer: point ${domain} at the new server within a day of the final export.`] : [])];
  }
  if (hosted) risks.unshift(`The export is lost with your plan at ${host} while it lies in its storage.`);
  const next = steps.findIndex((s) => s.state !== "done");
  if (next >= 0) steps[next]!.state = "next";
  return { for: leave ? "leave" : "export", domain, named: hosted, plan: hosted ? { name: host, url: "https://hosting.example/account" } : undefined, takes, quiet: exportMin ? exportMin + (leave ? 0 : 20 + bring) : 0, mailPaused: paused, notice, risks, left: left(domain), steps };
}

// The move to a new server (E-1862) in the mock: it goes through its steps
// in half a minute and stops answering, as a cell does that moved. With
// MOCK_MOVE=fails a backup does not work.
let moving: { by: string; at: number; stopping?: number } | undefined;
let stopped = "";
// Where the backups lay when somebody saved the page for the new server.
let pageFor: string | undefined;
export const savedPage = (c: Cell) => void (pageFor = c.backupTarget.where);
let told: S["MoveOutPlan"]["told"];
const PHASES = [["apps", 10], ["doors", 3], ["rest", 7], ["platform", 4], ["stops", 6]] as const;
export function movePlan(c: Cell, domain: string): S["MoveOutPlan"] {
  const mail = c.mail.ownServer?.domain, sheet = pageFor === c.backupTarget.where;
  let run: S["MoveOutRun"] | undefined = stopped ? { done: 0, of: 0, failed: stopped, raw: "paperless-move-1798640000a: restic: no space left on device" } : undefined;
  if (moving) {
    let t = (Date.now() - moving.at) / 1000;
    const base = { by: moving.by, at: at(Date.now() - moving.at) };
    if (process.env.MOCK_MOVE === "fails" && t > 6) {
      moving = undefined;
      stopped = "The backup of Paperless-ngx did not work: without it the data would not arrive on the new server. This server goes on as before. Open its page and set it right, then start the move again.";
      return movePlan(c, domain);
    }
    if (moving.stopping && Date.now() - moving.stopping > 3000) {
      moving = undefined;
      return movePlan(c, domain);
    }
    for (const [step, long] of PHASES) {
      if (t < long) {
        const of = step === "apps" || step === "rest" ? 12 : step === "platform" ? 2 : 0;
        run = { ...base, step, of, done: Math.floor((of * t) / long), ...(step === "apps" ? {} : { quiet: new Date(moving.at + 10_000).toISOString() }), ...(moving.stopping ? { stopping: true } : {}) };
        break;
      }
      t -= long;
    }
    if (!run?.at && t > 30) {
      moving = undefined; // so that the mock can be used again
      return movePlan(c, domain);
    }
    if (!run?.at) throw new Refused(503, "The server has moved");
  }
  const next = (yes: boolean, done = false) => (done ? "done" : yes ? "next" : "later") as "done" | "next" | "later";
  const here = "203.0.113.10";
  return {
    for: "move", domain, named: false, takes: { apps: c.apps.length, people: 24, mailboxes: 0, bytes: 0 }, quiet: 45, run, told, needs: { memory: 32, disk: 160 }, left: [],
    entries: [
      { type: "A", name: `*.${domain}`, now: here, old: here, for: "every address of the cell", zone: domain },
      { type: "A", name: `mail.${domain}`, now: here, old: here, for: "its own entry beside the one with the star" },
      ...(mail ? [{ type: "TXT", name: mail, now: `v=spf1 ip4:${here} -all`, old: here, for: `who may send mail for ${mail}` }] : []),
    ],
    notice: ["Apps, sign-in and this console are away for about 45 minutes.", "Everyone signs in as before, with the same password and phone.", `The address ${domain} stays.`, ...(mail ? [`Mail to ${mail} waits meanwhile and arrives on the new server by itself.`] : [])],
    risks: [...(mail ? ["Some senders wait only a day: start the new server within a day."] : []), "If you go back to this server later, what people did on the new one stays there."],
    steps: [
      { id: "server", title: "Rent the new server", where: "new", state: next(!run?.at, !!run?.at), says: `Empty, with Ubuntu 24.04, 32 GB of memory and 160 GB of disk. Open the same ports as on this one, port 25 for outgoing mail too, and set its reverse DNS to mail.${domain}.`, reverseDns: `mail.${domain}` },
      { id: "sheet", title: "Save the page for the new server", where: "here", state: next(true, sheet), says: "It has every step from here on, the command and the code. This console is away then. Whoever has the page can read all your backups." },
      { id: "tell", title: "Tell your people", where: "here", state: next(true, !!told || !!run?.at), says: "They get a mail with the time and how long it takes." },
      { id: "go", title: "Start the move", where: "here", minutes: 10, state: next(sheet), says: "The cell saves everything while people work, then shuts the apps, saves the rest and stops. Nothing is deleted." },
      { id: "address", title: "Change your DNS entries", where: "dns", state: "later", says: "Once this server has stopped, put the new server's address in place of this one's. The page for the new server lists them too." },
      { id: "install", title: "Start the new server", where: "new", state: "later", minutes: 35, command: "curl -fsSL https://get.eigen-platform.com | sudo bash", says: "It asks for the code on your page and brings everything back by itself." },
      { id: "end", title: "Delete the old server", where: "machines", state: "later", command: "sudo cell-remove --purge", machines: serverLast(c).slice(-1), says: "Once you are sure of the new one. Until then you can go back; the page says how." },
    ],
  };
}
export function startMove(c: Cell, domain: string, by: string): S["MoveOutPlan"] {
  if (pageFor !== c.backupTarget.where) throw new Refused(409, "You do not have the page for the new server yet | This console is away from the last step on, and the new server asks for the code on that page. | Download it first (createEmergencySheet)");
  stopped = "";
  moving = { by, at: Date.now() };
  return movePlan(c, domain);
}
export function stopMove(c: Cell, domain: string): S["MoveOutPlan"] {
  if (moving) moving.stopping = Date.now();
  return movePlan(c, domain);
}
export function tellMove(c: Cell, domain: string, to?: string): S["MoveOutPlan"] {
  if (to && Date.parse(to) <= Date.now()) throw new Refused(400, "That time is over | People need to know before the apps are away. | Pick a later one.");
  told = to ? { at: to, people: 24 } : undefined;
  return movePlan(c, domain);
}
