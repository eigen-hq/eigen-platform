// Audit evidence (E-607) from the made-up cell, as the API sums it up: the
// period's changes and actions, each app's backups and restore tests, what
// broke, the access review, the updates and the nightly scan for known holes. The package itself is the API's; here it
// is a small zip with the summary only.
import { Buffer } from "node:buffer";
import type { components } from "../src/lib/api/schema";
import type { Cell } from "./data.ts";

type S = components["schemas"];
type Gap = S["EvidenceSection"]["gaps"][number];

const CONTROLS: Record<S["EvidenceSection"]["key"], string[]> = {
  changes: ["SOC 2 CC8.1", "ISO 27001 A.8.32"],
  audit: ["SOC 2 CC7.2", "ISO 27001 A.8.15"],
  backups: ["SOC 2 A1.2", "SOC 2 A1.3", "ISO 27001 A.8.13"],
  incidents: ["SOC 2 CC7.3", "SOC 2 CC7.4", "SOC 2 CC7.5", "ISO 27001 A.5.25", "ISO 27001 A.5.26", "ISO 27001 A.8.16"],
  access: ["SOC 2 CC6.1", "SOC 2 CC6.2", "SOC 2 CC6.3", "ISO 27001 A.5.15", "ISO 27001 A.5.18", "ISO 27001 A.8.2", "ISO 27001 A.8.5"],
  patches: ["SOC 2 CC7.1", "ISO 27001 A.8.8"],
  vulnerabilities: ["SOC 2 CC7.1", "ISO 27001 A.8.8"],
};
const n = (k: number, one: string, many: string) => `${k} ${k === 1 ? one : many}`;

export function evidence(c: Cell, since: string, until: string | null, pending: S["PendingUpdate"][]): S["EvidenceSummary"] {
  const from = Date.parse(since), to = until ? Math.min(Date.parse(until), Date.now()) : Date.now();
  const inside = (t?: string | null) => !!t && Date.parse(t) >= from && Date.parse(t) < to;
  const part = (key: S["EvidenceSection"]["key"], title: string, holds: "period" | "now", says: string, facts: [string, number][], gaps: Gap[], files: string[]): S["EvidenceSection"] => ({
    key, title, state: gaps.length ? "gaps" : "covered", says, holds, facts: facts.map(([label, k]) => ({ label, count: k })), gaps, controls: CONTROLS[key], files,
  });

  const changes = c.changes.filter((x) => Date.parse(x.createdAt) < to && (!x.finishedAt || Date.parse(x.finishedAt) >= from));
  const byRule = (x: S["ChangeRequest"]) => !!x.approval.by?.startsWith("policy:");
  const actions = c.actions.filter((a) => inside(a.startedAt));
  const backed = c.apps.filter((a) => !a.owner && !a.copyOf && a.lastBackup !== undefined);
  const backups = actions.filter((a) => a.action === "backup");
  const tests = backed.filter((a) => inside(a.restoreTest?.at));
  const backupGaps: Gap[] = [
    ...c.backupGaps.map((g) => ({ text: `${c.apps.find((a) => a.name === g.app)?.title ?? g.app}'s ${g.state === "failed" ? "last backup failed" : "newest backup is older than its schedule allows"}.`, page: "/backups" })),
    ...backed.filter((a) => a.restoreTest && !a.restoreTest.passed).map((a) => ({ text: `${a.title}'s last restore test failed.`, page: "/backups" })),
    ...backed.filter((a) => !a.restoreTest).map((a) => ({ text: `No restore test has proven ${a.title}'s backup yet.`, page: "/backups" })),
  ];
  const broke = c.actions.filter((a) => a.action.startsWith("notice") && Date.parse(a.startedAt) < to && !(Date.parse(a.endedAt ?? "") < from));
  const [outages, attacks, warnings] = ["noticeOutage", "noticeAttack", "noticeProblem"].map((k) => broke.filter((a) => a.action === k)) as [S["Action"][], S["Action"][], S["Action"][]];
  const down = outages.filter((a) => a.targets[0]!.startsWith("app/")).reduce((ms, a) => ms + Math.min(to, a.endedAt ? Date.parse(a.endedAt) : to) - Math.max(from, Date.parse(a.startedAt)), 0);
  const lasts = broke.filter((a) => !a.endedAt);
  const people = c.users.filter((u) => u.active && !u.machine);
  const accessGaps: Gap[] = [
    ...(c.loginPolicy.secondFactorRequired ? [] : [{ text: "A second factor is not required at sign-in.", page: "/security" }]),
    ...(c.security.noSecondFactor.length ? [{ text: `${n(c.security.noSecondFactor.length, "person signs", "people sign")} in without a second factor.`, page: "/security" }] : []),
    ...(c.security.dormant.length ? [{ text: `${n(c.security.dormant.length, "account", "accounts")} unused for 90 days, still open.`, page: "/team" }] : []),
  ];
  const rights = actions.filter((a) => a.security || a.targets.some((t) => t.startsWith("user/") || t.startsWith("group/")));
  const applied = changes.filter((x) => x.action === "update" && inside(x.finishedAt));
  const machines = c.nodes.length;
  const security = actions.filter((a) => a.security).length;
  const scanned = c.apps.filter((a) => !a.owner && !a.copyOf && c.vulns[a.name]).map((a) => ({ title: a.title || a.name, check: c.vulns[a.name]!.check }));
  const serious = scanned.reduce((k, { check }) => k + (check.counts?.critical ?? 0) + (check.counts?.high ?? 0), 0);
  const fixable = scanned.reduce((k, { check }) => k + (check.fixable?.critical ?? 0) + (check.fixable?.high ?? 0), 0);
  const unread = scanned.reduce((k, { check }) => k + (check.images ?? []).filter((i) => i.unread).length, 0);

  return {
    since: new Date(from).toISOString(),
    until: new Date(to).toISOString(),
    generatedAt: new Date().toISOString(),
    sections: [
      part("changes", "Changes", "period", `${n(changes.length, "change", "changes")} in the period, each with who asked for it, who decided and how it ended; a change to an app runs with a backup first and goes back if the app is not healthy.`,
        [["changes in all", changes.length], ["approved by a person", changes.filter((x) => x.approval.decision === "Approved" && !byRule(x)).length], ["decided by a rule", changes.filter(byRule).length],
          ["turned down", changes.filter((x) => x.approval.decision === "Rejected" && !byRule(x)).length], ["rolled back", changes.filter((x) => x.phase === "RolledBack").length],
          ["did not work", changes.filter((x) => x.phase === "Failed").length], ["waiting now", changes.filter((x) => x.phase === "WaitingForApproval").length]], [], ["changes.csv"]),
      part("audit", "Audit log", "period", `${n(actions.length, "action", "actions")} recorded in the period: who did what, a person, an agent or the platform, written before it ran; ${n(security, "security event", "security events")}.`,
        [["actions in all", actions.length], ["by people", actions.filter((a) => a.actorKind === "person").length], ["by agents", actions.filter((a) => a.actorKind === "agent").length],
          ["by the platform", actions.filter((a) => a.actorKind === "operator" || a.actorKind === "machine").length], ["refused or failed", actions.filter((a) => a.outcome === "failed" || a.outcome === "rolledBack").length], ["security events", security]], [], ["audit-log.csv"]),
      part("backups", "Backups and restore tests", "period", `${n(backed.length, "app", "apps")} backed up outside the cell; ${n(backups.length, "backup", "backups")} and ${n(tests.length, "restore test", "restore tests")} in the period; a restore has proven the backup of ${backed.filter((a) => a.restoreTest?.passed).length} of them.`,
        [["apps backed up", backed.length], ["backups made", backups.length], ["backups failed", backups.filter((a) => a.outcome === "failed").length], ["restore tests", tests.length],
          ["restore tests failed", tests.filter((a) => !a.restoreTest?.passed).length], ["apps with a proven restore", backed.filter((a) => a.restoreTest?.passed).length]], backupGaps, ["backups.csv", "restore-tests.csv", "backup-state.csv"]),
      part("incidents", "Incidents", "period", broke.length ? `${n(broke.length, "incident", "incidents")} in the period, each with when it began, when it was over and what the platform did about it: ${n(outages.length, "outage", "outages")}, ${n(attacks.length, "sign of an attack", "signs of an attack")} and ${n(warnings.length, "warning", "warnings")}.` : "Nothing broke in the period, and nothing put data or people at risk.",
        [["incidents in all", broke.length], ["outages among them", outages.length], ["minutes an app was down", Math.round(down / 60_000)], ["signs of an attack", attacks.length], ["warnings among them", warnings.length], ["not over yet", lasts.length]],
        lasts.map((a) => ({ text: `Not over yet: ${a.detail}`, page: a.action === "noticeAttack" ? "/malware" : a.targets[0]!.startsWith("app/") ? `/apps/${a.targets[0]!.slice(4)}` : "/machines" })), ["incidents.csv"]),
      part("access", "Access review", "now", `Who may do what as it stands now: ${n(people.length, "person", "people")}, ${n(c.security.admins.length, "admin", "admins")}, the apps each group opens and the sign-in rules; ${n(rights.length, "change", "changes")} to rights in the period.`,
        [["people with an account", people.length], ["with admin rights", c.security.admins.length], ["service accounts with admin rights", c.users.filter((u) => u.active && u.machine && u.groups.includes("cell-admins")).length], ["without a second factor", c.security.noSecondFactor.length], ["unused for 90 days", c.security.dormant.length],
          ["service accounts", c.users.filter((u) => u.active && u.machine).length], ["changes to rights", rights.length]], accessGaps, ["people.csv", "app-access.csv", "rights-changes.csv"]),
      part("patches", "Updates", "period", `${n(applied.length, "update", "updates")} applied in the period; ${n(pending.length, "update", "updates")} waiting now, each with when it comes; the machines' systems and versions.`,
        [["updates applied", applied.filter((x) => x.phase === "Succeeded").length], ["rolled back", applied.filter((x) => x.phase === "RolledBack").length], ["waiting now", pending.length], ["machines in use", machines]],
        pending.filter((u) => u.state === "holds").map((u) => ({ text: `${u.title} stays on ${u.from} while ${u.to} is out: it does not update by itself.`, page: "/updates" })), ["updates-applied.csv", "updates-pending.csv", "machines.csv"]),
      part("vulnerabilities", "Vulnerability scan", "now", `The apps' images as the last nightly scan found them: ${n(scanned.length, "app", "apps")} of ${scanned.length} scanned; ${n(serious, "hole", "holes")} critical or high known, ${fixable} of them with a fix.`,
        [["apps scanned", scanned.length], ["apps not scanned yet", 0], ["critical or high", serious], ["critical or high with a fix", fixable], ["images not scanned", unread]],
        scanned.flatMap(({ title, check }) => [
          ...((check.fixable?.critical ?? 0) + (check.fixable?.high ?? 0) > 0 ? [{ text: `${title} has ${n((check.fixable?.critical ?? 0) + (check.fixable?.high ?? 0), "critical or high hole", "critical or high holes")} with a fix.`, page: "/security" }] : []),
          ...(check.images ?? []).filter((i) => i.unread).length ? [{ text: `${n((check.images ?? []).filter((i) => i.unread).length, "image", "images")} of ${title} could not be scanned.`, page: "/security" }] : [],
        ]), ["vulnerabilities.csv"]),
    ],
  };
}

/** A zip with one stored file, the summary: enough for the console's download to save something real. */
export function evidenceZip(folder: string, summary: string): Buffer {
  const name = Buffer.from(`${folder}/summary.txt`), data = Buffer.from(summary);
  let crc = ~0;
  for (const b of data) {
    crc ^= b;
    for (let k = 0; k < 8; k++) crc = (crc >>> 1) ^ (0xedb88320 & -(crc & 1));
  }
  crc = ~crc >>> 0;
  const local = Buffer.alloc(30);
  local.writeUInt32LE(0x04034b50, 0), local.writeUInt16LE(20, 4), local.writeUInt32LE(crc, 14), local.writeUInt32LE(data.length, 18), local.writeUInt32LE(data.length, 22), local.writeUInt16LE(name.length, 26);
  const central = Buffer.alloc(46);
  central.writeUInt32LE(0x02014b50, 0), central.writeUInt16LE(20, 4), central.writeUInt16LE(20, 6), central.writeUInt32LE(crc, 16), central.writeUInt32LE(data.length, 20), central.writeUInt32LE(data.length, 24), central.writeUInt16LE(name.length, 28);
  const at = 30 + name.length + data.length, size = 46 + name.length;
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0), end.writeUInt16LE(1, 8), end.writeUInt16LE(1, 10), end.writeUInt32LE(size, 12), end.writeUInt32LE(at, 16);
  return Buffer.concat([local, name, data, central, name, end]);
}
