// Move out with all data (E-507) and bring a cell here (E-508) in the mock:
// one complete export of this cell from last month, one being written on
// "Export everything", and the export of another cell in the same backup
// target, which a move brings in step by step.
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
  { what: "The keys of your model providers", why: "they belong to your accounts there, and the cell never reads them back", todo: "Enter them again under Models on the new cell" },
];
const PAPERLESS_STOPPED =
  "The export of Paperless-ngx stopped after 38 minutes: the copy to the export made no progress for 10 minutes. The app runs as before; this export holds no complete copy of it. Export again, or ask Ops. Details: copy: rclone: 2026/11/09 04:12:31 ERROR : media/documents/originals/0004812.pdf: Failed to copy: write tcp 10.42.1.18:44120->10.43.0.9:9000: i/o timeout\nWarnings: BackOff: Back-off restarting failed container copy"
const total = (x: S["Export"]) => x.apps.reduce((s, a) => s + (a.bytes ?? 0) + (a.databaseBytes ?? 0) + (a.bucketBytes ?? 0), 0) + x.parts.reduce((s, p) => s + (p.bytes ?? 0), 0);

let exports: S["Export"][] | undefined;
let every = "";
let run: S["MoveRun"] | null = null;
let moved: S["MoveApp"][] = [];
let waiting: string[] = [];
const other = { folder: "acme-old.example-2026-12-09-2210", cell: "acme-old.example" };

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

function preview(): S["MoveInPreview"] {
  return {
    folder: other.folder,
    from: other.cell,
    completed: at(3 * DAY),
    apps: [
      { name: "nextcloud", title: "Nextcloud", what: "here", why: "an app of this name runs here already: it stays as it is", bytes: 31.8 * GB },
      { name: "plane", title: "Plane", what: "bring", bytes: 1.2 * GB },
      { name: "mattermost", title: "Mattermost", what: "bring", bytes: 6.4 * GB },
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

function start(by: string): S["MoveRun"] {
  const steps: S["MoveRun"]["steps"] = (["groups", "people", "settings", "knowledge", "mail", "apps"] as const).map((name) => ({ name, phase: "Pending", done: 0, total: 0 }));
  const r: S["MoveRun"] = { folder: other.folder, from: other.cell, by, started: at(0), phase: "Running", steps };
  const totals = [3, 8, 3, 17, 42_180, 2];
  let i = 0;
  const tick = setInterval(() => {
    const st = r.steps[i];
    if (!st) {
      clearInterval(tick);
      r.phase = "Completed";
      r.ended = new Date().toISOString();
      setTimeout(() => moved.forEach((a) => Object.assign(a, { phase: "Succeeded", message: "" })), 6000);
      return;
    }
    st.total = totals[i]!;
    st.phase = "Running";
    st.done = Math.min(st.total, st.done + Math.ceil(st.total / 2));
    if (st.done >= st.total) {
      st.phase = "Completed";
      if (st.name === "people") waiting = ["ben", "carla", "dina", "emil", "frida", "gus", "hanna", "ivo"];
      if (st.name === "apps")
        moved = [
          { name: "plane", title: "Plane", what: "bring", bytes: 0, phase: "Running", message: "bringing its data back from the export" },
          { name: "mattermost", title: "Mattermost", what: "bring", bytes: 0, phase: "Running", message: "installing the app" },
        ];
      i++;
    }
  }, 1500);
  return r;
}

// A folder an export deleted halfway left behind (E-520).
let leftovers = [{ folder: "example.com-2026-12-12-060211", why: "It holds no export.json: an export deleted halfway, one that never finished, or another cell's still being written." }];

/** Answers /v0/exports and /v0/move-in. */
export function moves(c: Cell, domain: string, method: string, a: string, b: string | undefined, d: string | undefined, body: Record<string, unknown>, me: string): unknown {
  exports ??= seed(domain);
  const key = `${method} ${[a, b && (b === "schedule" || b === "check" || b === "invites" ? b : ":folder"), d].filter(Boolean).join("/")}`;
  switch (key) {
    case "GET exports":
      return { target: { configured: c.backupTarget.configured, where: c.backupTarget.where }, every, exports, found: run ? [] : [{ folder: other.folder, cell: other.cell, completed: at(3 * DAY), apps: 4, people: 9, mailboxes: 9, bytes: 42.6 * GB }], leftovers };
    case "POST exports": {
      if (exports.some((x) => x.phase === "Running")) throw new Refused(409, `export ${exports[0]!.folder} is still being written; wait until it ends`);
      const x = write(c, domain);
      exports.unshift(x);
      return x;
    }
    case "PUT exports/schedule":
      every = String(body.every ?? "");
      return { every };
    case "GET exports/:folder":
      return exports.find((x) => x.folder === b) ?? (() => { throw new Refused(404, `no export ${b} of this cell`); })();
    case "DELETE exports/:folder":
      exports = exports.filter((x) => x.folder !== b);
      leftovers = leftovers.filter((x) => x.folder !== b);
      return undefined;
    case "GET exports/:folder/download":
      throw new Refused(409, "The mock keeps no files: in a cell this downloads the export as one zip.");
    case "POST move-in/check":
      if (body.folder !== other.folder) throw new Refused(404, `export ${String(body.folder)} is not in the backup target, or did not complete: it has no export.json`);
      return preview();
    case "POST move-in":
      if (run?.phase === "Running") throw new Refused(409, `export ${run.folder} is being brought in; wait until it ends`);
      run = start(me);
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
