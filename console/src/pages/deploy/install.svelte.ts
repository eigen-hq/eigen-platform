// One install as its page holds it (E-186, E-410): read every few seconds
// while it moves, what waits for the person, and every step they can take.
// Credentials go one way: the page sends them and keeps nothing (E-103).
import { untrack } from "svelte";
import { api, ApiError, must, type Api } from "../../lib/api/client";
import type { components } from "../../lib/api/schema";
import type { Change } from "../../lib/change";
import { addNote, again, ended, freeName, made, missing, ownUpdate, updating, phases, startable, takesCredentials, type AppService, type Deploy, type PhaseKey } from "../../lib/deploy";
import type { Entry } from "../../lib/files";
import { imageKey, logoKeys, mark } from "../../lib/logos";
import { newest, STALE } from "../../lib/newest";
import { itemPath } from "../../lib/route";
import { visit } from "../../lib/visit";
import { failureAsk, type Task } from "../../lib/task";
import { span, titled } from "./words";

type S = components["schemas"];
// Agent first (E-355): a person's own deploy, freshly read, prepares by
// itself for the company under the proposed name; Install is their one look
// at what it prepared.
const PREPARES = new Set(["git", "upload", "image", "compose", "manifest", "catalog"]);

/** A name that is taken: which, by what, and one that is free. */
export type Taken = { name: string; free: string; href: string; by: "app" | "install" };

export class Install {
  name: string;
  me = $state("");
  go: (href: string) => void;

  d = $state<Deploy | null>(null);
  failed = $state<unknown>(null);
  busy = $state(false);
  error = $state<unknown>(null);
  taken = $state<Taken | null>(null);
  prepareProblem = $state<unknown>(null);
  adjusting = $state(false);
  /** The install that ran this one again: from then on only that one goes on. */
  next = $state<Deploy | null>(null);
  approving = $state<Change | null>(null);
  packer = $state<Task | null>(null);
  tree = $state<{ key: string; files: Entry[]; truncated: boolean } | null>(null);
  treeFailed = $state<unknown>(null);
  treeTry = $state(0);
  users = $state<S["User"][]>([]);
  groups = $state<S["Group"][]>([]);

  /** Its short name, which is its address too. */
  slug = $derived(this.d ? (this.d.start?.name ?? this.d.proposedName ?? this.d.name) : "");
  title = $derived(titled(this.slug));
  /** Stopped at packages known as malicious (E-463): nothing starts. */
  bad = $derived(this.d && !ended(this.d) ? (this.d.malware?.open ?? 0) : 0);
  prepares = $derived(!!this.d && startable(this.d) && !this.bad && !this.prepareProblem && !this.taken && this.d.requester.name === this.me && PREPARES.has(this.d.input.kind) && Date.now() - Date.parse(this.d.createdAt) < 15 * 60_000);
  live = $derived(!this.d || !ended(this.d));
  steps = $derived(this.d ? phases(this.d) : []);
  broke = $derived(this.steps.find((p) => p.state === "failed"));
  /** An update of an app that keeps the company's changes (E-497). */
  update = $derived(!!this.d && updating(this.d));
  own = $derived(!!this.d && ownUpdate(this.d));
  asks = $derived(!!this.d && this.d.stage === "WaitingForYou" && !this.bad && !!this.d.asks?.length);
  question = $derived(!!this.d && this.d.stage === "WaitingForYou" && !this.bad && !!this.d.task && !!this.d.question && !missing(this.d).length && !this.d.asks?.length);
  creds = $derived(!!this.d && takesCredentials(this.d) && !this.bad && (missing(this.d).length > 0 || this.d.stage === "WaitingForYou"));
  approval = $derived(!!this.d && this.d.stage === "WaitingForApproval" && !!this.d.change && !this.adjusting);
  working = $derived(!!this.d && !this.bad && (this.prepares || ["Queued", "Reading", "Build", "Start", "Try", "Check"].includes(this.d.stage) || (this.d.stage === "Understood" && !!this.d.start)));
  waits = $derived(!!this.d && !this.prepares && (!!this.bad || startable(this.d) || this.d.stage === "WaitingForYou" || this.d.stage === "WaitingForApproval"));
  logo = $derived(this.d ? mark([...logoKeys({ name: this.slug }), this.d.input.kind === "image" && this.d.input.url ? imageKey(this.d.input.url) : "", this.d.input.catalog ?? ""].filter(Boolean)) : undefined);
  /** The files the platform read, from the top of the source. */
  used = $derived(new Map((this.d?.detected?.scan?.files ?? []).map((f) => [[this.d?.input.path, f.path].filter(Boolean).join("/"), f.kind] as const)));
  /** How a left-out service comes back (E-414): before the install the packer prepares it again with a note, after it the deploy runs again with one. */
  adds = $derived.by(() => {
    const d = this.d;
    if (!d?.start || d.cancelled || this.next) return "";
    if (d.stage === "WaitingForApproval" && !d.start.follows && !d.start.appUID) return "adjust";
    const kind = again(d);
    return kind === "read" || kind === "text" ? "again" : "";
  });

  constructor(name: string, me: string, go: (href: string) => void) {
    this.name = name;
    this.me = me;
    this.go = go;

    // Quickly while it moves; slowly once it ended (an approval or a run
    // again still shows up).
    // The first read answers from memory, once per install (one is made per address).
    const reload = visit((from) => this.load(from));
    $effect(() => {
      untrack(reload.run);
      return reload.stop;
    });
    $effect(() => {
      const t = setInterval(reload.run, this.live ? 3000 : 15000);
      return () => clearInterval(t);
    });

    // An install runs again once; what ran it again takes its place.
    const over = $derived(!!this.d?.start && ended(this.d));
    $effect(() => {
      if (!over) return;
      return this.once(api.GET("/v0/deploys"), (all) => (this.next = all.find((x) => x.start?.follows === this.name) ?? null), (e) => console.error("whether it ran again did not load", e));
    });

    let preparing = false;
    $effect(() => {
      if (!this.d || !this.prepares || preparing) return;
      preparing = true;
      const body = { name: this.d.proposedName || this.d.name, mode: "company" as const };
      api
        .POST("/v0/deploys/{name}/start", { ...this.path(), body })
        .then((r) => {
          must(r);
          return this.load();
        })
        .catch((e: unknown) => this.named(e, body.name) || (this.prepareProblem = e));
    });

    // The source's tree, once per deploy: the picture counts it, the files
    // sheet shows it.
    const key = $derived(this.d?.source ? `${this.d.name}@${this.d.source}` : "");
    $effect(() => {
      void this.treeTry;
      const k = key;
      if (!k || this.tree?.key === k) return;
      return this.once(api.GET("/v0/deploys/{name}/tree", this.path()), (t) => ((this.tree = { key: k, files: t.files, truncated: !!t.truncated }), (this.treeFailed = null)), (e) => (this.treeFailed = e));
    });

    // The packer's task, for a failure's cause and options.
    const packer = $derived(this.d?.stage === "Failed" && this.d.task ? this.d.task : "");
    $effect(() => {
      if (packer) return this.once(api.GET("/v0/tasks/{name}", { params: { path: { name: packer } } }), (t) => (this.packer = t));
    });

    // What the app gets, as the approval says it (E-222): read from the
    // change the install approves.
    const change = $derived(this.d?.stage === "WaitingForApproval" && this.d.change ? this.d.change : "");
    $effect(() => {
      this.approving = null;
      if (change) return this.once(api.GET("/v0/changes/{name}", { params: { path: { name: change } } }), (c) => (this.approving = c));
    });

    // The faces in the picture; without them it says Everyone in words.
    api.GET("/v0/users").then((r) => (this.users = r.data ?? []), (e: unknown) => console.error("the people for the picture did not load", e));
    api.GET("/v0/groups").then((r) => (this.groups = r.data ?? []), (e: unknown) => console.error("the groups for the setup did not load", e));
  }

  path() {
    return { params: { path: { name: this.name } } };
  }

  // Reads one thing for as long as the effect that asked lives.
  once<T>(call: Promise<{ data?: T; error?: unknown; response: Response }>, take: (x: T) => void, fail: (e: unknown) => void = (e) => (this.error = e)) {
    let gone = false;
    call.then((r) => !gone && take(must(r))).catch((e: unknown) => !gone && fail(e));
    return () => {
      gone = true;
    };
  }

  guard = newest();
  async load(from: Api = api) {
    try {
      const answer = await this.guard(from.GET("/v0/deploys/{name}", this.path()));
      if (answer === STALE) return;
      this.d = must(answer);
      this.failed = null;
    } catch (e) {
      this.failed = e;
    }
  }

  /** A name another app or install has is no failure: the name field says so and offers a free one. */
  named(e: unknown, name: string): boolean {
    if (!(e instanceof ApiError) || e.problem.code !== "name-taken") return false;
    const at = /^\/v0\/(apps|deploys)\/(.+)$/.exec(e.problem.evidence ?? "");
    const href = at ? itemPath(`/${at[1]}`, decodeURIComponent(at[2]!)) : "/apps";
    const by = at?.[1] === "deploys" ? "install" : "app";
    this.taken = { name, free: freeName(name, [name]), href, by };
    // The first guess may be taken too: what is there says which is free.
    Promise.all([api.GET("/v0/apps").then(must), api.GET("/v0/deploys").then(must)]).then(
      ([apps, deploys]) => this.taken?.name === name && (this.taken = { name, href, by, free: freeName(name, [name, ...apps.map((a) => a.name), ...deploys.filter((x) => !ended(x)).map((x) => x.start?.name ?? "")]) }),
      (x: unknown) => console.error("the names in use did not load; the first free guess stays", x),
    );
    return true;
  }

  // Runs a step, then reads the deploy again.
  async act(what: () => Promise<unknown>, name = ""): Promise<boolean> {
    this.busy = true;
    this.error = null;
    try {
      await what();
      this.taken = null;
      await this.load();
      return true;
    } catch (e) {
      if (!this.named(e, name)) this.error = e;
      return false;
    } finally {
      this.busy = false;
    }
  }

  start = (body: S["DeployStartRequest"]) => this.act(async () => must(await api.POST("/v0/deploys/{name}/start", { ...this.path(), body })), body.name);
  install = () => {
    const change = this.d?.change;
    if (!change) return;
    // The approval names the app's revision the change was made for: none
    // for an install, the running app's for an update.
    const at = { params: { path: { name: change } } };
    void this.act(async () => {
      const revision = must(await api.GET("/v0/changes/{name}", at)).revision ?? "";
      must(await api.POST("/v0/changes/{name}/approve", { ...at, body: { revision } }));
    });
  };
  adjust = (body: S["DeployStartRequest"]) =>
    this.act(async () => {
      const next = must(await api.POST("/v0/deploys/{name}/adjust", { ...this.path(), body }));
      // The same deploy: nothing changed, it stays ready to install.
      if (next.name === this.d?.name) this.adjusting = false;
      else this.go(itemPath("/deploys", next.name));
    }, body.name);
  enter = (values: Record<string, string>) => this.act(async () => must(await api.PUT("/v0/deploys/{name}/credentials", { ...this.path(), body: { values } })));
  allow = (allow: string[], refuse: string[]) => this.act(async () => must(await api.POST("/v0/deploys/{name}/allow", { ...this.path(), body: { allow, refuse } })));
  manifest = (manifestYaml: string) => this.act(async () => must(await api.PUT("/v0/deploys/{name}/manifest", { ...this.path(), body: { manifestYaml, reason: "manifest written in the console" } })));
  replace = () => this.act(async () => must(await api.POST("/v0/deploys/{name}/malware/replace", this.path())));
  accept = (body: S["MalwareAccept"]) => this.act(async () => must(await api.POST("/v0/deploys/{name}/malware/accept", { ...this.path(), body })));
  cancel = () => this.act(async () => must(await api.POST("/v0/deploys/{name}/cancel", this.path())));

  /** Runs it again: read anew (with a note for the packer, E-411), with a new version of the file, or new files. */
  again = (body: S["DeployAgainRequest"] = {}) => this.act(async () => this.go(itemPath("/deploys", must(await api.POST("/v0/deploys/{name}/again", { ...this.path(), body })).name)));
  upload = (file: File, folder: string) =>
    this.act(async () =>
      this.go(itemPath("/deploys", must(await api.POST("/v0/deploys/upload", { params: { query: { file: file.name, again: this.name, path: folder } }, body: "", bodySerializer: () => file, headers: { "Content-Type": "application/octet-stream" } })).name)),
    );
  addService = (s: AppService, helpers: AppService[]) => {
    const st = this.d?.start;
    if (!st) return;
    const note = addNote(s, helpers);
    if (this.adds === "again") return void this.again({ note });
    void this.act(async () => {
      const next = must(await api.POST("/v0/deploys/{name}/adjust", { ...this.path(), body: { name: st.name, mode: st.mode, ...(st.port ? { port: st.port } : {}), note } }));
      this.go(itemPath("/deploys", next.name));
    });
  };
  /** The sandbox of own apps cannot run it (E-490): its image runs as it is for the company, once an admin installs it there. */
  toCompany = () => {
    const app = this.d?.start?.name;
    if (app) void this.act(async () => this.go(itemPath("/deploys", made(must(await api.POST("/v0/deploys", { body: { kind: "app", app } }))).name)));
  };
  /** Ops looks into a failure as a task of its own. What the app or its source said goes along as data. */
  askOps = () => {
    const d = this.d;
    if (!d) return;
    const input = failureAsk([`Deploy ${d.name} failed.`], d.summary, "Find out why and what I can do.");
    void this.act(async () => this.go(itemPath("/agents", must(await api.POST("/v0/tasks", { body: { kind: "ask", input } })).name)));
  };

  /** How long a phase ran, from its first entry to the next phase's. */
  lasted = (k: PhaseKey): string => {
    const d = this.d;
    const p = this.steps.find((x) => x.key === k);
    const first = p?.entries[0]?.at;
    if (!first || !d || k === "run") return "";
    const end = p.entries.at(-1)!.at;
    const after = d.history.find((h) => Date.parse(h.at) > Date.parse(end) && !p.entries.includes(h))?.at;
    return span((after ? Date.parse(after) : p.state === "live" || p.state === "you" ? Date.now() : Date.parse(end)) - Date.parse(first));
  };
}
