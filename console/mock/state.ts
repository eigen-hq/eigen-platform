// The three states of the design (Alles laeuft, Agent repariert, Freigabe
// noetig), for walking pages in each. A cookie picks one:
//   document.cookie = "mock-state=calm; path=/"   then reload.
// calm: every app runs, nothing waits, no agent works. repair: as calm, but
// one app is down and an agent repairs it. need: as calm, but two things
// wait for an OK (a change and a staff request). fixed: as calm, but an app
// was down last night. broke: as calm, but the money for AI for the month
// is spent. No cookie keeps the full data. Only reads are shaped: writes still change the one mock cell.
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";
import { requests } from "./requests.ts";

type S = components["schemas"];
export const STATES = ["calm", "repair", "need", "fixed", "broke"] as const;
export type MockState = (typeof STATES)[number];

export function mockState(cookie: string | undefined): MockState | undefined {
  const v = /(?:^|;\s*)mock-state=([a-z]+)/.exec(cookie ?? "")?.[1];
  return STATES.find((s) => s === v);
}

const open = (phase: string) => phase === "Pending" || phase === "Running" || phase === "WaitingForInput" || phase === "WaitingForApproval";
const ok = (a: S["App"]): S["App"] => ({
  ...a,
  cutOff: false,
  trouble: undefined,
  phase: a.phase === "Paused" ? "Paused" : "Ready",
  conditions: a.conditions.map((c) => ({ ...c, status: "True", reason: c.type === "Ready" ? "Healthy" : c.reason, message: "" })),
  // Every own name leads to its app.
  ...(a.domain && { domain: { name: a.domain.name, state: "Live" as const } }),
  ...(a.aliases && { aliases: a.aliases.map((d) => ({ name: d.name, state: "Live" as const })) }),
  // Every restore test passed and none waits for room (E-275).
  restoreTest: a.restoreTest && { ...a.restoreTest, passed: true, message: "the copy came up healthy" },
  restoreTestHeld: undefined,
});
// Each place holds every backup (E-565, E-570); the target answers its check.
const placeOk = (p: S["BackupPlace"]): S["BackupPlace"] => {
  const done = p.copy?.ended ?? p.copy?.started;
  return { ...p, late: undefined, copy: p.copy && { ...p.copy, state: "copied", message: undefined, current: true, behind: undefined, ended: done, copied: done, holds: done } };
};
// A machine that is measured, with room on its disk.
const roomy = (n: S["Node"]): S["Node"] => {
  const size = n.disk ?? 0;
  return { ...n, ready: true, planned: undefined, diskShort: undefined, cpuUsed: n.cpuUsed ?? 0.4, memoryUsed: n.memoryUsed ?? Math.round((n.memory ?? 0) * 0.2), diskUsed: Math.round(Math.min(n.diskUsed ?? size * 0.1, size * 0.55)) };
};

/** Mail on a quiet day: on no blocklist, every record set, a mailbox for everyone. */
function quietMail(c: Cell): Pick<Cell, "mail" | "mailboxes"> {
  const s = c.mail.ownServer;
  const people = c.users.filter((u) => u.active && !u.machine && !u.groups.includes("cell-agents") && !c.mailboxes.mailboxes.some((m) => m.name === u.username));
  return {
    mail: !s ? c.mail : { ...c.mail, ownServer: { ...s, records: s.records.map((r) => ({ ...r, set: true })), health: s.health && { ...s.health, checked: new Date(Date.now() - 60_000).toISOString(), blocklists: s.health.blocklists.map((l) => ({ ...l, state: "clear" as const, code: undefined })), policy: { state: "ok", mode: "enforce", mx: [s.host] } } } },
    mailboxes: { ...c.mailboxes, mailboxes: [...c.mailboxes.mailboxes, ...people.map((u, i) => ({ name: u.username, address: `${u.username}@${c.mailboxes.domain}`, description: u.name || u.username, created: c.mailboxes.mailboxes[0]?.created ?? new Date().toISOString(), used: (5 - (i % 5)) * 9e7, passwords: [], person: "active" as const, apps: [] }))] },
  };
}

/** AI within its budget: nobody near a limit, every outside tool answers. */
function quietModels(c: Cell): Pick<Cell, "modelsBudget" | "mcpServers"> {
  const b = c.modelsBudget;
  return {
    modelsBudget: { ...b, spent: { ...b.spent, all: 62.1, agents: { ops: 30.5, packer: 11.5 }, keys: { laptop: 6.2 }, apps: { nextcloud: 4.1 }, people: { anna: 1.2 }, agentsNearly: [], keysReached: [], keysNearly: [], appsNearly: [], peopleNearly: [], peopleReached: [], reached: false, nearly: false } },
    mcpServers: c.mcpServers.map((m) => ({ ...m, lastCall: { ok: true, at: new Date(Date.now() - 9 * 60_000).toISOString() } })),
  };
}

/** The month's money for AI is spent (E-1322). */
const spent = (b: S["ModelsBudgetView"]): S["ModelsBudgetView"] => ({ ...b, spent: { ...b.spent, all: b.monthly + 0.4, reached: true, nearly: false } });

/** What broke in the last days, from the record (E-1038): in fixed, an app was down for forty minutes in the night. */
function broken(s: MockState): S["Action"][] {
  if (s !== "fixed") return [];
  const at = new Date();
  at.setHours(4, 12, 0, 0);
  if (at.getTime() + 40 * 60_000 > Date.now()) at.setDate(at.getDate() - 1);
  return [{ id: "90", actorKind: "operator", actor: "cell-operator", action: "noticeOutage", targets: ["app/vaultwarden"], detail: "Vaultwarden is down: it ran out of memory.", outcome: "succeeded", startedAt: at.toISOString(), endedAt: new Date(at.getTime() + 40 * 60_000).toISOString() }];
}

/** The app an agent repairs in the repair state: the first one down, else the first company app that runs. */
function repairing(c: Cell): string {
  const down = c.apps.find((a) => a.phase === "NeedsAttention" && !a.cutOff && a.conditions.some((x) => x.type === "Ready" && x.status === "False"));
  return (down ?? c.apps.find((a) => a.phase === "Ready" && !a.owner) ?? c.apps[0]!).name;
}

/** The cell as it reads in that state: a shallow copy over the real one. */
export function shaped(c: Cell, s: MockState): Cell {
  const fix = s === "repair" ? repairing(c) : "";
  const now = new Date().toISOString();
  // All but need: every app also takes its new version by itself, so no update waits for an admin.
  const apps = c.apps.map((a): S["App"] =>
    a.name === fix
      ? { ...a, cutOff: false, phase: "NeedsAttention", conditions: [{ type: "Ready", status: "False", reason: "Unhealthy", message: "health check: timeout" }], trouble: { error: `${a.title || a.name} is down`, detail: "Its program does not answer. Its data stays where it is, and the cell keeps trying by itself.", raw: "timeout", since: new Date(Date.now() - 40 * 60_000).toISOString() } }
      : s !== "need" ? { ...ok(a), spec: { ...a.spec, autoUpdate: true } } : ok(a),
  );
  // Ended tasks stay, with no to-do open; in repair one agent works on the app.
  let tasks = c.tasks.filter((t) => !open(t.phase)).map((t) => ({ ...t, todos: t.todos.filter((d) => d.state !== "open"), rights: t.rights.filter((r) => r.state !== "open") }));
  if (fix) {
    const was = c.tasks.find((t) => t.app === fix && open(t.phase)) ?? c.tasks.find((t) => t.kind === "diagnose") ?? c.tasks[0]!;
    const work = { ...was, name: was.app === fix ? was.name : `diagnose-${fix}-mock`, app: fix, kind: "diagnose" as const, phase: "Running" as const, startedAt: now, finishedAt: null, todos: [], rights: [] };
    tasks = [work, ...tasks.filter((t) => t.name !== work.name)];
  }
  // need: the first change an admin may decide waits, and nothing else is open.
  const first = s === "need" ? c.changes.find((x) => x.phase === "WaitingForApproval" && x.mayDecide)?.name : undefined;
  // The server makes the staff requests on their first read; so does this.
  if (!c.requests.length) c.requests = requests(c, Date.now());
  const asked = s === "need" ? c.requests.find((r) => r.waits)?.id : undefined;
  return {
    ...c,
    quiet: true,
    ...quietMail(c),
    ...quietModels(c),
    ...(s === "broke" && { modelsBudget: spent(quietModels(c).modelsBudget) }),
    actions: [...broken(s), ...c.actions.filter((a) => !a.action.startsWith("notice"))],
    apps,
    tasks,
    // All but need: no update went back either.
    changes: c.changes.filter((x) => (!open(x.phase) || x.name === first) && !(s !== "need" && (x.phase === "RolledBack" || x.phase === "Failed"))),
    requests: c.requests.filter((r) => !r.waits || r.id === asked),
    nodes: c.nodes.map(roomy),
    deploys: c.deploys.filter((d) => d.stage === "Ready" || d.stage === "Cancelled"),
    malware: Object.fromEntries(Object.entries(c.malware).map(([k, m]) => [k, { ...m, found: m.found.filter((f) => f.accepted), open: 0, held: false }])),
    quarantine: { ...c.quarantine, finds: c.quarantine.finds.filter((f) => f.state !== "held") },
    sensor: { ...c.sensor, alerts: [] },
    backups: c.backups.filter((b) => b.phase !== "Failed"),
    backupGaps: [],
    backupTarget: { ...c.backupTarget, sheet: c.backupTarget.sheet?.at ? c.backupTarget.sheet : { at: new Date(Date.now() - 29 * 864e5).toISOString(), by: "anna", current: true }, placeCheck: undefined, recheck: c.backupTarget.recheck && { ...c.backupTarget.recheck, state: "passed", message: undefined }, places: c.backupTarget.places?.map(placeOk) },
    health: { ...c.health, state: "ok", since: undefined, findings: [] },
  };
}

/** What answers add beyond the cell's data, as each state reads it: an
 * app's own changes fit (adapted.ts keeps them), the machines have room. */
export function after<T>(path: string, out: T): T {
  if (path === "/v0/mail/revoking") return { ...out, revoking: [] };
  // In and out: no new outside place waits, and support staff left again.
  if (path === "/v0/boundary") {
    const b = out as S["Boundary"];
    return { ...b, apps: b.apps.map((a) => ({ ...a, hosts: a.hosts.map((h) => ({ ...h, new: false })) })), exits: b.exits.filter((e) => e.kind !== "support") } as T;
  }
  // No export failed or was left half written.
  if (path === "/v0/exports") {
    const x = out as S["Exports"];
    return { ...x, exports: x.exports.filter((e) => e.phase !== "Failed"), leftovers: [] } as T;
  }
  // Every computer is fine.
  if (path === "/v0/devices" || path === "/v0/me/devices") {
    const d = out as S["Devices"];
    return { ...d, devices: d.devices.map((x) => ({ ...x, state: "good", issues: [], encrypted: true, restart: false, updated: x.seen })) } as T;
  }
  if (path === "/v0/capacity") return { ...out, enough: true, summary: "There is room for every app, also if a machine fails.", add: undefined, spare: undefined, reasons: [] } as T;
  // One outage this week, as in the design: every app's history has the same dip, so only nextcloud keeps it.
  const used = /^\/v0\/apps\/([^/]+)\/usage$/.exec(path);
  if (used) return (used[1] === "nextcloud" ? out : { ...out, points: (out as S["Usage"]).points.map((p) => (p.available === undefined ? p : { ...p, available: 1 })) }) as T;
  if (!/^\/v0\/apps(\/[^/]+)?$/.test(path)) return out;
  const fit = (a: unknown) => {
    const ad = (a as { adapted?: S["AdaptedSummary"] } | null)?.adapted;
    return ad && !["none", "current", "new", "pushed", "checking", "stopped", "back"].includes(ad.state) ? { ...(a as object), adapted: { ...ad, state: "current" } } : a;
  };
  return (Array.isArray(out) ? out.map(fit) : fit(out)) as T;
}
