// What the cell's health checks found, in words.
import type { components } from "./api/schema";
import { SPOKEN } from "./spoken.ts";
import { machineName } from "./text.ts";

export type Finding = components["schemas"]["CellHealth"]["findings"][number];

const names: Record<string, string> = {
  scheduling: "Waiting for room on a machine",
  "tls-issuer": "Certificate issuer",
  "identity-db": "Login database",
  "platform-db": "Platform database",
  "platform-db-backup": "The platform's own data has no working backup",
  "identity-db-backup": "The accounts and passwords have no working backup",
  "login-cert": "Login certificate",
  "cell-cert": "Certificate of every address",
  storage: "Storage",
  volumes: "Volumes",
  "backup-target": "Backup target",
  "backup-target/rule": "The place for the backups deletes them by itself",
  "health-checks": "Health checks",
  metrics: "Metrics store",
  certificates: "Certificates",
  capacity: "The cell is too full",
  "malware-index": "The list of malicious packages is out of date",
  "malware-scanner": "Files and mail are not checked for malware",
  "malware-signatures": "The malware scanner's signatures are out of date",
  "vuln-db": "The list of known vulnerabilities is out of date",
  duty: "The assistant that looks after the cell stays away",
  "database-version": "A database stays on its earlier version",
  "names-address": "The naming service does not take the cell's address",
  "names/held": "Another server holds the cell's name",
  "platform-update": "The platform cannot update itself",
  runs: "Something the cell began does not end",
  exports: "The regular exports stay incomplete",
  "admin-mail": "An admin gets no mail from the cell",
  "mail-server": "The mail server takes no mail from the cell",
  "mail/paused": "Mail from outside waits at its senders",
  "files/room": "The room for files is nearly used up",
  "backup/mail": "The mailboxes have no working backup",
  "backup/mail-damaged": "Copies of the mailboxes are damaged at the backup target",
  "backup/names": "The naming service's addresses have no working backup",
  "backup/log": "Changes in some apps do not reach the backup target",
};

// The parts of the platform by their namespace, as people know them.
const parts: Record<string, string> = {
  "cell-system": "the platform",
  "cell-build": "the app builder",
  "kube-system": "the cell's base",
  "cert-manager": "certificates",
  "cnpg-system": "databases",
  "flux-system": "the app installer",
  "longhorn-system": "storage",
};
const part = (ns: string) => parts[ns] ?? ns;
const upper = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** What a finding is about, in words; viewers get no detail, so the name
 * carries the meaning. */
export function what(f: Pick<Finding, "id" | "layer" | "component"> & Partial<Finding>, title: (app: string) => string = (a) => a): string {
  const [kind, name = ""] = f.id.split("/", 2);
  const who = f.layer === "app" ? title(f.component) : upper(part(name));
  if (kind === "machine") return `Machine ${machineName(name)}`;
  if (kind === "runtime") return `Containers on ${machineName(name)}`;
  if (kind === "disk") return `Disk of ${machineName(name)} fills up`;
  if (kind === "system-disk") return `System's disk of ${machineName(name)} fills up`;
  if (kind === "workloads") return `Services of ${part(name)}`;
  if (kind === "oom") return `${who} ran out of memory`;
  if (kind === "restarts") return `${who} restarts again and again`;
  if (kind === "memory") return `${who} near its memory limit`;
  if (kind === "volume") return `${who} is running out of room`;
  if (kind === "evicted") return `${who} was stopped: its machine ran short`;
  if (kind === "pressure") return `${machineName(name)} is short of memory`;
  if (kind === "system-updates") return `${machineName(name)} does not update its system by itself`;
  if (kind === "reboot") return `${machineName(name)} waits for a restart`;
  if (kind === "disk-failing") return `A disk of ${machineName(name)} is failing`;
  if (kind === "clock") return `Nothing sets the clock of ${machineName(name)}`;
  if (kind === "cert") return `Certificate ${f.id.split("/")[2] ?? ""} not renewed`;
  if (f.id.startsWith("backup/place-")) return `The copy of the backups to ${f.id.slice("backup/place-".length)} is behind`;
  if (kind === "backup") return names[f.id] ?? `${who} has no working backup`;
  if (f.id.startsWith("restore-test/held-")) return `${who}'s backup could not be tried out for weeks`;
  if (kind === "restore-test") return `${who}'s backup did not come back as a working app`;
  if (kind === "malware") return SPOKEN.falseAlarm.test(f.detail ?? "") ? `${who} was disconnected by a false alarm` : `${who} is disconnected: it brings a malicious package`;
  if (kind === "vulns") return `${who} has serious vulnerabilities, and an update waits`;
  if (kind === "mail") return "The cell's mail is at risk";
  if (kind === "channel" && name) return `The channel ${name} takes no messages from the cell`;
  if (kind === "models" && name) return `The AI provider ${name} refuses the cell`;
  if (kind === "backup-target" && f.severity === "warn" && SPOKEN.hourlyCheck.test(f.detail ?? "")) return "Backup target failed its check";
  return names[f.id] ?? f.id;
}
