// What a deploy's stage means to a person and what they can do at it
// (api/openapi.yaml, Deploy): start it, answer it, enter its credentials,
// cancel it or run it again.
import type { components } from "./api/schema";
import type { Tone as PhaseTone } from "./phase";
import { SPOKEN } from "./spoken.ts";
import type { IconName } from "./ui/icons";

/** An install can fail without anything being down: that is orange, not red. */
type Tone = PhaseTone | "warn";
export type Deploy = components["schemas"]["Deploy"];

type Service = NonNullable<components["schemas"]["DeployScan"]["services"]>[number];
const join = (a?: string[], b?: string[]) => (a || b ? [...new Set([...(a ?? []), ...(b ?? [])])] : undefined);

/** The scan's services, each once: a repository with several Compose files
 * (a base and its variants) names a service in each of them. */
export function uniqueServices(list: Service[] = []): Service[] {
  const by = new Map<string, Service>();
  for (const s of list) {
    const had = by.get(s.name);
    by.set(
      s.name,
      had
        ? { ...had, image: had.image || s.image, build: had.build || s.build, ports: join(had.ports, s.ports), volumes: join(had.volumes, s.volumes), dependsOn: join(had.dependsOn, s.dependsOn) }
        : s,
    );
  }
  return [...by.values()];
}

// What the app runs of its Compose services (E-414): the API's rule sorts
// them; the console groups and words them.
export type AppService = NonNullable<Deploy["services"]>[number];

/** The services in the app, from the cell and left out; a left-out helper goes with the service it served. */
export function serviceGroups(list: AppService[] = []) {
  const helpers = new Map<string, AppService[]>();
  for (const s of list) if (s.of) helpers.set(s.of, [...(helpers.get(s.of) ?? []), s]);
  return { app: list.filter((s) => s.runs === "app"), cell: list.filter((s) => s.runs === "cell"), out: list.filter((s) => s.runs === "out" && !s.of), helpers };
}

/** Names in a sentence: a, b and c. */
export const andList = (names: string[]) => (names.length < 2 ? (names[0] ?? "") : `${names.slice(0, -1).join(", ")} and ${names.at(-1)}`);

/** What the packer is told when a person adds a left-out service (E-414). */
export const addNote = (s: AppService, helpers: AppService[] = []) =>
  `Run the Compose service ${s.name}${s.image ? ` (${s.image})` : ""}${helpers.length ? ` with ${andList(helpers.map((h) => h.name))}` : ""} in the app as well: it was left out. If the cell cannot run it, say why.`;

/** What of the cell does a service's work, in a person's words. */
export const CELL_GIVES: Record<NonNullable<AppService["by"]>, { title: string; text: string; icon: IconName }> = {
  database: { title: "The cell's database", text: "Its data sits in a database the cell runs, backed up with the app.", icon: "database" },
  cache: { title: "The cell's cache", text: "A Redis-compatible cache of its own.", icon: "bolt" },
  bucket: { title: "The cell's storage", text: "A bucket of its own, backed up with the app.", icon: "box" },
  mail: { title: "The cell's mail server", text: "Sends its mail from an address of its own.", icon: "mail" },
  turn: { title: "The cell's TURN server", text: "Carries its calls through firewalls.", icon: "phone" },
  malwareScan: { title: "The cell's malware scanner", text: "Checks the files people give it.", icon: "shield" },
  models: { title: "The cell's models", text: "AI models through the cell's gateway, with a key of its own.", icon: "spark" },
  login: { title: "The cell's sign-in", text: "People sign in with their account of the cell.", icon: "lock" },
  entrance: { title: "The cell's entrance", text: "Its web address and HTTPS.", icon: "globe" },
};

const stages: Record<Deploy["stage"], [string, Tone]> = {
  Queued: ["Queued", "wait"],
  Reading: ["Reading", "wait"],
  Understood: ["Waits for its start", "wait"],
  WaitingForYou: ["Waits for you", "wait"],
  Build: ["Preparing", "wait"],
  Start: ["Installing", "wait"],
  Try: ["Trying it on a copy", "wait"],
  Check: ["Checking", "wait"],
  Ready: ["Running", "ok"],
  WaitingForApproval: ["Ready to install", "wait"],
  Failed: ["Failed", "warn"],
  Cancelled: ["Cancelled", "none"],
};

export const deployState = (d: Deploy) => {
  // A malicious package holds it (E-463), started or not.
  if (d.malware?.open && !ended(d)) return { label: "Stopped", tone: "bad" as const };
  if (d.waitsFor === "no-room") return { label: "Waits for memory", tone: "wait" as const };
  if (d.waitsFor === "no-ai") return { label: "Waits for an AI", tone: "wait" as const };
  if (d.awaitsImage && !ended(d)) return { label: "Waits for its image", tone: "wait" as const };
  const [label, tone] = stages[d.stage];
  if (d.stage === "Failed" && d.fit && d.fit.result !== "Fits") return { label: "Does not fit", tone };
  return { label: (updating(d) && UPDATES[d.stage]) || label, tone };
};

/** An update of an app that keeps the company's changes (E-497): the app runs already, so nothing is installed. */
export const ownUpdate = (d: Deploy) => !!d.adapts && !!d.start?.appUID;
/** It updates an app that runs: nothing is installed. */
export const updating = (d: Deploy) => !!d.start?.appUID;
export const UPDATES: Partial<Record<string, string>> = { Build: "Building", WaitingForApproval: "Ready to update", Start: "Updating" };

/** The deploy ended: it neither runs nor waits for anyone. */
export const ended = (d: Deploy) => d.stage === "Ready" || d.stage === "Failed" || d.stage === "Cancelled";

/** Waits for a person to name it and say who it is for. */
export const startable = (d: Deploy) => d.stage === "Understood" && !d.start;

/** Credentials can be entered once it is started and until it is cancelled. */
export const takesCredentials = (d: Deploy) => !!d.start && !d.cancelled && d.credentials.length > 0;

/** The credentials the deploy still waits for. */
export const missing = (d: Deploy) => d.credentials.filter((c) => !c.set && !c.optional);

/** An own app the sandbox cannot run: its way out is to run as a company app (E-490). */
export const outside = (d: Deploy) => d.stage === "Failed" && d.start?.mode === "personal" && !!d.app && SPOKEN.asCompanyApp.test(d.summary ?? "");

/**
 * How the deploy runs again (E-195): read anew, with a new version of its
 * file, with new files, or not at all (catalog apps update from the catalog).
 */
export function again(d: Deploy): "read" | "text" | "files" | "none" {
  if (!ended(d) || d.input.kind === "catalog") return "none";
  if (d.input.kind === "upload") return "files";
  if (d.input.kind === "compose" || d.input.kind === "manifest") return "text";
  return "read";
}

/** What was given, in a few words. */
export function given(d: Deploy): string {
  const i = d.input;
  switch (i.kind) {
    case "git":
      return [i.url?.replace(/^(https|ssh):\/\/(git@)?/, ""), i.ref && `@ ${i.ref}`, i.path && `in ${i.path}`].filter(Boolean).join(" ");
    case "image":
      return i.url ?? "an image";
    case "upload":
      return i.file || "uploaded files";
    case "compose":
      return "a Compose file";
    case "manifest":
      return "a manifest";
    case "catalog":
      return `${i.catalog} from the catalog`;
    case "app":
      return `personal app ${i.app}`;
  }
}

/**
 * The app's latest deploy: the newest that made this app, by its uid, not
 * an earlier app of the name (deploys come newest first), then each that
 * ran it again since, also one that failed before it changed the app.
 */
// A deploy that put its app in place records its uid: Deploy and appUID
// reach main and the cells in one pull request, so no cell holds an older
// Ready deploy without one.
export function madeBy(deploys: Deploy[], uid: string) {
  let d = deploys.find((x) => (x.appUID || x.start?.appUID) === uid);
  for (let next; d && (next = deploys.find((x) => x.start?.follows === d!.name)); ) d = next;
  // A switch to a repository that has not gone through is no source yet (E-641).
  if (d?.start?.switch === "Now" && d.stage !== "Ready" && !d.start.follows) return undefined;
  return d?.adapts?.off ? undefined : d; // back on the published original (E-498)
}

/** The deploy a person's call made: only an agent's call is kept as a proposal (202, E-355). */
export const made = (x: Deploy | components["schemas"]["TaskProposal"]): Deploy => {
  if ("name" in x) return x;
  throw new Error(`The platform kept a proposal of ${x.operation} instead of making the deploy.`);
};

/** A name that is free: the wanted one, or it with the next number; a name holds 40 characters. */
export function freeName(want: string, taken: string[]): string {
  if (!taken.includes(want)) return want;
  const stem = want.replace(/-\d+$/, "");
  for (let i = 2; ; i++) {
    const next = `${stem.slice(0, 39 - String(i).length).replace(/-+$/, "")}-${i}`;
    if (!taken.includes(next)) return next;
  }
}

/** What a person typed: a repository's link (also git@host:team/app), an image, or an app's name (E-355), which has no slash, colon, dot or @. */
export const linkKind = (s: string): "git" | "image" | "name" => (/^(https?|ssh):\/\/|^[\w.-]+@[\w.-]+:[^/\s]+\//i.test(s.trim()) ? "git" : /[/:.@]/.test(s.trim()) ? "image" : "name");

/** What is wrong with a file for the upload, or nothing: the API takes these archives up to 100 MB. */
export const uploadProblem = (f: { name: string; size: number }) =>
  !/\.(zip|tar\.gz|tgz)$/i.test(f.name) ? `${f.name} is no .zip, .tar.gz or .tgz archive.` : f.size > 100 * 1024 ** 2 ? `${f.name} is larger than 100 MB.` : "";

/** A pasted file is a Compose file when it has services at its top (an App manifest or its bare spec has none), else a manifest. */
export const fileKind = (text: string): "manifest" | "compose" => {
  // A document marker reads as blanks, so a mapping after it on its line counts.
  text = text.replace(/^---(?=\s|$)/gm, "   ");
  const first = /^([ \t]*)[^\s#-]/m.exec(text);
  if (!first) return "manifest";
  const pad = first[1] ?? "";
  if (text[first.index + pad.length] !== "{") {
    return new RegExp(`^${pad}["']?services["']?[ \\t]*:`, "m").test(text) ? "compose" : "manifest";
  }
  // ponytail: braces inside quoted strings count too; a YAML parser if that misleads.
  let depth = 0;
  for (let i = first.index; i < text.length; i++) {
    const ch = text[i];
    if (ch === "{" || ch === "[") depth++;
    else if (ch === "}" || ch === "]") depth--;
    if (depth === 1 && (ch === "{" || ch === ",") && /^\s*["']?services["']?\s*:/.test(text.slice(i + 1, i + 40))) return "compose";
  }
  return "manifest";
};

// The setup a person chooses before the start (E-255): building blocks as
// switches, sign-in, ways in, storage, settings and secrets. The page edits
// a draft; only what differs from what the platform found goes to the API.
export type Setup = components["schemas"]["DeploySetup"];
export type BlockKey = "database" | "cache" | "bucket" | "turn" | "malwareScan" | "models" | "certificate" | "internet";
export type Engine = NonNullable<NonNullable<Setup["database"]>["engine"]>;
export type Login = NonNullable<Setup["login"]>;

/** The building blocks in a person's words, with the variables the app reads them from by default. */
/** personal: why a personal app goes without it. */
export const BLOCKS: { key: BlockKey; title: string; text: string; env: string; keyEnv?: string; icon: IconName; personal?: string }[] = [
  { key: "internet", title: "The internet", text: "Websites and services outside the cell. Off, the app finds nothing out there.", env: "", icon: "globe" },
  { key: "database", title: "Database", text: "A database of its own: PostgreSQL, MariaDB or MySQL.", env: "DATABASE_URL", icon: "database" },
  { key: "cache", title: "Cache", text: "A Redis-compatible cache of its own.", env: "REDIS_URL", icon: "bolt" },
  { key: "bucket", title: "Bucket", text: "An S3 bucket of its own; its name goes to S3_BUCKET, its key to AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY.", env: "AWS_ENDPOINT_URL", icon: "box" },
  { key: "turn", title: "Calls", text: "The cell's TURN server, so audio and video get through firewalls.", env: "TURN_ICE_SERVERS", keyEnv: "TURN_SECRET", icon: "phone", personal: "Only you open this app: it has nobody to call." },
  { key: "malwareScan", title: "Malware check", text: "The cell's scanner, which the app asks about each file people give it (ClamAV's protocol).", env: "CLAMAV_HOST", keyEnv: "CLAMAV_PORT", icon: "shield" },
  { key: "models", title: "AI models", text: "The cell's models through an OpenAI-compatible API, with a key of its own.", env: "OPENAI_BASE_URL", keyEnv: "OPENAI_API_KEY", icon: "spark" },
  {
    key: "certificate",
    title: "Encryption on its ports",
    text: "A certificate for its names, for apps that encrypt their own connections (mail, chat, databases); renewed by itself.",
    env: "TLS_CERT_FILE",
    keyEnv: "TLS_KEY_FILE",
    icon: "shield",
    personal: "Personal apps open no ports of their own.",
  },
];

export const ENGINES: readonly (readonly [Engine, string])[] = [
  ["postgres", "PostgreSQL"],
  ["mariadb", "MariaDB"],
  ["mysql", "MySQL"],
];

export const LOGINS: readonly (readonly [Login, string])[] = [
  ["proxy", "The cell's login in front"],
  ["oidc", "The app signs in with cell accounts"],
  ["none", "Open"],
];

export type Draft = {
  blocks: Record<BlockKey, { use: boolean; env: string; keyEnv: string }>;
  engine: Engine;
  login: Login;
  ports: { port: string; protocol: "TCP" | "UDP"; description: string }[];
  hosts: { subdomain: string; kind: "http" | "tcp"; port: string }[];
  storage: { path: string; size: string }[];
  settings: { name: string; value: string }[];
  /** value: what a person enters for a new one on a running app (E-800); was: the setting it comes from, whose value it keeps. */
  secrets: { name: string; description: string; value?: string; was?: boolean }[];
};

/** A size in GB, as people type it, from a Kubernetes quantity. */
const gib = (q?: string) => {
  const m = /^(\d+(?:\.\d+)?)(Gi|Mi|Ti)?$/.exec(q ?? "");
  if (!m) return q ?? "";
  const n = Number(m[1]) * (m[2] === "Mi" ? 1 / 1024 : m[2] === "Ti" ? 1024 : m[2] ? 1 : 1 / 1024 ** 3);
  return String(Math.round(n * 100) / 100);
};

/** Whether the app has a block: it reaches the internet unless it says no (E-1670). */
export const has = (found: Setup | undefined, key: BlockKey) => found?.[key]?.use ?? key === "internet";

/** An amount as people write it, in the budget's currency. */
export const money = (n: number, currency: string) => n.toLocaleString("en", { style: "currency", currency });

/** The draft a person starts from: what the platform found, or nothing switched on. */
export function draftOf(found?: Setup, personal = false): Draft {
  const block = (b: (typeof BLOCKS)[number]) => ({ use: has(found, b.key), env: b.env, keyEnv: b.keyEnv ?? "" });
  return {
    blocks: Object.fromEntries(BLOCKS.map((b) => [b.key, block(b)])) as Draft["blocks"],
    engine: found?.database?.engine || "postgres",
    login: found?.login || "proxy",
    ports: (found?.ports ?? []).map((p) => ({ port: String(p.port), protocol: p.protocol ?? "TCP", description: p.description ?? "" })),
    hosts: (found?.hosts ?? []).map((h) => ({ subdomain: h.subdomain, kind: h.kind ?? "http", port: h.port ? String(h.port) : "" })),
    storage: (found?.storage ?? []).map((s) => ({ path: s.path, size: gib(s.size) })),
    settings: (found?.settings ?? []).map((s) => ({ name: s.name, value: s.value ?? "" })),
    secrets: (found?.secrets ?? []).map((s) => ({ name: s.name, description: s.description ?? "" })),
  };
}

const ENV_NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;
// The API's rule for a name that holds a secret (internal/cell/secrets.go, secretWords).
const SECRET_WORDS = /(secret|credential|creds|passw|passphrase|pwd|token|salt|authorization|header[-_]?value|(api|access|auth|priv(ate)?|client|service|account|db|database|app|master|encryption|signing|session|jwt|hmac)[-_]?key|(\b|[_.-])pass\b)/i;
/** A setting of this name holds a secret: the API takes it only as a secret, entered after the start (E-257). */
export const secretName = (name: string) => SECRET_WORDS.test(name) || /[a-z]Pass\b/.test(name);
/** The setting at i becomes a secret, whatever its name (E-800). On a running app its value moves along. */
export function hide(d: Draft, i: number) {
  const [s] = d.settings.splice(i, 1);
  if (s && !d.secrets.some((x) => x.name === s.name)) d.secrets.push({ name: s.name, description: "", value: "", was: !!s.value });
}
const SUBDOMAIN = /^[a-z]([a-z0-9-]*[a-z0-9])?$/;
const portOK = (s: string) => /^\d+$/.test(s) && +s >= 1 && +s <= 65535;

/** What is wrong with the draft, in a person's words; empty when it can go. */
export function draftProblems(d: Draft, personal: boolean): string[] {
  const out: string[] = [];
  const dup = (keys: string[]) => keys.find((k, i) => k && keys.indexOf(k) !== i);
  for (const b of BLOCKS) {
    const x = d.blocks[b.key];
    if (b.env && x.use && (!ENV_NAME.test(x.env) || (b.keyEnv && !ENV_NAME.test(x.keyEnv)))) out.push(`${b.title}: a variable name has letters, digits and _ only.`);
  }
  if (!personal) {
    if (d.ports.some((p) => !portOK(p.port))) out.push("A port is a number from 1 to 65535.");
    if (dup(d.ports.map((p) => `${p.port}/${p.protocol}`))) out.push("A port is listed twice.");
    if (d.hosts.some((h) => !SUBDOMAIN.test(h.subdomain) || (h.port && !portOK(h.port)))) out.push("A name starts with a letter and has lowercase letters, digits and dashes; its port is a number.");
    if (d.hosts.some((h) => h.kind === "tcp" && !h.port)) out.push("A TLS stream needs the port it goes to.");
    if (dup(d.hosts.map((h) => h.subdomain))) out.push("A name is listed twice.");
  }
  if (d.storage.some((s) => !s.path.startsWith("/") || !(Number(s.size) > 0))) out.push("A folder starts with / and has a size above 0 GB.");
  if (dup(d.storage.map((s) => s.path))) out.push("A folder is listed twice.");
  if (d.settings.some((s) => !ENV_NAME.test(s.name))) out.push("A setting's name has letters, digits and _ only, not first a digit.");
  for (const s of d.settings) if (s.value && secretName(s.name)) out.push(`${s.name} looks like a secret: make it one, so nobody reads it back.`);
  if (dup(d.settings.map((s) => s.name))) out.push("A setting is listed twice.");
  if (d.secrets.some((s) => !ENV_NAME.test(s.name))) out.push("A secret's name has letters, digits and _ only, not first a digit.");
  if (dup(d.secrets.map((s) => s.name))) out.push("A secret is listed twice.");
  return out;
}

/**
 * The setup to send: what the person changed against what the platform
 * found, or nothing. Without a found manifest a block switched off is not
 * chosen, so the rules or the packer may still add it.
 */
export function setupFrom(found: Setup | undefined, d: Draft, personal: boolean): Setup | undefined {
  const out: Setup = {};
  for (const b of BLOCKS) {
    if (personal && b.personal) continue;
    const x = d.blocks[b.key];
    const was = has(found, b.key);
    const named = x.use && (x.env !== b.env || (b.keyEnv ?? "") !== x.keyEnv);
    const engine = b.key === "database" && x.use && d.engine !== (found?.database?.engine || "postgres");
    if (x.use !== was || named || engine) {
      out[b.key] = {
        use: x.use,
        ...(x.use && x.env !== b.env ? { env: x.env } : {}),
        ...(x.use && b.keyEnv && x.keyEnv !== b.keyEnv ? { keyEnv: x.keyEnv } : {}),
        ...(engine ? { engine: d.engine } : {}),
      };
    }
  }
  if (!personal && d.login !== (found?.login || "proxy")) out.login = d.login;
  // Each list: new or changed entries, and the found ones the person took away.
  const diff = <F, T>(was: F[] | undefined, now: T[], key: (x: F | T) => string, entry: (x: T) => Record<string, unknown>, same: (f: F, t: T) => boolean, gone: (f: F) => Record<string, unknown>) => {
    const res: Record<string, unknown>[] = [];
    for (const t of now) {
      const f = was?.find((x) => key(x) === key(t));
      if (!f || !same(f, t)) res.push(entry(t));
    }
    for (const f of was ?? []) if (!now.some((t) => key(t) === key(f))) res.push({ ...gone(f), remove: true });
    return res;
  };
  type P = NonNullable<Setup["ports"]>[number];
  type H = NonNullable<Setup["hosts"]>[number];
  type V = NonNullable<Setup["storage"]>[number];
  type E = NonNullable<Setup["settings"]>[number];
  type C = NonNullable<Setup["secrets"]>[number];
  if (!personal) {
    const ports = diff<P, Draft["ports"][number]>(
      found?.ports,
      d.ports,
      (x) => `${x.port}/${x.protocol ?? "TCP"}`,
      (t) => ({ port: +t.port, protocol: t.protocol, ...(t.description ? { description: t.description } : {}) }),
      (f, t) => (f.description ?? "") === t.description,
      (f) => ({ port: f.port, protocol: f.protocol ?? "TCP" }),
    );
    if (ports.length) out.ports = ports as P[];
    const hosts = diff<H, Draft["hosts"][number]>(
      found?.hosts,
      d.hosts,
      (x) => x.subdomain,
      (t) => ({ subdomain: t.subdomain, kind: t.kind, ...(t.port ? { port: +t.port } : {}) }),
      (f, t) => (f.kind ?? "http") === t.kind && String(f.port || "") === t.port,
      (f) => ({ subdomain: f.subdomain }),
    );
    if (hosts.length) out.hosts = hosts as H[];
  }
  const storage = diff<V, Draft["storage"][number]>(
    found?.storage,
    d.storage,
    (x) => x.path,
    (t) => ({ path: t.path, size: `${Number(t.size)}Gi` }),
    (f, t) => gib(f.size) === String(Number(t.size)),
    (f) => ({ path: f.path }),
  );
  if (storage.length) out.storage = storage as V[];
  const settings = diff<E, Draft["settings"][number]>(
    found?.settings,
    d.settings,
    (x) => x.name,
    (t) => ({ name: t.name, value: t.value }),
    (f, t) => (f.value ?? "") === t.value,
    (f) => ({ name: f.name }),
  );
  if (settings.length) out.settings = settings as E[];
  const secrets = diff<C, Draft["secrets"][number]>(
    found?.secrets,
    d.secrets,
    (x) => x.name,
    (t) => ({ name: t.name, ...(t.description ? { description: t.description } : {}) }),
    (f, t) => (f.description ?? "") === t.description,
    (f) => ({ name: f.name }),
  );
  if (secrets.length) out.secrets = secrets as C[];
  return Object.keys(out).length ? out : undefined;
}

/** Settings from pasted KEY=value lines (an .env file); comments, blanks and export go. */
export function parseEnv(text: string): { name: string; value: string }[] {
  const out: { name: string; value: string }[] = [];
  for (const line of text.split(/\r?\n/)) {
    const m = /^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*?)\s*$/.exec(line);
    if (!m) continue;
    let value = m[2]!;
    if (/^(["']).*\1$/.test(value)) value = value.slice(1, -1);
    out.push({ name: m[1]!, value });
  }
  return out;
}

type ReceiptLine = { icon: IconName; text: string; detail?: string; mark: "" | "+" | "-" };

/** What the app gets, line by line: what was found, + what the person adds, - what they take away. */
export function receipt(found: Setup | undefined, d: Draft, personal: boolean): ReceiptLine[] {
  const out: ReceiptLine[] = [];
  const login = personal ? "proxy" : d.login;
  out.push({ icon: "lock", text: { proxy: "Behind the cell's login", oidc: "Signs people in with cell accounts", none: "Open to anyone with the address" }[login], mark: login !== (found?.login || "proxy") ? "+" : "" });
  for (const b of BLOCKS) {
    const x = d.blocks[b.key];
    const was = has(found, b.key);
    if (personal && b.personal) continue;
    const engine = b.key === "database" ? ENGINES.find(([k]) => k === d.engine)?.[1] : "";
    const changed = b.key === "database" && d.engine !== (found?.database?.engine || "postgres");
    if (x.use) out.push({ icon: b.icon, text: engine ? `${b.title}, ${engine}` : b.title, detail: [x.env, b.keyEnv && x.keyEnv].filter(Boolean).join(", "), mark: was && !changed ? "" : "+" });
    else if (was) out.push({ icon: b.icon, text: b.title, mark: "-" });
  }
  const list = <F, T>(was: F[] | undefined, now: T[], key: (x: F | T) => string, line: (x: F | T) => Omit<ReceiptLine, "mark">) => {
    for (const t of now) if (key(t)) out.push({ ...line(t), mark: was?.some((f) => key(f) === key(t)) ? "" : "+" });
    for (const f of was ?? []) if (!now.some((t) => key(t) === key(f))) out.push({ ...line(f), mark: "-" });
  };
  if (!personal) {
    list(
      found?.ports,
      d.ports,
      (x) => (x.port ? `${x.port}/${x.protocol ?? "TCP"}` : ""),
      (x) => ({ icon: "globe", text: `Port ${x.port}/${x.protocol ?? "TCP"}`, detail: x.description || "an admin opens it" }),
    );
    list(
      found?.hosts,
      d.hosts,
      (x) => x.subdomain,
      (x) => ({ icon: "globe", text: `Name ${x.subdomain}`, detail: x.kind === "tcp" ? "a TLS stream" : "a web address" }),
    );
  }
  list(
    found?.storage,
    d.storage,
    (x) => x.path,
    // A found size has a unit (1Gi), a typed one is in GB.
    (x) => ({ icon: "disk", text: x.path, detail: `${/[A-Za-z]/.test(x.size ?? "") ? gib(x.size) : x.size} GB kept` }),
  );
  const names = (xs: { name: string }[]) => xs.map((x) => x.name).filter(Boolean);
  const sent = setupFrom(found, d, personal);
  const set = names(d.settings);
  if (set.length) out.push({ icon: "wrench", text: set.length === 1 ? "1 setting" : `${set.length} settings`, detail: set.join(", "), mark: sent?.settings ? "+" : "" });
  const sec = names(d.secrets);
  if (sec.length) out.push({ icon: "key", text: sec.length === 1 ? "1 secret you enter after the start" : `${sec.length} secrets you enter after the start`, detail: sec.join(", "), mark: sent?.secrets ? "+" : "" });
  return out;
}

// The deploy as connected phases (E-410): what happens one after the
// other, from the source to the running app. The history's stages map onto
// them; a loop (a manifest that did not run, so the packer writes the
// next) goes back to an earlier phase, which then runs again.
export type PhaseKey = "read" | "understand" | "prepare" | "try" | "install" | "check" | "run";
type PhaseState = "done" | "live" | "you" | "failed" | "stopped" | "todo" | "skipped";
export type Phase = {
  key: PhaseKey;
  title: string;
  /** What happens in it, in a person's words. */
  does: string;
  state: PhaseState;
  /** The history's entries that belong to it, oldest first. */
  entries: Deploy["history"];
  /** How often it ran: a loop runs a phase again. */
  runs: number;
  /** The packer agent does it. */
  agent?: boolean;
};

export const PHASES: Pick<Phase, "key" | "title" | "does" | "agent">[] = [
  { key: "read", title: "Fetch", does: "The platform fetches what was given: it clones the repository, pulls the image or unpacks the files, and keeps a copy in the cell." },
  { key: "understand", title: "Understand", does: "Rules read the files: Compose services, Dockerfiles, example settings and what the app needs. Every package it brings is compared with the known malicious ones. No AI is involved; the setup it proposes waits for a start." },
  { key: "prepare", title: "Prepare", agent: true, does: "The packer agent writes the app's manifest from what the rules found and the setup chosen, and the cell builds the images the Dockerfiles describe." },
  { key: "try", title: "Try", does: "The new version with your changes runs on a copy of the app, with the data of its last backup. Nobody sees the copy, it reaches nothing outside, and it goes away again." },
  { key: "install", title: "Install", does: "A person looks at what the app gets and installs it, entering credentials only they know. The platform takes a snapshot first and can roll it back." },
  { key: "check", title: "Check", does: "The platform checks that the app starts, answers at its address and stays healthy." },
  { key: "run", title: "Running", does: "The app runs in the cell. The platform backs it up, updates it and repairs it from here on." },
];

/** The phase a stage of the history belongs to; a wait for credentials is the install's, the packer's question its preparation's. */
function phaseOf(stage: string, note = ""): PhaseKey | null {
  switch (stage) {
    case "Queued":
    case "Reading":
      return "read";
    case "Understood":
      return "understand";
    case "Build":
      return "prepare";
    case "WaitingForYou":
      return SPOKEN.credentials.test(note) ? "install" : "prepare";
    case "Try":
      return "try";
    case "WaitingForApproval":
    case "Start":
      return "install";
    case "Check":
      return "check";
    case "Ready":
      return "run";
  }
  return null;
}

// What they are for an update of an app that keeps the company's changes
// (E-497): Git and the cell do it, and the version is tried first.
const OWN: Partial<Record<PhaseKey, Pick<Phase, "title" | "does">>> = {
  read: { title: "Put together", does: "The cell fetches your copy and its project, and Git puts your changes on the project's version. Where both changed the same place, it stops here and the app stays as it is." },
  prepare: { title: "Build", does: "The cell builds the result from the recipe in the repository and compares every package in it with the known malicious ones." },
  install: { title: "Update", does: "The app takes the new version: when you say so, or by itself where its update rules allow it. The platform takes a snapshot first and rolls back on its own if it does not start." },
};

// Changes that do not fit their project's version (E-497): no failure of the deploy.
const MISFIT: Partial<Record<string, string>> = { Collides: "Your changes do not fit", Unrelated: "The two share no history", BuildFails: "With your changes it does not build", CopyFails: "With your changes it does not run" };
/** What ended the deploy, in a few words. */
export const failure = (d: Deploy, phase?: Phase) => MISFIT[d.fit?.result ?? ""] ?? (ownUpdate(d) && phase?.key === "read" ? "The sources could not be put together" : `${phase?.title ?? "It"} failed`);

/** The deploy's phases and where each stands: the latest entry's phase is the one now; Failed and Cancelled end the one before them. */
export function phases(d: Deploy): Phase[] {
  const own = ownUpdate(d);
  const all = PHASES.filter((p) => (own ? p.key !== "understand" : p.key !== "try")).map((p) => (own ? { ...p, ...OWN[p.key], agent: p.agent && !!d.task } : updating(d) && p.key === "install" ? { ...p, ...OWN.install } : p));
  const out: Phase[] = all.map((p) => ({ ...p, state: "todo", entries: [], runs: 0 }));
  const at = (k: PhaseKey) => out.find((p) => p.key === k)!;
  let now: PhaseKey = "read";
  let last: PhaseKey | null = null;
  for (const h of d.history) {
    // Stopped at a malicious package, it stays in the phase that found it.
    let k: PhaseKey = (h.stage === "WaitingForYou" && SPOKEN.malicious.test(h.note ?? "") ? null : phaseOf(h.stage, h.note)) ?? now;
    if (own && k === "understand") k = "read"; // it starts by itself
    const p = at(k);
    p.entries.push(h);
    if (k !== last) p.runs++;
    last = now = k;
  }
  // A stage the history has not caught up with yet (a fresh deploy).
  const live = d.malware?.held ? null : phaseOf(d.stage, d.stage === "WaitingForYou" && missing(d).length ? "credentials" : "");
  if (live) now = own && live === "understand" ? "read" : live;
  const i = out.findIndex((p) => p.key === now);
  out.forEach((p, j) => {
    if (j < i) p.state = p.runs || (d.stage === "Ready" && p.key !== "prepare") ? "done" : "skipped";
  });
  const cur = out[i]!;
  if (d.stage === "Ready") cur.state = "done";
  else if (d.stage === "Failed") cur.state = "failed";
  else if (d.stage === "Cancelled") cur.state = "stopped";
  else if (d.stage === "WaitingForYou" || d.stage === "WaitingForApproval" || startable(d)) cur.state = "you";
  else cur.state = "live";
  return out;
}

/** The phase that needs looking at: where it failed, waits or works; else the last that ran. */
export const focus = (ps: Phase[]) => ps.find((p) => p.state === "failed" || p.state === "you" || p.state === "live" || p.state === "stopped") ?? ps.at(-1)!;
