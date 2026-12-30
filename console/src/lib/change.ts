// A change request in plain words: what it does, in which steps, and what
// protects the app while it runs (docs/architecture.md: snapshot, change,
// health check, rollback on failure).
import { byWhom, personName } from "./who.ts";
import { reachRows, type Outbound } from "./reach.ts";
import type { components } from "./api/schema";
import { groupNames } from "./groupname.ts";
import { decimal } from "./text.ts";
import { clock24, dayIn } from "./time.ts";

export type Change = components["schemas"]["ChangeRequest"];
type Check = Change["checks"][number];

export const obj = (v: unknown): Record<string, unknown> => (v && typeof v === "object" && !Array.isArray(v) ? (v as Record<string, unknown>) : {});

/** The groups a change gives the app, if it sets them. */
export function groupsOf(c: Change): string[] | undefined {
  const p = obj(c.patch);
  const g = obj(p.access).groups;
  return Array.isArray(g) ? [...new Set(g.filter((x): x is string => typeof x === "string"))] : undefined;
}

/** A digest as people compare it: sha256 and its first twelve digits. */
export const shortDigest = (d: string) => d.replace(/^(sha256:[0-9a-f]{12})[0-9a-f]*$/, "$1");

/** The image an install or update fixes its version to (E-417), "" when it names none. */
export function pinOf(c: Change): string {
  const p = obj(c.patch);
  const d = typeof p.version === "string" ? obj(p.digests)[p.version] : undefined;
  return (c.action === "update" || c.action === "install") && typeof d === "string" ? d : "";
}

/** Every value's path in a patch. */
const leaves = (v: unknown, at = ""): string[] => (v && typeof v === "object" && !Array.isArray(v) && Object.keys(v).length ? Object.entries(v).flatMap(([k, x]) => leaves(x, at ? `${at}.${k}` : k)) : [at]);

/** The one memory limit a patch sets, as people say it; "" when it sets several or none. */
function memoryTo(source: unknown): string {
  const all = [...new Set(limits(source))];
  const m = all.length === 1 ? /^(\d+(?:\.\d+)?)([MG])i?$/.exec(all[0]!) : null;
  return m ? `${m[1]} ${m[2]}B` : "";
}
const limits = (v: unknown): string[] => Object.entries(obj(v)).flatMap(([k, x]) => (k === "limits" && typeof obj(x).memory === "string" ? [obj(x).memory as string] : limits(x)));

/** What a patch changes. A version comes with the digest it was fixed to and
 * the machines its image runs on (E-417): they belong to it. */
function changed(p: Record<string, unknown>): string[] {
  const digests = Object.keys(obj(p.digests));
  const own = typeof p.version === "string" && digests.length === 1 && digests[0] === p.version;
  return Object.keys(p).filter((k) => !(own && (k === "digests" || k === "architectures")));
}
/** Whether all it does is take another version. */
export const isUpdate = (c: Change) => {
  const p = obj(c.patch);
  return c.action === "update" && c.catalog !== "rights" && (changed(p).length === 1 || c.catalog === "update") && typeof p.version === "string";
};

/** What the change is about, by the name people know: someone's own assistant is
 * no app of the list, so the change says what it is called, or whose it is. */
export const titled = (c: Change, appTitle: string): string => c.called ? (c.assistantOf ? `${c.called} (${personName(c.assistantOf)})` : c.called) : (c.assistantOf ? `${personName(c.assistantOf)}'s assistant` : appTitle);

/** One sentence for the change; title is the app's name for people. Where another
 * app has the same title, the change brings a name that tells them apart (E-1496). */
export function headline(c: Change, appTitle: string): string {
  const title = titled(c, appTitle);
  const p = obj(c.patch);
  switch (c.action) {
    case "install":
      return `Install ${title}`;
    case "remove":
      return c.deleteData ? `Remove ${title} and delete its data` : `Remove ${title}, keep its data`;
    case "restore":
      return `Restore ${title} from a backup`;
    case "restart":
      return `Restart ${title}`;
    case "password":
      return `Create a new admin password for ${title}`;
    case "isolate":
      return `Disconnect ${title} from the network`;
    case "reconnect":
      return `Put ${title} back on the network`;
    // What runs in the app, by what it does (E-1289): a command, a path or a
    // query is for who asks for it, so exactly() has it one click deeper.
    case "command": {
      const cmd = c.command;
      if (cmd?.help?.length) return `Look something up in the help of ${title}`;
      // That it deletes is never left to the agent's words.
      if (cmd?.effect === "delete") return `Delete something in ${title}` + (cmd.says ? `: ${cmd.says}` : "");
      if (cmd?.says) return `${title}: ${cmd.says}`;
      return cmd?.effect === "read" ? `Look something up in ${title}` : cmd?.effect === "add" ? `Add something in ${title}` : `Change something in ${title}`;
    }
    case "call":
      return c.call?.tool ? `Use a tool of ${title} by a rule` : `Change something in ${title} by a rule`;
    case "direct": {
      const kind = c.direct?.kind;
      return kind === "list" || kind === "read" ? `Look into the files of ${title}` : kind === "edit" ? `Change a file of ${title}` : kind === "query" ? `Look into the database of ${title}` : `Change the database of ${title}`;
    }
    case "update": {
      const keys = changed(p);
      // The platform's question what an app may do more since its update (E-1170).
      if (c.catalog === "rights") return `Let ${title} do more since its update`;
      if (isUpdate(c)) return `Update ${title} to ${p.version}`;
      if (keys.length === 1 && keys[0] === "access" && Object.keys(obj(p.access)).every((k) => k === "groups")) return `Change who can open ${title}`;
      // From where it opens (E-528); anyone may drop the groups with it.
      const reach = obj(p.access).reach;
      if (keys.length === 1 && keys[0] === "access" && typeof reach === "string" && Object.keys(obj(p.access)).every((k) => k === "reach" || k === "groups"))
        return reach === "anyone" ? `Open ${title} to anyone who reaches the cell` : reach === "network" ? `Open ${title} only from the company's network` : `Open ${title} only to people signed in to the cell`;
      if (keys.length === 1 && keys[0] === "access" && Object.keys(obj(p.access)).every((k) => k === "ports")) return `Change the ports of ${title}`;
      if (keys.length === 1 && keys[0] === "access" && Object.keys(obj(p.access)).every((k) => k === "appTools")) return `Change which apps ${title} uses for people`;
      // More or less memory, wherever its source holds it.
      if (keys.length === 1 && keys[0] === "source" && Object.values(obj(p.source)).every((v) => leaves(v).every((l) => /(^|\.)resources\.(limits|requests)\.memory$/.test(l)))) {
        const to = memoryTo(p.source);
        return to ? `Give ${title} ${to} of memory` : `Change how much memory ${title} may use`;
      }
      // Who gets in and where it connects, how much of it one visitor gets
      // (E-545, E-547).
      if (keys.length === 1 && keys[0] === "rules") return `Change who gets in to ${title}`;
      if (keys.length === 1 && keys[0] === "access" && Object.keys(obj(p.access)).every((k) => k === "limits")) return `Change what one visitor may do in ${title}`;
      if (keys.length === 1 && keys[0] === "needs" && Object.keys(obj(p.needs)).every((k) => k === "bandwidth")) return `Change how fast ${title} sends`;
      if (keys.length === 1 && keys[0] === "needs" && Object.keys(obj(p.needs)).every((k) => k === "volumes" || k === "database")) return `Give ${title} more room`;
      if (keys.length === 1 && keys[0] === "needs" && Object.keys(obj(p.needs)).every((k) => k === "outbound")) {
        const to = obj(p.needs).outbound;
        const only = Array.isArray(to) && to.length === 1 ? obj(to[0]) : {};
        return typeof only.address === "string" && only.address ? `Let ${title} reach ${only.purpose ? `${only.purpose} (${only.address})` : only.address}` : `Change what ${title} reaches outside the cell`;
      }
      // A person pausing or starting their assistant (E-506).
      if (keys.length === 1 && keys[0] === "assistant" && typeof obj(p.assistant).paused === "boolean" && Object.keys(obj(p.assistant)).length === 1) return obj(p.assistant).paused ? `Pause ${title}` : `Start ${title}`;
      // An admin pausing or starting a company app (E-569).
      if (keys.length === 1 && "paused" in p && (typeof p.paused === "boolean" || p.paused === null)) return p.paused ? `Pause ${title}` : `Start ${title}`;
      if (keys.length === 1 && typeof p.secondCopy === "boolean") return p.secondCopy ? `Keep a second copy of the data of ${title}` : `Drop the second copy of the data of ${title}`;
      if (keys.length === 1 && typeof p.traceModels === "boolean") return p.traceModels ? `Show what ${title} asks its AI` : `Stop showing what ${title} asks its AI`;
      if (keys.length === 1 && keys[0] === "knowledge") {
        const read = obj(p.knowledge).read;
        return read === true ? `Bring everything in ${title} into Knowledge` : read === false || p.knowledge === null ? `Take ${title} out of Knowledge` : `Change what of ${title} goes to Knowledge`;
      }
      return `Change the settings of ${title}`;
    }
  }
}

/** Whether a change only gives an app more room (E-383): it needs no backup before, and a volume never gets smaller again. */
export const roomOnly = (c: Pick<Change, "rollback">) => c.rollback?.kind === "stays";

// Steps the trail below looks for.
const HEALTH = "Health check";
const CHECKS = "Checks";
const BACKUP = "Backup";
const BACKUP_FIRST = "Back up the current state";

/** The steps the platform runs once the change is approved; checks (E-108) run after the health check. */
export function steps(c: Change): string[] {
  const all = {
    install: ["Check the manifest", "Install", HEALTH, "Done"],
    update: [...(roomOnly(c) ? [] : [BACKUP]), "Apply the change", HEALTH, "Done"],
    restore: [BACKUP_FIRST, "Restore the backup", HEALTH, "Done"],
    restart: ["Start it again", HEALTH, "Done"],
    password: ["Set the new password", "Done"],
    remove: [BACKUP, "Remove", "Done"],
    // A malicious package in a running app (E-463): first the cut, so
    // nothing leaves while the backup runs.
    isolate: ["Disconnect", "Stop what it ran", BACKUP, "Done"],
    reconnect: ["Put back", "Done"],
    // A help, or a command an admin's rule says reads or adds, makes no
    // backup (E-531).
    command: quiet(c) ? ["Run", "Done"] : [BACKUP, "Run", HEALTH, "Done"],
    direct: ["list", "read", "query"].includes(c.direct?.kind ?? "") ? ["Read", "Done"] : [BACKUP, "Write", HEALTH, "Done"],
    // Sent as the person by a rule an admin gave (E-608), backed up first
    // like any change (E-618).
    call: [BACKUP, "Call", HEALTH, "Done"],
  }[c.action];
  return c.checks?.length ? [...all.slice(0, -1), CHECKS, "Done"] : all;
}

/** How long a check runs past which it is watched after the change (the controller's verifyWindow). */
const VERIFY = 900;
const span = (s: number) => (s % 86400 === 0 ? `${s / 86400} d` : s % 3600 === 0 ? `${s / 3600} h` : s % 60 === 0 ? `${s / 60} min` : `${s} s`);
export const bytes = (b: number) => (b >= 1 << 30 ? `${decimal(b / (1 << 30))} GB` : b >= 1 << 20 ? `${Math.round(b / (1 << 20))} MB` : b >= 1024 ? `${Math.round(b / 1024)} KB` : `${b} bytes`);

/** A figure of a check in plain units: bytes, millicores or restarts. */
function figure(kind: Check["kind"], v: number): string {
  switch (kind) {
    case "memoryBelow":
      return bytes(v);
    case "cpuBelow":
      // Under a hundredth of a core, "0 cores" would read like a fault.
      return v < 10 ? "almost nothing" : v === 1000 ? "1 core" : `${decimal(v / 1000, 2)} cores`;
    case "responseTimeBelow":
      return v >= 10000 ? "a failed probe" : v >= 1000 ? `${decimal(v / 1000, 2)} s` : `${v} ms`;
    case "noRestarts":
      return v === 1 ? "1 restart" : `${v} restarts`;
    case "logLineGone":
      return v === 1 ? "1 line" : `${v} lines`;
  }
}

/** A check in one line. */
export function checkLine(k: Check): string {
  switch (k.kind) {
    case "memoryBelow":
      return `Memory below ${figure(k.kind, k.max ?? 0)} for ${span(k.for)}`;
    case "cpuBelow":
      return `Processor below ${figure(k.kind, k.max ?? 0)} for ${span(k.for)}`;
    case "responseTimeBelow":
      return `Response time below ${figure(k.kind, k.max ?? 0)} for ${span(k.for)}`;
    case "noRestarts":
      return `No restarts for ${span(k.for)}`;
    case "logLineGone":
      return `No log line with "${k.text ?? ""}" for ${span(k.for)}`;
  }
}

/** What a check measured, next to as long a span before the change. */
export function reading(k: Check): string {
  if (k.observed == null) return "";
  const was = k.before == null ? "" : `, ${figure(k.kind, k.before)} before`;
  return `${k.kind === "noRestarts" || k.kind === "logLineGone" ? "" : "Peak "}${figure(k.kind, k.observed)}${was}`;
}

/** A check's verdict as it is counted: "2 passed". */
const counted = (s: Check["state"]): string => (s === "Passed" ? "passed" : s === "Failed" ? "failed" : s === "Inconclusive" ? "inconclusive" : "ended");

/** Where a check stands. Without a verdict it runs, or never got to. */
export function checkState(c: Change, k: Check): { label: string; tone: "ok" | "wait" | "bad" | "none" } {
  if (k.state) return { label: counted(k.state).replace(/^./, (x) => x.toUpperCase()), tone: ({ Passed: "ok", Failed: "bad", Inconclusive: "wait", Ended: "none" } as const)[k.state] };
  // Checks start once the change is healthy; a change that changed nothing has none.
  if (c.phase === "Succeeded") return c.checkedFrom ? { label: "Watching", tone: "wait" } : { label: "Did not run", tone: "none" };
  if (c.phase === "Running" && c.checkedFrom && !rollingBack(c)) return { label: "Checking", tone: "wait" };
  return { label: open(c) && !rollingBack(c) ? "To come" : "Did not run", tone: "none" };
}

/** The checks with a verdict, counted: "2 passed, 1 inconclusive". */
export function tally(ks: Check[]): string {
  const n = (s: Check["state"]) => ks.filter((k) => k.state === s).length;
  return (["Passed", "Failed", "Inconclusive", "Ended"] as const)
    .filter((s) => n(s))
    .map((s) => `${n(s)} ${counted(s)}`)
    .join(", ");
}

/** Whether a check goes on after the change succeeded. */
const watched = (k: Check) => k.for > VERIFY;

/** What a failed check does to the change (E-108). */
export function onFail(c: Change): string {
  const fails: Partial<Record<Change["action"], string>> = {
    update: "rolls the change back",
    install: "fails the install; the app stays for a diagnosis",
    restart: "fails the restart and opens a diagnose task",
  };
  const now = fails[c.action];
  if (!c.checks?.length || !now) return "";
  return `A check that fails within ${VERIFY / 60} minutes ${now}${c.checks.some(watched) ? "; later, a failure opens a diagnose task" : ""}`;
}

/** What a rollback brings back and loses, in one sentence (E-314); "" when nothing goes back by itself. */
export function rollbackLine(c: Change): string {
  const r = c.rollback;
  if (!r || r.kind === "none") return "";
  // A grown volume or database never shrinks again (E-383).
  const keeps = r.keeps?.length ? `. It grows ${r.keeps.join(" and ")}, which no rollback shrinks again` : "";
  if (r.kind === "stays") return "If the app does not get well with it, it keeps the room: a volume never gets smaller again. Nothing written is lost";
  if (r.kind === "spec") return `A rollback puts the previous settings back on the data as it is: nothing written is lost${keeps}`;
  const names = (r.loses ?? []).map((s) =>
    s === "database" ? "its database" : s === "bucket" ? "its file bucket" : s === "chart" ? "the chart's volumes" : `the volume ${s.replace(/^volume:/, "")}`,
  );
  const into = names.length > 1 ? `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}` : (names[0] ?? "its data");
  const until = c.checks?.length ? `until the rollback, at the latest ${VERIFY / 60} minutes after it runs healthy` : "until the health check gives up";
  return `A rollback restores the backup taken right before the change: what the app writes into ${into} from then ${until} is lost${keeps}`;
}

/** How the task's try of the change on the app's copy went (E-319), "" for none. */
export function triedLine(c: Change): string {
  const t = c.tried;
  if (!t) return "";
  const done = t.checks.filter((k) => k.state);
  const passed = done.filter((k) => k.state === "Passed").length;
  const checks = t.checks.length ? `, ${passed} of ${t.checks.length} checks passed` : "";
  switch (t.phase) {
    case "Succeeded":
      return `Tried on a copy first: it ran healthy${checks}`;
    case "Failed":
    case "RolledBack":
      return `Tried on a copy first: it failed${checks}${t.message ? ` (${t.message})` : ""}`;
    default:
      return `Being tried on a copy: ${t.phase.toLowerCase() || "waiting"}`;
  }
}

/** What a removal takes for good and what stays, as the platform works it out (E-796). It stands beside every yes to one (E-1035). */
export function goes(c: Change): string {
  const { says = "", lastBackup: last } = c.removal ?? {};
  return last ? `${says} The last one is from ${dayIn(last)} at ${clock24(last)}.` : says;
}

/** What keeps the app safe while the change runs. */
export const safety = (c: Change): string =>
  ({
    install: "Counts as running only once its health check passes",
    update: "Backup first, rolls back by itself if the health check fails",
    restore: "The current state is backed up first",
    restart: "Settings and data stay as they are; nothing to roll back",
    password: "Only the admin's password changes; the old one stops working",
    // A copy or a personal app keeps no backups (E-189, E-318).
    isolate: "Its data stays as it is; an admin puts it back on the network with one click",
    reconnect: "Settings and data stay as they are; every night its packages are checked again",
    call: "Backup first, the call as a rule an admin gave lets it; the backup restores the app if it went wrong",
    command: c.command?.help?.length
      ? "It only reads the help"
      : !quiet(c)
        ? "Backup first; the backup comes back by itself if the app is not healthy a minute after it"
        : c.command?.effect === "read"
          ? "It only reads"
          : "It only adds; nothing else changes",
    direct: ["list", "read", "query"].includes(c.direct?.kind ?? "")
      ? "It only reads: the volume is mounted read-only, a query runs read-only"
      : "Backup first; the backup comes back by itself if the app is not healthy after it",
    remove: c.removal ? (c.deleteData ? "Its data is deleted for good" : "Its data stays in the cell") : c.deleteData ? "Backed up first if it keeps backups; they stay in the bucket" : "Backed up first if it keeps backups; the data stays in the cell for a reinstall",
  })[c.action];

/** A command found out, whole: any argument but plain ASCII is quoted and
 * what is not printable ASCII shows as its escape, as the API writes it, so
 * a person reads exactly what runs (E-531). */
const plainArg = /^[A-Za-z0-9_@%+=:,./-]+$/;
const escaped = (a: string) =>
  `"${[...a].map((ch) => (ch === '"' || ch === "\\" ? `\\${ch}` : ch >= " " && ch <= "~" ? ch : `\\u${ch.codePointAt(0)!.toString(16).padStart(4, "0")}`)).join("")}"`;
export const argvText = (argv: string[]) => argv.map((a) => (plainArg.test(a) ? a : escaped(a))).join(" ");

/** What runs in the app to the letter, for who wants to see it; "" for every other change. */
export function exactly(c: Change): string {
  const { command: cmd, call: k, direct: d } = c;
  if (cmd) return (cmd.help?.length ? argvText([cmd.help[0]!, "--help", ...cmd.help.slice(1)]) : argvText(cmd.argv ?? [])) + runsAs(cmd.user);
  if (k) return [k.tool ?? [k.method, k.path].filter(Boolean).join(" "), k.body || k.arguments].filter(Boolean).join("\n");
  return d?.sql ?? [d?.path, ...(d?.edits ?? []).map((e) => JSON.stringify(e))].filter(Boolean).join("\n");
}
/** The user of the container a command runs as. */
export const runsAs = (user?: string) => (user ? ` (as ${user})` : "");

/** A command the platform knows only reads or adds: its CLI's help, or one
 * an admin's rule says so of. An agent's word on one it found out counts
 * for nothing (E-531). */
const quiet = (c: Change) =>
  !!c.command?.help?.length || (!!c.command?.trusted && (c.command.effect === "read" || c.command.effect === "add"));

/** Whether a change still waits for someone's decision or is under way. */
export const open = (c: Change) => c.phase === "WaitingForApproval" || c.phase === "Pending" || c.phase === "" || c.phase === "Running";

/** Whether an update goes back: a check or the health check failed it, and the rollback runs. */
export const rollingBack = (c: Change) => c.phase === "Running" && !!c.restore && c.action !== "restore";

/** How a change ended, or where it stands, as a word and a tone. */
export function ended(c: Change): { label: string; tone: "ok" | "wait" | "bad" | "none" } {
  switch (c.phase) {
    case "WaitingForApproval":
      return { label: "Waiting", tone: "wait" };
    case "":
    case "Pending":
      return { label: c.waitsFor === "no-room" ? "Waits for room" : "Queued", tone: "wait" };
    case "Running":
      return { label: "Running", tone: "wait" };
    case "Succeeded":
      return { label: "Applied", tone: "ok" };
    case "RolledBack":
      return { label: "Rolled back", tone: "bad" };
    case "Failed":
      return { label: "Failed", tone: "bad" };
    case "Rejected":
      return { label: "Declined", tone: "none" };
  }
}

/** Who asked and who decided, in one line. */
export function people(c: Change): string {
  const by = byWhom(c.requester.name, c.requester.kind);
  const asked = `${c.requester.kind === "Agent" ? "proposed" : "asked for"} by ${by}`;
  const d = c.approval.decision;
  if (d === "Approved" && c.approval.by === "policy:autonomy") return c.askedFor ? `done by ${by} because it was asked to` : `${asked}, approved automatically (undoable)`;
  // A plan's step, or a setting, that ran as the person who asked for it (E-690).
  if (d === "Approved" && c.askedFor && c.requester.kind === "Human") return `done by an agent because ${personName(c.requester.name)} asked for it`;
  // A new build from the repository the app follows (E-385).
  if (d === "Approved" && c.approval.by === "policy:source") return `${asked}, a new build that applied by itself (undoable)`;
  // It was running out of room (E-942).
  if (d === "Approved" && c.approval.by === "policy:return") return `${asked}, applied by itself on the new server`;
  if (d === "Approved" && c.approval.by === "policy:room") return `${asked}, applied by itself before the room ran out`;
  // The nightly check found a malicious package in it, or that this was a
  // false alarm (E-463).
  if (d === "Approved" && c.approval.by === "policy:malware") return `${asked}, ${c.action === "reconnect" ? "put back by itself after a false alarm" : "applied by itself (undoable)"}`;
  // The sensor saw the app do what no app does for its work (E-516).
  if (d === "Approved" && c.approval.by === "policy:sensor") return `${asked}, applied by itself (an admin puts it back)`;
  // Another option of the same answer was approved (E-247).
  if (d === "Rejected" && c.approval.by === "policy:exclusive") return `${asked}, set aside: another option was chosen`;
  // The agent proposed a revised change in its place (E-527).
  if (d === "Rejected" && c.approval.by === "policy:revised") return `${asked}, replaced by the agent's revised change`;
  // The problem it was for is gone (E-841).
  if (d === "Rejected" && c.approval.by === "policy:settled") return `${asked}, withdrawn by itself: the problem is gone`;
  return d && c.approval.by ? `${asked}, ${d === "Approved" ? "approved" : "declined"} by ${byWhom(c.approval.by)}` : asked;
}

/** The steps with their state once the change ran (or did not). */
export function trail(c: Change): { step: string; state: "done" | "failed" | "open" | "skipped" }[] {
  const all = steps(c);
  const last = all.length - 1;
  // The controller writes backup "none" when there was nothing to back up, or it could not be (E-1243).
  const ran = (step: string) => ({ step, state: (step === BACKUP || step === BACKUP_FIRST) && c.backup === "none" ? ("skipped" as const) : ("done" as const) });
  // A failed check means the health check passed; the checks failed the change.
  const at = all.indexOf(CHECKS);
  const checked = at >= 0 && c.checks.some((k) => k.state === "Failed");
  const upTo = (i: number) => [...all.slice(0, i).map((step) => ran(step)), { step: all[i]!, state: "failed" as const }];
  switch (c.phase) {
    case "Succeeded":
      return all.map((step, i) => (i === at && !c.checkedFrom ? { step, state: "skipped" as const } : ran(step)));
    case "RolledBack":
      // The change ran and failed its health check or a check; the platform went back.
      return [...upTo(checked ? at : all.indexOf(HEALTH)), { step: "Rolled back", state: "done" }];
    case "Failed":
      if (checked) return upTo(at);
      return [...all.slice(0, last).map((step) => ({ step, state: "open" as const })), { step: "Failed", state: "failed" }];
    default:
      if (rollingBack(c)) return [...upTo(checked ? at : all.indexOf(HEALTH)), { step: "Rolling back", state: "open" }];
      // Checks under way: everything before them ran.
      return all.map((step, i) => (c.phase === "Running" && c.checkedFrom && i < at ? ran(step) : { step, state: "open" }));
  }
}

/** The list with a change the API just accepted, so it counts before the next reload brings it. */
// Who decides what waits, as the API tells the caller: the caller, an
// admin, or some of each (a manager decides only for their departments).
export function deciders(waiting: Change[]): string {
  const mine = waiting.filter((c) => c.mayDecide).length;
  return mine === waiting.length ? "you" : mine ? "you or an admin" : "an admin";
}

export const withChange = (changes: Change[], c: Change): Change[] => [c, ...changes.filter((x) => x.name !== c.name)];

/**
 * What an app gets with this change, read from the manifest it writes: who
 * signs in and opens it, ports, data it keeps, keys, models, the internet.
 * An install says it all; an update only what it touches. warn marks what
 * reaches past the cell's sign-in.
 */
export function grants(c: Change): { icon: "lock" | "users" | "globe" | "disk" | "key" | "spark" | "cpu" | "building" | "mic" | "mail" | "apps"; text: string; warn?: boolean; detail?: [string, string][] }[] {
  const m = obj(c.replace ?? c.patch);
  const install = c.action === "install";
  if (!install && c.action !== "update") return [];
  const access = obj(m.access);
  const needs = obj(m.needs);
  const out: ReturnType<typeof grants> = [];
  const mode = obj(access.auth).mode;
  if (mode === "oidc") out.push({ icon: "lock", text: "People sign in with their cell account" });
  if (mode === "proxy") out.push({ icon: "lock", text: "The cell's sign-in stands in front of it" });
  if (mode === "none") out.push({ icon: "lock", text: "No sign-in: anyone who reaches the address opens it", warn: true });
  const whole = install || !!c.replace;
  const noGroups = !(Array.isArray(access.groups) && access.groups.length);
  if (whole ? noGroups : "groups" in access && noGroups) out.push({ icon: "users", text: "Open to everyone in the cell", warn: !install });
  const ports = Array.isArray(access.ports) ? access.ports.map(obj) : [];
  if (ports.length) out.push({ icon: "globe", text: `Opens ${ports.map((p) => `${p.name} ${p.port}/${p.protocol || "TCP"}`).join(", ")} on the cell's address, past the sign-in`, warn: true });
  const hosts = Array.isArray(access.hosts) ? access.hosts.map(obj) : [];
  if (hosts.length) out.push({ icon: "globe", text: `Serves ${hosts.map((h) => `${h.subdomain} (${h.kind === "tcp" ? "TLS stream" : "web"})`).join(", ")} besides its own address, past the sign-in`, warn: true });
  const db = obj(needs.database);
  const engines: Record<string, string> = { postgres: "PostgreSQL", mariadb: "MariaDB", mysql: "MySQL" };
  if (db.engine) out.push({ icon: "disk", text: `Keeps a ${engines[String(db.engine)] ?? db.engine} database${db.size ? ` of ${db.size}` : ""}${db.memory ? ` with ${db.memory} of memory` : ""}` });
  const vols = Array.isArray(needs.volumes) ? needs.volumes.map(obj) : [];
  if (vols.length) out.push({ icon: "disk", text: `Keeps files on ${vols.map((v) => `${v.name} (${v.size})`).join(", ")}` });
  const creds = Array.isArray(needs.credentials) ? needs.credentials.map(obj) : [];
  if (creds.length) out.push({ icon: "key", text: `Gets keys a person enters: ${creds.map((k) => k.name).join(", ")}` });
  // Its models by its own names (E-447): what answers each.
  const models = Array.isArray(needs.models) ? needs.models.map(obj) : [];
  if (models.length)
    out.push({
      icon: "spark",
      text: `Uses ${models.map((x) => `${x.name} (${!x.model || x.model === "default" ? "the cell's AI model" : x.model})`).join(", ")} with a key of its own`,
    });
  if (needs.speech === true) out.push({ icon: "mic", text: "Writes down what is said and reads aloud, with the models set for it under AI" });
  const secrets = Array.isArray(needs.secrets) ? needs.secrets : [];
  if (secrets.length) out.push({ icon: "key", text: `Gets generated passwords of its own: ${secrets.join(", ")}` });
  if (needs.cache) out.push({ icon: "disk", text: "Keeps a cache of its own" });
  if (needs.computer) out.push({ icon: "cpu", text: "Has a computer of its own for what it runs, kept apart from the cell" });
  if (needs.bucket) out.push({ icon: "disk", text: "Keeps files in a bucket of its own (S3), backed up with the app" });
  if (needs.bucketPublic) out.push({ icon: "globe", text: "Opens its bucket to browsers at the cell's s3 address, through signed links only" });
  if (m.mcp && mode === "oidc")
    out.push({ icon: "spark", text: "Offers its tools to people's own assistants, which use them as the person: the MCP gateway hands it a signed token of that person" });
  else if (m.mcp) out.push({ icon: "spark", text: "Offers its tools to the agents of people who may use it" });
  // What it asks the platform for the person signed in to it, in the
  // contract's words, as the API reads the manifest (E-445).
  const ops = c.platformApi ?? [];
  if (ops.length)
    out.push({
      icon: "building",
      text: `Asks the platform for the person signed in to it, with only their rights: ${ops.map((o) => (o.says || o.operation).replace(/\.$/, "")).join("; ")}`,
      detail: ops.map((o) => [o.operation, o.method ? `${o.method} ${o.path}` : "No such operation"] as [string, string]),
    });
  // It hears when a request of someone who may open it changes (E-495).
  if (access.platformEvents) out.push({ icon: "building", text: "Hears when something its people asked the platform for changes: only that it changed and whose it is" });
  // It reads and sends mail as each person who signs in (E-446).
  if (needs.mailboxes) out.push({ icon: "mail", text: "Reads and sends mail for the people who use it, in their own mailboxes on the cell", warn: true, detail: [["How", "As the person signed in, with their own sign-in: no mail password, and only while their account is active"], ["Whose", "Everyone who may open the app and has a mailbox here"]] });
  // It gets every conversation with the cell's agents, step by step (E-774).
  if (needs.traces) out.push({ icon: "spark", text: "Reads what people and the cell's agents write to each other, and what the agents did", warn: true, detail: [["What", "Each finished answer: the question, what the agent looked up and did, and what it said"], ["Not", "What was said in private tasks: only that there was one, and what it cost"], ["Where", "It stays inside the cell"]] });
  // What it asks its AI is shown in the apps that take traces (E-777).
  if (m.traceModels === true) out.push({ icon: "spark", text: "Shows what people write to its AI, and what it answers, to whoever opens the app for looking into AI", warn: true, detail: [["Where", "In the company's app that shows it, such as Langfuse. It stays inside the cell"]] });
  // Everything in it is found by whoever may open it (E-920).
  if (obj(m.knowledge).read === true) out.push({ icon: "users", text: "Everything in it goes into Knowledge, also what people keep private there: whoever may open the app finds it", warn: true, detail: [["What", "What its database, files and storage hold, without passwords and keys"], ["How", "Read every five minutes; nothing in the app changes"], ["Back", "Turned off, all of it leaves Knowledge within a minute"]] });
  // It reads and writes in other apps as the person signed in to it, for
  // the groups named (E-529).
  if (Array.isArray(access.appTools)) {
    const uses = access.appTools.map(obj);
    if (uses.length)
      out.push({
        icon: "apps",
        text: `Uses ${uses.map((u) => u.app).join(", ")} as the person signed in to it, with that person's rights there`,
        warn: true,
        detail: uses.map((u) => [String(u.app), Array.isArray(u.groups) && u.groups.length ? `For ${groupNames(u.groups as string[]).join(", ")} and their teams` : "For everyone who may open both apps"] as [string, string]),
      });
    else if (!whole) out.push({ icon: "apps", text: "Stops using other apps for people" });
  }
  // Where its images run, read at the registry (E-360, E-417).
  const archs = Array.isArray(m.architectures) ? m.architectures : [];
  if (archs.length === 1) out.push({ icon: "cpu", text: `Runs on ${archs[0]} machines only` });
  // An app reaches only these besides 80 and 443 (E-381, E-386), and the
  // devices in the company's network it names (E-419). Port 25, and port 0
  // with it, sends mail in the cell's name (E-384).
  const rows = reachRows(Array.isArray(needs.outbound) ? (needs.outbound.map(obj) as Outbound[]) : []);
  for (const r of rows) {
    if (r.office) out.push({ icon: "building", text: `Reaches ${r.name} in your network: ${r.line}`, warn: true, detail: r.detail });
    else out.push({ icon: "globe", text: `Reaches servers on the internet on ${r.line.replace(/^ports? /, "")}, besides 80 and 443`, warn: r.entries.some((o) => o.port === 0 || (o.port === 25 && o.protocol !== "UDP")), detail: r.detail });
  }
  // An own app reaches the internet only when its owner let it (E-491).
  const online = typeof needs.internet === "boolean" ? needs.internet : whole ? !m.owner : undefined;
  if (online === false) out.push({ icon: "globe", text: rows.length ? "Reaches no websites" : "Reaches nothing on the internet" });
  else if (needs.internet === true && !whole) out.push({ icon: "globe", text: "Reaches the internet: websites and services outside the cell", warn: true, detail: [["Ports", "80 and 443"]] });
  else if (online && !rows.some((r) => !r.office)) out.push({ icon: "globe", text: "Reaches the internet on ports 80 and 443 only" });
  return out;
}

/** What a change does, in words for the first level. */
export function named(c: Change, title: string): string {
  if (c.action === "restore" && c.path) return `Restore one file of ${title}`;
  return headline(c, title);
}
