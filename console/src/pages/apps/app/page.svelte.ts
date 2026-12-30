// The app page's state (E-578): what it read about one app, what the cards
// and the picture say of it, and everything one can do with it. The parts
// in this folder get it as one object, so a sheet, a card and the picture
// never read the same thing twice. Every change of the app is a change
// request: approved, backed up and recorded like any other.
import { untrack } from "svelte";
import { say } from "@cell/ui/keyboard";
import type { Adaptation } from "../../../lib/adapted";
import { api, must, type Api } from "../../../lib/api/client";
import { each } from "../../../lib/api/parts";
import type { components } from "../../../lib/api/schema";
import { calls, lastWeek, outage, pausedLine, perDay, purposeName, unused, useLine, workOn } from "../../../lib/apps";
import { headline, obj, open as isOpen, withChange, type Change } from "../../../lib/change";
import type { Container, Pod } from "../../../lib/container";
import { speaks } from "../../../lib/speaks";
import { andList, madeBy, type Deploy } from "../../../lib/deploy";
import { appBadge, appState, downSaid, isDown, isUp, startsAgain, faults, waitsForCert } from "../../../lib/home";
import { follow } from "../../../lib/live";
import { logoKeys, mark } from "../../../lib/logos";
import { upToDate } from "../../../lib/visit.svelte";
import { visit } from "../../../lib/visit";
import { itemPath } from "../../../lib/route";
import { cutFor, type Alert } from "../../../lib/sensor";
import { ask } from "../../../shell/ask.svelte";
import { task } from "../../../lib/task";
import { ago, localTimes } from "../../../lib/time";
import { goesBack, isVersion, cameAfter, versionOf } from "../../../lib/updates";
import type { PageProps } from "../../page";
import { sentenceEnd } from "../../../lib/text";
import { runs } from "../../storage/machines";
import { groupNames } from "../../../lib/groupname";
import { settle } from "../../../lib/settle";
import { toClipboard } from "../../../lib/clipboard";

const ON_ITS_WAY = "On its way. It takes a moment.";

type S = components["schemas"];
export type Backup = S["Backup"];
export type Note = { text: string; bad?: boolean; task?: string };
export type Attack = { app: string; since: string; until: string; by?: string; why?: string; paths?: string[] };
/** A part opened one click deeper; a way outside carries its name in `way`. */
export type Peek =
  | "" | "access" | "address" | "devices" | "update" | "usedFor" | "keys" | "models" | "acts" | "wiring" | "outside" | "way" | "door" | "purpose" | "knowledge" | "placement"
  | "store" | "datacopy" | "database" | "setup" | "history" | "events" | "signin" | "backups" | "mail" | "calls" | "container" | "repo" | "change" | "source" | "holes" | "notes" | "picture";

/** The first sentence of a long reason or message, as a sentence: the rest is one click deeper. */
export const first = (t: string) => {
  const end = sentenceEnd(t, ".:;", 25);
  return t.slice(0, end).replace(/[:;]$/, ".").replace(/\s+\([^)]*\)/g, "").replace(/^[a-z]+(?=\s)/, (w) => w[0]!.toUpperCase() + w.slice(1));
};
export const doneAt = (b: Backup) => b.completedAt ?? b.createdAt;
/** A size as the manifest writes it, in GiB; 0 for what is none. */
export const gib = (q: unknown) => {
  const m = /^(\d+(?:\.\d+)?)(Mi|Gi|Ti)$/.exec(String(q ?? ""));
  return m ? Number(m[1]) * { Mi: 1 / 1024, Gi: 1, Ti: 1024 }[m[2] as "Mi" | "Gi" | "Ti"] : 0;
};
const ENGINES: Record<string, string> = { postgres: "PostgreSQL", mariadb: "MariaDB", mysql: "MySQL" };
const why = (e: unknown) => (e instanceof Error ? e.message : String(e));

/** Somebody's own app, closed for the internet: only there the platform reads what it looked for. */
const looksOut = (a: S["App"], admin: boolean, me: string) =>
  !!a.owner && !obj(obj(a.spec).needs).internet && !a.copyOf && !a.cutOff && a.phase !== "Removing" && (a.owner === me || admin);

type Props = PageProps & { name: string };
export class AppPage {
  #p: Props;
  constructor(p: Props) {
    this.#p = p;
    this.#watch();
  }
  // The page is made anew for each app ({#key} in Apps.svelte).
  get name() { return this.#p.name; }
  get admin() { return this.#p.admin; }
  get me() { return this.#p.me.username; }
  get onnavigate() { return this.#p.onnavigate; }
  /** The cell's host opens the ports of apps at its firewall (E-720). */
  get hostOpens() { return !!this.#p.plan?.books; }
  /** Reads what lies around an app: who gets in, what leaves it. */
  get sees() { return this.#p.admin || this.#p.role === "auditor"; }

  /* What the API answered. */
  app = $state<S["App"] | null>(null);
  gone = $state(false);
  failed = $state<unknown>(null);
  backups = $state<Backup[] | null>(null);
  changes = $state<Change[]>([]);
  pods = $state<Pod[] | null>(null);
  events = $state<S["AppEvent"][]>([]);
  deploys = $state<Deploy[]>([]);
  tasks = $state<S["Task"][]>([]);
  sensed = $state<Alert>();
  sensor = $state<S["Sensor"]>();
  // What moves slowly, read again once a change of the app moved.
  nodes = $state<S["Node"][]>([]);
  others = $state<S["App"][]>([]);
  plans = $state<S["PendingUpdate"][]>([]);
  places = $state<S["BackupTarget"]["places"]>();
  /** Where backups go, as its address says. */
  target = $state("");
  use = $state<S["MappedApp"]["use"]>();
  disk = $state<S["Storage"]["apps"][number]>();
  /** What it keeps in the cell's object storage, and the machine that has it. */
  bucket = $state<{ bytes: number; machine: string }>();
  wiring = $state<S["Wiring"]>();
  week = $state<{ use: number[]; down: number[]; peak: number; limit: number; busy: boolean }>();
  bound = $state<S["BoundaryApp"]>();
  /** Whether it was answered who gets in and what goes out, or refused. */
  boundRead = $state(false);
  names = $state<Record<string, string>>({});
  today = $state<number>();
  cert = $state<S["Certificates"]["certificates"][number]>();
  attack = $state<Attack | null>(null);
  rules = $state<S["ReachRules"]>();
  notes = $state<S["Note"][]>([]);
  promises = $state<S["Promise"][]>([]);
  /** What stands above the version, so it is there with the page; Adapted reads it again. */
  adaptation = $state.raw<Adaptation | null>(null);
  wish = $state<{ hosts: string[]; line: string } | null>(null);
  cellSource = $state<"apply" | "wait">("wait");
  missed = $state<string[]>([]);
  missedSlow = $state<string[]>([]);

  /* Where the person is on the page. */
  peek = $state<Peek>("");
  way = $state("");
  night = $state("");
  inspect = $state.raw<{ pod: Pod; c: Container } | null>(null);
  note = $state<Note | null>(null);
  #followed = "";
  asking = $state(false);
  confirming = $state("");
  copied = $state("");
  later = $state("");
  close = () => (this.peek = "");
  /** Right to what the app itself wrote. */
  openLog = () => {
    const it = speaks(this.pods ?? [], this.name);
    if (!it) return;
    this.inspect = it;
    this.peek = "container";
  };
  show = (p: Peek) => (this.peek = p);

  #at() { return { params: { path: { name: this.name } } }; }

  load = async (from: Api = api) => {
    const at = this.#at();
    try {
      // Everything that does not need the app's own answer starts with it.
      const gotP = from.GET("/v0/apps/{name}", at);
      const backupsP = from.GET("/v0/apps/{name}/backups", at).then(must);
      const changesP = from.GET("/v0/changes", { params: { query: { app: this.name } } }).then(must);
      backupsP.catch(() => {}); // a gone app answers 404 below; Promise.all reports the rest
      changesP.catch(() => {});
      // What the first screen says needs these too: its name beside the other
      // apps', and what it looked for on the internet. Read later, they would
      // push down what stands below (E-1360).
      const othersP = this.app ? undefined : from.GET("/v0/apps").then(must);
      othersP?.catch(() => {}); // the slow round reads them again and says so
      // Each part only for who may read it (the routes in internal/api/routes.go): what
      // runs inside is for admins (E-63).
      const readP = each([
        ["containers", this.admin, async () => (this.pods = must(await from.GET("/v0/apps/{name}/pods", at)))],
        ["events", this.admin, async () => (this.events = must(await from.GET("/v0/apps/{name}/events", at)).sort((x, y) => y.last.localeCompare(x.last)))],
        ["deploys", this.admin, async () => (this.deploys = must(await from.GET("/v0/deploys")))],
        ["agents", this.admin, async () => (this.tasks = must(await from.GET("/v0/tasks")))],
      ]);
      const got = await gotP;
      if (got.response.status === 404) {
        this.gone = true;
        return;
      }
      const a = must(got);
      const cutP = each([
        ["what it looked for on the internet", !this.app && looksOut(a, this.admin, this.me), async () => (this.wish = must(await from.GET("/v0/apps/{name}/wishes", at))[0] ?? null)],
        ["its changes", !this.app && !!a.adapted, async () => (this.adaptation = must(await from.GET("/v0/apps/{name}/adaptation", at)))],
        ["what disconnected it", this.admin && a.cutOff, async () => (this.sensed = cutFor(must(await from.GET("/v0/alerts", { params: { query: { app: this.name } } })).alerts).get(this.name))],
      ]);
      const [b, c, missed, cut, others] = await Promise.all([backupsP, changesP, readP, cutP, othersP?.catch(() => undefined)]);
      missed.push(...cut);
      // A link to its knowledge (/apps/<name>#knowledge), to who may open it or to its backups, opens it once.
      if (!this.app && a.knowledge && location.hash === "#knowledge") this.show("knowledge");
      if (!this.app && this.admin && !a.owner && location.hash === "#access") this.show("access");
      if (!this.app && location.hash === "#backups") this.show("backups");
      if (others) this.others = others;
      this.app = a;
      this.backups = b.sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      this.changes = c.sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      this.missed = missed;
      this.gone = false;
      this.failed = null;
    } catch (e) {
      this.failed = e;
    }
  };
  readNotes = async (from: Api = api) => {
    const mine = must(await from.GET("/v0/notes")).filter((n) => n.scope.kind === "app" && n.scope.name === this.name && !n.retiredAt);
    this.notes = mine.sort((x, y) => y.createdAt.localeCompare(x.createdAt));
  };
  readAttack = async (from: Api = api) => {
    const list = (must(await from.GET("/v0/protection")).underAttack ?? []) as Attack[];
    this.attack = list.find((x) => x.app === this.name) ?? null;
  };
  readRules = async (from: Api = api) => {
    this.rules = must(await from.GET("/v0/apps/{name}/rules", this.#at()));
  };
  /** All of it was read once: from then on every part is as high as it is. */
  whole = $state(false);
  slow = async (from: Api = api) => {
    const name = this.name, a = this.app;
    if (!a) return;
    this.missedSlow = await each([
      ["machines", true, async () => (this.nodes = must(await from.GET("/v0/nodes")))],
      ["the other apps", true, async () => (this.others = must(await from.GET("/v0/apps")))],
      ["planned updates", true, async () => (this.plans = must(await from.GET("/v0/updates")).filter((u) => u.app === name))],
      ["where backups go", true, async () => {
        const t = must(await from.GET("/v0/backup-target"));
        this.places = t.places;
        this.target = t.endpoint ? t.endpoint.replace(/^\w+:\/\//, "").replace(/[:/].*$/, "") : (t.where ?? "");
      }],
      ["the cell's update settings", true, async () => (this.cellSource = must(await from.GET("/v0/update-settings")).sourceUpdates)],
      ["how full its disks are", !!a.data || obj(obj(a.spec).needs).bucket === true, async () => {
        const d = must(await from.GET("/v0/storage")), kept = d.files?.apps.find((x) => x.app === name)?.bytes;
        this.disk = d.apps.find((x) => x.app === name);
        this.bucket = kept ? { bytes: kept, machine: d.files!.machine } : undefined;
      }],
      ["use", this.admin, async () => (this.use = must(await from.GET("/v0/capabilities")).apps.find((m) => m.app === name)?.use)],
      ["what it is wired to", this.sees, async () => (this.wiring = must(await from.GET("/v0/wiring", { params: { query: { app: name, range: "7d" } } })))],
      ["the last seven days", this.admin, async () => {
        const [uses, broke] = await Promise.all([
          from.GET("/v0/apps/{name}/usage", { params: { path: { name }, query: { range: "7d" } } }),
          from.GET("/v0/actions", { params: { query: { broke: true, since: lastWeek() } } }),
        ]), u = must(uses);
        this.week = { use: perDay(u), down: outage(u, Date.now(), broke.data?.actions), peak: Math.max(0, ...u.points.map((p) => p.memory ?? 0)), limit: u.memoryLimit ?? 0, busy: (u.points.at(-1)?.requests ?? 0) > 0 };
      }],
      ["who gets in", this.sees, async () => {
        const b = must(await from.GET("/v0/boundary").finally(() => (this.boundRead = true)));
        this.bound = b.apps.find((x) => x.name === name);
        this.names = Object.fromEntries(b.people.map((p) => [p.username, p.name || p.username]));
      }],
      ["who was there today", this.sees, async () => (this.today = must(await from.GET("/v0/sign-ins")).today.find((x) => x.app === name)?.people ?? 0)],
      ["its certificate", this.sees && !!a.url, async () => {
        const host = new URL(a.url!).host;
        // A wildcard covers one label: *.example.com is for wiki.example.com.
        const covers = (n: string) => n === host || (n.startsWith("*.") && n.slice(1) === host.slice(host.indexOf(".")));
        this.cert = must(await from.GET("/v0/certificates")).certificates.find((c) => c.names.some(covers));
      }],
      ["attacks", this.sees && !!a.url, () => this.readAttack(from)],
      ["who it lets in", this.sees && this.ruled, () => this.readRules(from)],
      ["what it does while it runs", this.sees && !a.owner, async () => (this.sensor = must(await from.GET("/v0/alerts", { params: { query: { app: name } } })))],
      ["my notes", this.admin, () => this.readNotes(from)],
      ["my promises", this.admin, async () => (this.promises = must(await from.GET("/v0/promises")))],
      ["what it looked for on the internet", this.wishes, async () => (this.wish = must(await from.GET("/v0/apps/{name}/wishes", this.#at()))[0] ?? null)],
    ]);
    if (!this.wishes) this.wish = null;
    this.whole = true;
  };
  // Live events reload at once (a burst counts once); the poll covers what
  // is not on the stream (pods), quickly while the app is not settled.
  #settled = $derived(!!this.app && (((this.app.phase === "Ready" || this.app.phase === "NeedsAttention") && isUp(this.app)) || this.app.phase === "Paused"));
  reload = upToDate(this.load, { every: () => (this.#settled ? 15000 : 5000), on: true, tasks: true });
  #rest = visit(this.slow);
  // Who came in at once changed nothing on the app itself.
  recount = () => void this.#rest.run();

  // What it answers slowly is read once the app is there, and again when it moved.
  #watch() {
    $effect(() => () => ((this.#followed = ""), this.#rest.stop()));
    const moved = $derived(this.app ? `${this.app.phase} ${this.app.url ?? ""} ${this.changes.map((c) => c.name + c.phase).join()}` : "");
    $effect(() => {
      if (moved) untrack(() => void this.#rest.run());
    });
  }

  /* Doing something: one request at a time, and what became of it. */
  act = async (what: () => Promise<Note>) => {
    this.confirming = "";
    this.note = null;
    try {
      this.note = await what();
      await this.reload.run();
    } catch (e) {
      this.note = { text: why(e), bad: true };
    }
  };
  // A form that stays open on a refusal needs the failure and shows it itself.
  orThrow = async (what: () => Promise<Note>) => {
    let refused: unknown = null;
    await this.act(async () => {
      try {
        return await what();
      } catch (e) {
        refused = e;
        throw e;
      }
    });
    if (refused) {
      this.note = null;
      throw refused;
    }
  };
  // What the API says about the change: it runs when the person may decide it
  // themselves (E-692), else it waits for someone who may.
  outcome = (c: Change): Note => {
    this.changes = withChange(this.changes, c);
    if (c.approval.required && !c.approval.decision) return { text: "Sent for approval. It runs once someone approves it." };
    void this.#follow(c.name);
    return { text: ON_ITS_WAY };
  };
  // Says how it ended where the person asked for it (E-910), unless they moved on.
  #follow = async (change: string) => {
    this.#followed = change;
    const gone = () => this.#followed !== change || (!!this.note && this.note.text !== ON_ITS_WAY);
    const c = await settle(async () => must(await api.GET("/v0/changes/{name}", { params: { path: { name: change } } })), gone);
    if (!c || this.#followed !== change || this.note?.text !== ON_ITS_WAY) return;
    this.note = c.phase === "Succeeded" ? { text: "Done." } : c.phase === "WaitingForApproval" ? { text: "Sent for approval. It runs once someone approves it." } : { text: c.message || "It did not work, so I left it as it was.", bad: true };
  };
  send = async (patch: Record<string, unknown>, reason: string) => this.outcome(must(await api.PATCH("/v0/apps/{name}", { ...this.#at(), body: { patch, reason } })));
  // A form keeps its own failure (patch); a one-click change says it in the note (change).
  patch = (p: Record<string, unknown>, reason: string) => this.orThrow(() => this.send(p, reason));
  change = (p: Record<string, unknown>, reason: string) => this.act(() => this.send(p, reason));

  // A backup is not a change: it starts at once.
  startBackup = async () => must(await api.POST("/v0/apps/{name}/backups", this.#at()));
  backupNow = () => this.act(async () => (await this.startBackup(), { text: "Backup started." }));
  restore = (b: Backup) => this.act(async () => this.outcome(must(await api.POST("/v0/apps/{name}/restore", { ...this.#at(), body: { backup: b.name, reason: "restored from the console" } }))));
  openCopy = (b: Backup) => this.act(async () => this.outcome(must(await api.POST("/v0/apps/{name}/copy", { ...this.#at(), body: { backup: b.name, reason: "copied from the console" } }))));
  remove = (deleteData: boolean) =>
    this.act(async () => this.outcome(must(await api.DELETE("/v0/apps/{name}", { params: { path: { name: this.name }, query: { deleteData, reason: "removed from the console" } } }))));
  // A diagnosis is an agent task, not a change: it only reads.
  diagnosis = async () => must(await api.POST("/v0/tasks", { body: { kind: "diagnose", app: this.name } }));
  diagnose = () => this.act(async () => ({ text: "Ops is looking into it.", task: (await this.diagnosis()).name }));
  // A restart starts new pods; settings and data stay.
  restart = async () => {
    if (this.asking) return;
    this.asking = true;
    await this.act(async () => this.outcome(must(await api.POST("/v0/apps/{name}/restart", { ...this.#at(), body: { reason: "restarted from the console" } }))));
    this.asking = false;
  };
  // Setup done (E-420).
  finishSetup = async () => {
    this.outcome(must(await api.POST("/v0/apps/{name}/first-sign-in/done", this.#at())));
    this.note = { text: `Setup done. Everyone who may use ${this.title} can open it in a moment.` };
    await this.reload.run();
  };
  // A new password for its admin (E-635). The
  // sheet follows the change by its name and shows the password then.
  newPassword = async () => {
    this.confirming = "";
    const c = must(await api.POST("/v0/apps/{name}/first-sign-in/password", this.#at()));
    this.changes = withChange(this.changes, c);
    return c.name;
  };
  // Its content in Knowledge (E-479), or all of its data (E-920).
  setKnowledge = (on: boolean) =>
    this.act(async () => {
      const reason = on ? "its content comes into Knowledge, from the console" : "its content stays out of Knowledge, from the console";
      this.outcome(must(await api.PATCH("/v0/apps/{name}", { ...this.#at(), body: { patch: this.app?.knowledge?.data ? { knowledge: { read: on } } : { connector: { off: on ? null : true } }, reason } })));
      return { text: on ? `${this.title}'s content comes into Knowledge in a few minutes.` : `${this.title}'s content leaves Knowledge in a few minutes.` };
    });
  setLeftOut = (leaveOut: string[], what: string) => this.change({ knowledge: { leaveOut } }, `what goes to Knowledge changed in the console: ${what}`);
  // Its setup in a deploy's words (E-361), and where it runs (E-350).
  setup = (x: S["DeploySetup"], values?: Record<string, string>) =>
    this.act(async () => {
      const done = this.outcome(must(await api.PUT("/v0/apps/{name}/setup", { ...this.#at(), body: { setup: x, reason: "changed its setup in the console", ...(values ? { values } : {}) } })));
      this.close();
      return done;
    });
  setOnline = (on: boolean) => this.setup({ internet: { use: on } });
  setPlacement = (p: { site?: string; sensitive?: boolean }, reason: string) => this.patch({ placement: { site: p.site ?? null, sensitive: p.sensitive ?? null } }, reason);
  /** The other apps it uses for the person signed in to it (E-529). */
  setAppTools = (appTools: { app: string; groups?: string[] }[], reason: string) =>
    this.orThrow(async () => this.outcome(must(await api.PUT("/v0/apps/{name}/app-tools", { ...this.#at(), body: { appTools, reason } }))));
  takeBack = (n: number) => this.act(async () => this.outcome(must(await api.DELETE("/v0/apps/{name}/command-rules/{n}", { params: { path: { name: this.name, n } } }))));
  // Pause it while nobody needs it, start it again (E-569).
  pauseIt = async (on: boolean) => {
    this.outcome(must(await api.PATCH("/v0/apps/{name}", { ...this.#at(), body: { patch: { paused: on } } })));
    await this.reload.run();
    return on ? `${this.title} is backed up first, then it stops. Its data and settings stay.` : `${this.title} starts again. It is back in a minute or two.`;
  };
  setPaused = (on: boolean) => this.act(async () => ({ text: await this.pauseIt(on) }));
  setAutoUpdate = (on: boolean) => this.change({ autoUpdate: on }, on ? "updates from the catalog turned on in the console" : "held at its version in the console: no more updates from the catalog");
  // A second copy of its data on another machine (E-244).
  setCopy = (on: boolean) => this.change({ secondCopy: on }, on ? "second copy of the data turned on in the console" : "second copy of the data turned off in the console");
  // What it asks its AI, shown in the apps that take traces (E-777).
  setTraced = (on: boolean) => this.change({ traceModels: on }, on ? "what it asks its AI is shown for looking into, turned on in the console" : "what it asks its AI is no longer shown, turned off in the console");
  undo = (c: Change) => this.act(async () => this.outcome(must(await api.POST("/v0/changes/{name}/undo", { params: { path: { name: c.name } } }))));
  // What its Git source brings by itself (E-363), and whether a new build applies itself (E-385).
  setUpdates = (to: "hold" | "commits" | "releases", apply: "apply" | "wait" | undefined) =>
    this.act(async () => {
      must(await api.PUT("/v0/deploys/{name}/updates", { params: { path: { name: this.gitSource!.name } }, body: { follow: to, apply } }));
      return { text: to === "hold" ? `${this.title} stays at its version.` : apply === "wait" ? "I ask before each new version from now on." : "New versions come by themselves from now on." };
    });
  // A deploy that updates it from its source or makes a personal app the company's.
  toDeploy = async (start: () => Promise<Deploy>) => {
    this.note = null;
    try {
      this.onnavigate(itemPath("/deploys", (await start()).name));
    } catch (e) {
      this.note = { text: why(e), bad: true };
    }
  };
  // The address to hand out, copied in one click.
  copy = async (text: string) => {
    try {
      await toClipboard(text);
      this.copied = text;
      setTimeout(() => this.copied === text && (this.copied = ""), 1600);
    } catch (e) {
      this.note = { text: why(e), bad: true };
    }
  };
  // Deciding on a waiting change right here, as the person may (mayDecide).
  said = $state<Record<string, { word: string; error?: unknown }>>({});
  deciding = $state("");
  decide = async (c: Change, yes: boolean) => {
    this.deciding = c.name;
    try {
      if (yes) must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
      else must(await api.POST("/v0/changes/{name}/reject", { params: { path: { name: c.name } } }));
      this.said[c.name] = { word: yes ? "Approved" : "Declined" };
      say(this.said[c.name]!.word);
      this.note = null; // "Sent for approval" is over
      await this.reload.run();
    } catch (e) {
      this.said[c.name] = { word: "", error: e };
    } finally {
      this.deciding = "";
    }
  };
  // An update of the app that is asked for or runs, and writes this part.
  #asked(has: (p: Record<string, unknown>) => boolean) {
    return this.changes.some((c) => isOpen(c) && c.action === "update" && has(obj(c.patch)));
  }

  /* What it is. */
  title = $derived(this.app?.title || this.name);
  mark = $derived(this.app ? mark(logoKeys(this.app)) : undefined);
  purpose = $derived(purposeName(this.app?.purpose?.capabilities, this.app?.usedFor));
  host = $derived(this.app?.url?.replace(/^https?:\/\//, "").replace(/\/$/, "") ?? "");
  spec = $derived(obj(this.app?.spec));
  needs = $derived(obj(this.spec.needs));
  /** A database on its own: it runs no program of its own and has no web address. */
  block = $derived(!obj(this.spec.source).image && !obj(this.spec.source).helm);
  /** The kind of its database, by the name people know. */
  engine = $derived(this.needs.database ? (ENGINES[String(obj(this.needs.database).engine ?? "postgres")] ?? "its own") : "");
  mine = $derived(!!this.app?.owner && this.app.owner === this.me);
  /** What the button of a change says: whoever may decide it is not asked again (E-692). */
  verb = $derived(this.admin || this.mine ? "Save" : "Propose");
  machines = $derived((this.nodes.some((n) => runs(n).includes(this.name)) ? this.nodes.filter((n) => runs(n).includes(this.name)) : this.nodes.filter((n) => n.apps.includes(this.name))).map((n) => n.name).sort());
  imageApp = $derived(!!obj(obj(this.spec.source).image).repository);
  wantsCalls = $derived(this.needs.sfu !== undefined);
  talks = $derived((Array.isArray(this.needs.models) && this.needs.models.length > 0) || this.needs.speech === true);
  online = $derived((this.needs.internet as boolean | undefined) ?? !this.app?.owner);
  onlineAsked = $derived(this.changes.find((c) => isOpen(c) && c.action === "update" && "internet" in obj(obj(c.patch).needs)));
  // What a person's own app looked for on the internet and may not reach
  // (E-491): its owner decides, at the top.
  wishes = $derived(!!this.app && looksOut(this.app, this.admin, this.me));
  wishing = $derived(!!this.wish && this.mine && this.wish.hosts[0] !== this.later && !this.onlineAsked);
  missing = $derived(this.app?.credentials.filter((c) => !c.set && !c.optional) ?? []);
  // Why a need waits, as the operator says it ("mail: ...").
  waitFor = (need: string) => this.app?.conditions.find((c) => c.status === "False" && c.message?.startsWith(need))?.message?.replace(/^[a-z ]+: /, "") ?? "";
  // As ActsFor decides whether it has anything to show.
  authMode = $derived(obj(obj(this.spec.access).auth).mode);
  links = $derived(this.app ? this.app.platformApi.length + this.app.appTools.length + this.app.usedBy.length : 0);
  actsFor = $derived(!!this.app && ((!!this.spec.mcp && this.authMode === "oidc") || this.links > 0 || !!obj(this.spec.access).platformEvents || (this.admin && this.authMode === "oidc" && !this.spec.copyOf)));
  /** How its first admin gets in, when there is something to show them. */
  adminWay = $derived(!!this.app?.url && !this.app.cutOff && !this.app.firstSignIn.pending && (this.admin || this.mine));
  /** Its admin has a password of the app's own, which the sheet shows or makes anew (E-635). */
  adminPassword = $derived(this.adminWay && (this.app!.firstSignIn.reset || !["", "cell", "wizard"].includes(this.app!.firstSignIn.way)));
  /** Reach rules are for the company's apps: a person's own app is theirs alone, a copy opens to nobody. */
  ruled = $derived(!!this.app && !this.app.owner && !this.app.copyOf);

  /* Its version. */
  // A database on its own has its engine where an app has a version.
  runs = $derived(!this.app ? "" : this.block ? this.engine : this.app.runningVersion || this.app.version);
  // The catalog's version, for an app that comes from the catalog alone (E-636).
  offered = $derived(this.app?.catalog?.version ?? "");
  /** A release that is out and not taken yet: not long enough out, for what gives it time (E-640). */
  soon = $derived.by(() => {
    const out = this.app?.catalog?.follows?.waiting ?? "";
    return out && cameAfter(out, this.runs) ? out : "";
  });
  newer = $derived(this.app?.catalog?.newer ? this.app.catalog.version : "");
  source = $derived(this.app ? madeBy(this.deploys, this.app.uid) : undefined);
  gitSource = $derived(this.source?.input.kind === "git" && this.source.start && !this.app?.adapted ? this.source : undefined);
  /** It runs an image of its own that a repository could take over (E-641). */
  switchable = $derived(!!this.app && this.admin && this.imageApp && !this.app.adapted && !this.app.copyOf && (!this.app.owner || this.mine));
  following = $derived<"hold" | "commits" | "releases">(this.gitSource?.updates?.follow ?? "hold");
  applies = $derived(this.gitSource?.updates?.apply ?? this.cellSource);
  autoUpdate = $derived(this.spec.autoUpdate === true);
  autoAsked = $derived(this.#asked((p) => typeof p.autoUpdate === "boolean"));
  updating = $derived(this.changes.find((c) => isOpen(c) && isVersion(c)));
  restarting = $derived(this.changes.some((c) => isOpen(c) && c.action === "restart"));

  /* Its data. */
  lastOk = $derived(this.backups?.filter((b) => b.phase === "Completed").reduce<Backup | undefined>((n, b) => (!n || doneAt(b) > doneAt(n) ? b : n), undefined));
  /** The platform keeps one by itself where there is room (E-1673), so what is there counts, not what was asked for. */
  copyOn = $derived(this.spec.secondCopy === true || (!!this.app?.data && this.app.data.secondCopy !== "Off"));
  copyAsked = $derived(this.#asked((p) => typeof p.secondCopy === "boolean"));
  tracedAsked = $derived(this.#asked((p) => typeof p.traceModels === "boolean"));
  placementAsked = $derived(this.#asked((p) => "placement" in p));
  growAsked = $derived(this.#asked((p) => "volumes" in obj(p.needs) || "database" in obj(p.needs)));
  vols = $derived((Array.isArray(this.needs.volumes) ? (this.needs.volumes as unknown[]) : []).map(obj));
  // A database without a size ("0") has the operator's 1Gi.
  db = $derived.by((): Record<string, unknown> => {
    const d = obj(this.needs.database);
    return { ...d, size: !d.size || d.size === "0" ? "1Gi" : d.size };
  });
  growable = $derived(this.vols.some((v) => gib(v.size)) || (!!this.needs.database && gib(this.db.size) > 0));

  /* How it stands. */
  paused = $derived(this.app?.phase === "Paused");
  pauseAsked = $derived(this.#asked((p) => "paused" in p));
  /** What was asked is that it starts again, not that it pauses. */
  startAsked = $derived(this.#asked((p) => "paused" in p && !p.paused));
  // Only a company app that runs something pauses (E-569).
  pausable = $derived(!!this.app && !this.app.owner && !this.app.copyOf && !this.block && !this.app.cutOff && this.app.phase !== "Removing");
  working = $derived(workOn(ask.atWork(this.tasks), this.name));
  badge = $derived(this.app ? (this.app.phase === "Ready" && this.updating?.phase === "Running" ? "upd" : appBadge(this.app, ask.atWork(this.tasks))) : "");
  ready = $derived(this.app?.conditions.find((c) => c.type === "Ready"));
  certWait = $derived(this.app && waitsForCert(this.app) ? localTimes((this.ready?.message ?? "").replace(/^certificate: /, "")) : "");
  certCalm = $derived(this.ready?.reason === "CertificateWaits" || this.certWait === "being issued");
  // What is wrong, shown at all only when it is no calm wait for a certificate and no moment of a restart.
  wrong = $derived(this.app && !this.app.cutOff && !this.certCalm ? faults(this.app) : []);
  waiting = $derived(this.changes.filter((c) => c.phase === "WaitingForApproval" && c.mayDecide));
  theirs = $derived(this.changes.filter((c) => c.phase === "WaitingForApproval" && !c.mayDecide));
  cut = $derived(this.changes.find((c) => c.action === "isolate"));
  returning = $derived(this.changes.some((c) => c.action === "reconnect" && isOpen(c)));
  recent = $derived(this.changes.find((c) => c.phase !== "WaitingForApproval"));
  short = (c: Change) => headline(c, this.title);
  up = $derived(!!this.app && isUp(this.app) && !this.app.cutOff);

  // The one sentence, and the line under it. It has both names, for people come from a tile that says "Passwords" (E-1335).
  sentence = $derived.by(() => {
    const a = this.app;
    if (!a) return "";
    const t = calls(this.others.length ? this.others : [a]).full(a.name);
    if (a.cutOff) return `${t} is disconnected from the network.`;
    if (isDown(a)) return this.working ? `${t} does not start.` : downSaid(a, t);
    if (this.certWait) return `${t} waits for its certificate.`;
    if (a.phase === "Installing" || a.phase === "") return `${t} is on the way.`;
    if (a.phase === "Restoring") return `${t} comes back from a backup.`;
    if (a.phase === "RollingBack") return `${t} goes back to how it was.`;
    // A new setting goes through the same steps as a new version, and is none.
    const last = this.changes.toSorted((x, y) => y.createdAt.localeCompare(x.createdAt))[0];
    if (this.badge === "upd") return last && !isVersion(last) ? `${t} is taking over a change.` : last && goesBack(last) ? `${t} goes back to ${versionOf(last)}.` : `${t} is getting an update.`;
    if (startsAgain(a)) return `${t} is starting again.`;
    if (a.phase === "Ready" && !isUp(a)) return `${t} does not answer.`;
    if (a.phase === "NeedsAttention") return `${t} needs a look.`;
    if (a.phase === "Ready") return `${t} is running.`;
    return `${t} is ${appState(a).label.toLowerCase()}.`;
  });
  // How many people came within 30 days: of those who may open it where the
  // cell names them, else as it counted; undefined when it does not know.
  seen = $derived(this.bound?.signedIn && !this.app?.owner ? this.bound.mayOpen.filter((u) => this.bound!.signedIn!.includes(u)).length : this.use?.signedIn);
  sub = $derived.by(() => {
    const a = this.app;
    if (!a) return "";
    if (isDown(a) && this.working) return "I am repairing it right now. You need to do nothing.";
    // "Find out what is wrong" beside "is running" would say both.
    if (this.up && this.working?.kind === "diagnose" && !this.working.reportedBy) return "It works again. I am still finding out why it did not, so that it stays that way.";
    if (this.working) return task(this.working, this.title);
    if (a.cutOff) return "Nobody opens it, and it reaches nothing outside. Its data is untouched.";
    if (this.paused) return pausedLine(a.paused);
    if (this.certWait) return this.certWait === "being issued" ? "Its address opens once the certificate is there, usually within a minute." : `${this.ready?.reason === "CertificateWaits" ? "Only time helps here" : "What holds it up"}: ${this.certWait}.`;
    if (this.badge === "upd") return "Usually done within a few minutes. I backed it up first; if anything goes wrong, I put it back.";
    if (startsAgain(a)) return "Its sign-in starts anew, usually done within a minute or two. You need to do nothing.";
    if (a.phase === "Ready" && !isUp(a)) return "It may just be starting. If it does not come back within a few minutes, I say here what is wrong.";
    if (a.trouble) return a.trouble.detail;
    if (isDown(a)) return "It does not pass its health check.";
    // Who came is told once all of it is read: before, it would say "nobody" and take it back.
    const facts = [!this.whole ? "" : this.today ? `${this.today === 1 ? "one person" : `${this.today} people`} signed in today` : this.seen === 0 ? unused(this.use) : useLine(this.seen === undefined ? undefined : { ...this.use!, signedIn: this.seen }), a.lastBackup && !a.owner && !a.copyOf ? `backed up ${ago(a.lastBackup.at)}` : "", a.url ? "" : "no web address"].filter(Boolean).join(", ");
    return facts ? `${facts[0]!.toUpperCase()}${facts.slice(1)}.` : "Nothing here needs you.";
  });
  acting = $derived(!!this.working || this.badge === "upd");
  dot = $derived<"" | "warn" | "bad">(!this.app ? "" : this.app.cutOff || (isDown(this.app) && !this.working) ? "bad" : appState(this.app).tone === "ok" || this.paused ? "" : "warn");

  // Who may open it, in a few words.
  who = $derived.by(() => {
    const a = this.app;
    if (!a) return "";
    if (this.block) return "Only the apps that use it";
    if (a.owner) return this.mine ? "Only you" : `Only ${this.names[a.owner] ?? a.owner}`;
    if (a.open) return "Anyone with the address";
    if (a.firstSignIn.pending) return "Only the cell's admins, until its setup is done";
    return a.groups.length ? andList(groupNames(a.groups)) : "Everyone who works here";
  });
}
