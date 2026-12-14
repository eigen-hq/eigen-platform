<script lang="ts">
  // One app (E-552): how it stands in one sentence, what it is, who uses it,
  // its address and version with what one does with it (open, restart,
  // update, ask), then a section per part of it. Each part opens one click
  // deeper, where the older views do the detailed work as they are. Every
  // change of the app is a change request, so it is approved, backed up
  // and recorded like any other.
  import { untrack } from "svelte";
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { misfits, standing } from "../../lib/adapted";
  import { outage, pausedLine, pauseMeans, perDay, purposeName, took, useLine, workOn } from "../../lib/apps";
  import { incomplete } from "../../lib/backup";
  import { basis } from "../../lib/capabilities";
  import { deciders, ended, headline, obj, open as isOpen, safety, shortDigest, withChange, type Change } from "../../lib/change";
  import { cores, mb, status, type Container, type Pod } from "../../lib/container";
  import { again, andList, given, madeBy, made, type Deploy } from "../../lib/deploy";
  import { appState, isDown, isUp, waitsForCert } from "../../lib/home";
  import { follow } from "../../lib/live";
  import { logoKeys, mark } from "../../lib/logos";
  import { clean } from "../../lib/malware";
  import { coalesce } from "../../lib/newest";
  import { reachLabel, reachLine, reaches, type Reach } from "../../lib/phase";
  import { itemPath } from "../../lib/route";
  import { cutFor, type Alert } from "../../lib/sensor";
  import { task } from "../../lib/task";
  import { plural, quantity } from "../../lib/text";
  import { ago, localTimes } from "../../lib/time";
  import { marksOf } from "../../lib/audit";
  import { roof, series, spanMs, type Span, type Usage } from "../../lib/usage";
  import Failure from "../../lib/ui/Failure.svelte";
  import EventList from "../../lib/ui/EventList.svelte";
  import ReachCharts from "../../lib/ui/ReachCharts.svelte";
  import Reserved from "../../lib/ui/Reserved.svelte";
  import Spans from "../../lib/ui/Spans.svelte";
  import UsageChart from "../../lib/ui/UsageChart.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Outages from "../../ds/viz/Outages.svelte";
  import Pulse from "../../ds/viz/Pulse.svelte";
  import CallPath from "../../ds/viz/CallPath.svelte";
  import AppActsFor from "../../views/AppActsFor.svelte";
  import AppAdapted from "../../views/AppAdapted.svelte";
  import AppChange from "../../views/AppChange.svelte";
  import AppClients from "../../views/AppClients.svelte";
  import AppDataCopy from "../../views/AppDataCopy.svelte";
  import AppDomain from "../../views/AppDomain.svelte";
  import AppKeys from "../../views/AppKeys.svelte";
  import AppKnowledge from "../../views/AppKnowledge.svelte";
  import AppMalware from "../../views/AppMalware.svelte";
  import AppModels from "../../views/AppModels.svelte";
  import AppPorts from "../../views/AppPorts.svelte";
  import AppPurpose from "../../views/AppPurpose.svelte";
  import AppReach from "../../views/AppReach.svelte";
  import AppScan from "../../views/AppScan.svelte";
  import AppWiring from "../../views/AppWiring.svelte";
  import ChartActions from "../../views/ChartActions.svelte";
  import ContainerPanel from "../../views/ContainerPanel.svelte";
  import DeployStart from "../../views/DeployStart.svelte";
  import FirstSignIn from "../../views/FirstSignIn.svelte";
  import MalwareLimits from "../../views/MalwareLimits.svelte";
  import PersonalDatabase from "../../views/PersonalDatabase.svelte";
  import Placement from "../../views/Placement.svelte";
  import SensorCut from "../../views/SensorCut.svelte";
  import { appBadge } from "../start";
  import type { PageProps } from "../page";

  type S = components["schemas"];
  type App = S["App"];
  type Backup = S["Backup"];

  let { name, admin, me, onnavigate }: PageProps & { name: string } = $props();
  const username = $derived(me.username);

  let app = $state<App | null>(null);
  let gone = $state(false);
  let backups = $state<Backup[] | null>(null);
  let changes = $state<Change[]>([]);
  let nodes = $state<S["Node"][]>([]);
  let catalog = $state<S["CatalogEntry"][]>([]);
  let pods = $state<Pod[] | null>(null);
  let events = $state<S["AppEvent"][]>([]);
  let deploys = $state<Deploy[]>([]);
  let tasks = $state<S["Task"][]>([]);
  let use = $state<S["MappedApp"]["use"]>();
  let sensed = $state<Alert>();
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);

  const absent = (e: unknown) => e instanceof ApiError && e.problem.code === "forbidden";
  const path = $derived({ params: { path: { name } } });
  async function load() {
    try {
      const got = await api.GET("/v0/apps/{name}", { params: { path: { name } } });
      if (got.response.status === 404) {
        gone = true;
        return;
      }
      const a = must(got);
      const [b, c] = await Promise.all([api.GET("/v0/apps/{name}/backups", { params: { path: { name } } }).then(must), api.GET("/v0/changes", { params: { query: { app: name } } }).then(must)]);
      // Each part only for who may read it (the routes in server.go): what
      // runs inside is for admins (E-63).
      const parts = [
        ["containers", admin, async () => (pods = must(await api.GET("/v0/apps/{name}/pods", { params: { path: { name } } })))],
        ["events", admin, async () => (events = must(await api.GET("/v0/apps/{name}/events", { params: { path: { name } } })).sort((x, y) => y.last.localeCompare(x.last)))],
        ["deploys", admin, async () => (deploys = must(await api.GET("/v0/deploys")))],
        ["agents", admin, async () => (tasks = must(await api.GET("/v0/tasks")))],
        ["what cut it off", admin && a.cutOff, async () => (sensed = cutFor(must(await api.GET("/v0/alerts", { params: { query: { app: name } } })).alerts).get(name))],
      ] as const;
      const r = await Promise.allSettled(parts.map(([, on, run]) => (on ? run() : Promise.resolve())));
      app = a;
      backups = b.sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      changes = c.sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      missed = r.flatMap((x, i) => (x.status === "rejected" && !absent(x.reason) ? [parts[i]![0]] : []));
      gone = false;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }

  // Live events reload at once (a burst counts once); the poll covers what
  // is not on the stream (pods), quickly while the app is not settled.
  const reload = coalesce(load);
  const settled = $derived(!!app && (((app.phase === "Ready" || app.phase === "NeedsAttention") && isUp(app)) || app.phase === "Paused"));
  $effect(() => {
    const t = setInterval(reload.run, settled ? 15000 : 5000);
    return () => clearInterval(t);
  });
  $effect(() => {
    reload.run();
    let soon: ReturnType<typeof setTimeout> | undefined;
    const stop = follow(
      (signal) => api.GET("/v0/events", { parseAs: "stream", signal }),
      () => {
        clearTimeout(soon);
        soon = setTimeout(reload.run, 300);
      },
      () => {},
      true,
    );
    return () => (clearTimeout(soon), reload.stop(), stop());
  });

  // What changes slowly, read once: the machines, the catalog's version,
  // and for admins how many use it, what it is wired to and its last week.
  let week = $state<{ use: number[]; down: number[] }>();
  let wired = $state<{ by: number; to: number }>();
  let missedOnce = $state<string[]>([]);
  $effect(() => {
    const parts: [string, boolean, () => Promise<unknown>][] = [
      ["machines", true, async () => (nodes = must(await api.GET("/v0/nodes")))],
      ["catalog", true, async () => (catalog = must(await api.GET("/v0/catalog")))],
      ["use", admin, async () => (use = must(await api.GET("/v0/capabilities")).apps.find((m) => m.app === name)?.use)],
      ["what it is wired to", admin, async () => {
        const w = must(await api.GET("/v0/wiring", { params: { query: { app: name, range: "7d" } } }));
        wired = { by: w.links.filter((l) => l.to === `app/${name}`).length, to: w.links.filter((l) => l.from === `app/${name}`).length };
      }],
      ["the last seven days", admin, async () => {
        const u = must(await api.GET("/v0/apps/{name}/usage", { params: { path: { name }, query: { range: "7d" } } }));
        week = { use: perDay(u), down: outage(u) };
      }],
    ];
    untrack(() =>
      Promise.allSettled(parts.map(([, on, run]) => (on ? run() : Promise.resolve()))).then((r) => (missedOnce = r.flatMap((x, i) => (x.status === "rejected" && !absent(x.reason) ? [parts[i]![0]] : [])))),
    );
  });

  // What all its containers used over a span, while that sheet is open.
  let span = $state<Span>("24h");
  let history = $state<{ end: number; usage?: Usage; failed?: unknown } | null>(null);
  let tries = $state(0);

  // What became of the last action, and the one request at a time.
  let note = $state<{ text: string; bad?: boolean; task?: string } | null>(null);
  let asking = $state(false);
  let confirming = $state("");
  const why = (e: unknown) => (e instanceof Error ? e.message : String(e));
  async function act(what: () => Promise<{ text: string; task?: string }>) {
    confirming = "";
    note = null;
    try {
      note = await what();
      await reload.run();
    } catch (e) {
      note = { text: why(e), bad: true };
    }
  }
  // A form that stays open on a refusal needs the failure and shows it itself.
  async function actOrThrow(what: () => Promise<{ text: string; task?: string }>) {
    let refused: unknown = null;
    await act(async () => {
      try {
        return await what();
      } catch (e) {
        refused = e;
        throw e;
      }
    });
    if (refused) {
      note = null;
      throw refused;
    }
  }
  // What the API says about the change: it waits for a yes, or it runs.
  function outcome(c: Change) {
    changes = withChange(changes, c);
    return { text: c.approval.required && !c.approval.decision ? "Sent for approval. It runs once someone approves it." : "Running now." };
  }
  // A form keeps its own failure (patch); a one-click change says it in the note (change).
  const patch = (p: Record<string, unknown>, reason: string) => actOrThrow(async () => outcome(must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: p, reason } }))));
  const change = (p: Record<string, unknown>, reason: string) => act(async () => outcome(must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: p, reason } }))));

  // A backup is not a change: it starts at once.
  const backupNow = () => act(async () => (must(await api.POST("/v0/apps/{name}/backups", path)), { text: "Backup started." }));
  const restore = (b: Backup) => act(async () => outcome(must(await api.POST("/v0/apps/{name}/restore", { ...path, body: { backup: b.name, reason: "restored from the console" } }))));
  // A copy is a new app next to this one, so it needs a yes like an install.
  const openCopy = (b: Backup) => act(async () => outcome(must(await api.POST("/v0/apps/{name}/copy", { ...path, body: { backup: b.name, reason: "copied from the console" } }))));
  const remove = (deleteData: boolean) =>
    act(async () => outcome(must(await api.DELETE("/v0/apps/{name}", { params: { path: { name }, query: { deleteData, reason: "removed from the console" } } }))));
  // A diagnosis is an agent task, not a change: it only reads.
  const diagnose = () =>
    act(async () => {
      const t = must(await api.POST("/v0/tasks", { body: { kind: "diagnose", app: name } }));
      return { text: "Ops is looking into it.", task: t.name };
    });
  // A restart starts new pods; settings and data stay.
  async function restart() {
    if (asking) return;
    asking = true;
    await act(async () => outcome(must(await api.POST("/v0/apps/{name}/restart", { ...path, body: { reason: "restarted from the console" } }))));
    asking = false;
  }
  // Setup done (E-420): the admin's click is the approval, as an install is.
  async function finishSetup() {
    const c = must(await api.POST("/v0/apps/{name}/first-sign-in/done", path));
    changes = withChange(changes, must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } })));
    note = { text: `Setup done. Everyone who may use ${title} can open it in a moment.` };
    await reload.run();
  }
  // Its content in Knowledge (E-479): the admin's click is the approval.
  const setKnowledge = (on: boolean) =>
    act(async () => {
      const reason = on ? "its content comes into Knowledge, from the console" : "its content stays out of Knowledge, from the console";
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { connector: { off: on ? null : true } }, reason } }));
      changes = withChange(changes, must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } })));
      return { text: on ? `${title}'s content comes into Knowledge in a few minutes.` : `${title}'s content leaves Knowledge in a few minutes.` };
    });
  // Its setup in a deploy's words (E-361), and where it runs (E-350).
  const setup = (s: S["DeploySetup"]) =>
    act(async () => {
      const done = outcome(must(await api.PUT("/v0/apps/{name}/setup", { ...path, body: { setup: s, reason: "changed its setup in the console" } })));
      peek = "";
      return done;
    });
  const setPlacement = (p: { site?: string; sensitive?: boolean }, reason: string) => patch({ placement: { site: p.site ?? null, sensitive: p.sensitive ?? null } }, reason);
  const takeBack = (n: number) => act(async () => outcome(must(await api.DELETE("/v0/apps/{name}/command-rules/{n}", { params: { path: { name, n } } }))));
  // A deploy that updates it from its source or makes a personal app the company's.
  async function toDeploy(send: () => Promise<Deploy>) {
    note = null;
    try {
      onnavigate(itemPath("/deploys", (await send()).name));
    } catch (e) {
      note = { text: why(e), bad: true };
    }
  }

  // Who can open it: groups ticked, and from where (E-528), each one change.
  let groups = $state<S["Group"][] | null>(null);
  let picked = $state<string[]>([]);
  let reachPick = $state<Reach | "">("");
  let accessFailed = $state<unknown>(null);
  async function openAccess() {
    peek = "access";
    accessFailed = null;
    picked = [...new Set(app?.groups ?? [])];
    reachPick = (app?.reach as Reach) ?? "";
    try {
      groups = must(await api.GET("/v0/groups"));
    } catch (e) {
      accessFailed = e;
    }
  }
  const tick = (g: string) => (picked = picked.includes(g) ? picked.filter((x) => x !== g) : [...picked, g]);
  async function saveAccess() {
    accessFailed = null;
    try {
      await actOrThrow(async () => outcome(must(await api.PUT("/v0/apps/{name}/access", { ...path, body: { groups: picked, reason: "access changed in the console" } }))));
      peek = "";
    } catch (e) {
      accessFailed = e;
    }
  }
  async function saveReach() {
    if (!reachPick) return;
    const r = reachPick;
    accessFailed = null;
    try {
      await actOrThrow(async () => outcome(must(await api.PUT("/v0/apps/{name}/reach", { ...path, body: { reach: r, reason: `${title}: ${reachLabel(r).toLowerCase()}, from the console` } }))));
      peek = "";
    } catch (e) {
      accessFailed = e;
    }
  }

  // A new version: typed, or the one the catalog offers; backed up first
  // and rolled back if the health check fails.
  let nextVersion = $state("");
  let updateFailed = $state<unknown>(null);
  function openUpdate() {
    nextVersion = offered && offered !== app?.version ? offered : (app?.version ?? "");
    updateFailed = null;
    peek = "update";
  }
  async function askUpdate() {
    const v = nextVersion.trim();
    if (asking || !v) return;
    asking = true;
    updateFailed = null;
    try {
      await patch({ version: v }, `version ${v} from the console`);
      peek = "";
    } catch (e) {
      updateFailed = e;
    }
    asking = false;
  }
  // The short word people use for what the app is for (E-562); empty takes it back to the jobs it does.
  let usedFor = $state("");
  let usedForFailed = $state<unknown>(null);
  function openUsedFor() {
    usedFor = app?.usedFor ?? "";
    usedForFailed = null;
    peek = "usedFor";
  }
  async function saveUsedFor() {
    if (asking) return;
    asking = true;
    usedForFailed = null;
    try {
      await patch({ usedFor: usedFor.trim() || null }, "what the app is for, named in the console");
      peek = "";
    } catch (e) {
      usedForFailed = e;
    }
    asking = false;
  }
  // Pause it while nobody needs it, start it again (E-569): the admin's
  // click is the approval, as for Knowledge.
  const setPaused = (on: boolean) =>
    act(async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { paused: on } } }));
      changes = withChange(changes, must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } })));
      return { text: on ? `${title} is backed up first, then it stops. Its data and settings stay.` : `${title} starts again. It is back in a minute or two.` };
    });
  const setAutoUpdate = (on: boolean) => change({ autoUpdate: on }, on ? "updates from the catalog turned on in the console" : "held at its version in the console: no more updates from the catalog");
  // A second copy of its data on another machine (E-244).
  const setCopy = (on: boolean) => change({ secondCopy: on }, on ? "second copy of the data turned on in the console" : "second copy of the data turned off in the console");

  // The address to hand out, copied in one click.
  let copied = $state("");
  async function copy(text: string) {
    try {
      await navigator.clipboard.writeText(text);
      copied = text;
      setTimeout(() => copied === text && (copied = ""), 1600);
    } catch (e) {
      note = { text: why(e), bad: true };
    }
  }

  // One container up close, with its live log; it keeps the last state of a pod that ended.
  let inspect = $state.raw<{ pod: Pod; c: Container } | null>(null);
  const inspected = $derived.by(() => {
    if (!inspect) return null;
    const p = pods?.find((x) => x.name === inspect!.pod.name);
    const c = p?.containers.find((x) => x.name === inspect!.c.name);
    return p && c ? { pod: p, c, gone: false } : { ...inspect, gone: true };
  });

  // The part opened one click deeper.
  type Peek = "" | "access" | "address" | "update" | "usedFor" | "keys" | "models" | "acts" | "wiring" | "reach" | "purpose" | "knowledge" | "placement" | "datacopy" | "database" | "setup" | "history" | "events" | "signin" | "backups" | "room" | "mail" | "calls";
  let peek = $state<Peek>("");
  let changing = $state(false);
  $effect(() => {
    if (peek !== "history" || !admin) return;
    const range = span;
    void tries;
    let off = false;
    async function read() {
      const end = Date.now();
      try {
        const usage = must(await api.GET("/v0/apps/{name}/usage", { params: { path: { name }, query: { range } } }));
        if (!off) history = { end, usage };
      } catch (e) {
        if (!off) history = { end, failed: e };
      }
    }
    read();
    const t = setInterval(read, 60000);
    return () => ((off = true), clearInterval(t));
  });

  // What the page says, from the app as the API has it.
  const title = $derived(app?.title || name);
  const purpose = $derived(purposeName(app?.purpose?.capabilities, app?.usedFor));
  const host = $derived(app?.url?.replace(/^https?:\/\//, "").replace(/\/$/, "") ?? "");
  const runs = $derived(app ? app.runningVersion || app.version : "");
  const offered = $derived(app && !app.adapted ? (catalog.find((e) => e.name === app!.name)?.version ?? "") : "");
  const source = $derived(app ? madeBy(deploys, app.uid) : undefined);
  const machines = $derived(nodes.filter((n) => n.apps.includes(name)).map((n) => n.name).sort());
  const spec = $derived(obj(app?.spec));
  const needs = $derived(obj(spec.needs));
  const block = $derived(!obj(spec.source).image && !obj(spec.source).helm);
  const mine = $derived(!!app?.owner && app.owner === username);
  const online = $derived((needs.internet as boolean | undefined) ?? !app?.owner);
  const onlineAsked = $derived(changes.find((c) => isOpen(c) && c.action === "update" && "internet" in obj(obj(c.patch).needs)));
  const setOnline = (on: boolean) => setup({ internet: { use: on } });
  const wantsCalls = $derived(needs.sfu !== undefined);
  // Why a need waits, as the operator says it ("mail: ...").
  const waitFor = (need: string) => app?.conditions.find((c) => c.status === "False" && c.message?.startsWith(`${need}`))?.message?.replace(/^[a-z ]+: /, "") ?? "";
  const trouble = $derived(app?.conditions.filter((c) => c.status === "False" && c.message) ?? []);
  const ready = $derived(app?.conditions.find((c) => c.type === "Ready"));
  const certWait = $derived(app && waitsForCert(app) ? localTimes((ready?.message ?? "").replace(/^certificate: /, "")) : "");
  const certCalm = $derived(ready?.reason === "CertificateLimit" || certWait === "being issued");
  const updating = $derived(changes.some((c) => isOpen(c) && c.action === "update"));
  const restarting = $derived(changes.some((c) => isOpen(c) && c.action === "restart"));
  const paused = $derived(app?.phase === "Paused");
  const pauseAsked = $derived(changes.some((c) => isOpen(c) && c.action === "update" && "paused" in obj(c.patch)));
  // Only a company app that runs something pauses (E-569).
  const pausable = $derived(!!app && !app.owner && !app.copyOf && !block && !app.cutOff && app.phase !== "Removing");
  const autoUpdate = $derived(spec.autoUpdate === true);
  const autoAsked = $derived(changes.some((c) => isOpen(c) && c.action === "update" && typeof obj(c.patch).autoUpdate === "boolean"));
  const copyOn = $derived(spec.secondCopy === true);
  const copyAsked = $derived(changes.some((c) => isOpen(c) && c.action === "update" && typeof obj(c.patch).secondCopy === "boolean"));
  const placementAsked = $derived(changes.some((c) => isOpen(c) && c.action === "update" && "placement" in obj(c.patch)));
  const imageApp = $derived(!!obj(obj(spec.source).image).repository);
  const pinned = $derived(app && runs === app.version ? app.digest : undefined);
  const waiting = $derived(changes.filter((c) => c.phase === "WaitingForApproval" && c.mayDecide));
  const theirs = $derived(changes.filter((c) => c.phase === "WaitingForApproval" && !c.mayDecide));
  const cut = $derived(changes.find((c) => c.action === "isolate"));
  const returning = $derived(changes.some((c) => c.action === "reconnect" && isOpen(c)));
  const working = $derived(workOn(tasks, name));
  const badge = $derived(app ? appBadge(app, tasks) : "");
  const doneAt = (b: Backup) => b.completedAt ?? b.createdAt;
  const lastOk = $derived(backups?.filter((b) => b.phase === "Completed").reduce<Backup | undefined>((n, b) => (!n || doneAt(b) > doneAt(n) ? b : n), undefined));
  const count = $derived(pods?.reduce((n, p) => n + p.containers.length, 0) ?? 0);
  const removals = $derived(
    app?.owner || app?.copyOf ? ([["purge", "Remove it and its data", true]] as const) : ([["remove", "Remove, keep the data", false], ["purge", "Remove and delete the data", true]] as const),
  );
  // What is wrong, shown at all only when it is no calm wait for a certificate.
  const shown = $derived(app && !app.cutOff && !certCalm ? trouble : []);
  const wrongTitle = (c: { reason?: string }) => (c.reason && c.reason !== "OwnApp" ? c.reason.replace(/([a-z])([A-Z])/g, "$1 $2") : "What is wrong");
  // What a person's own app looked for on the internet and may not reach
  // (E-491): its owner decides, at the top.
  let wish = $state<{ hosts: string[]; line: string } | null>(null);
  let later = $state("");
  $effect(() => {
    if (!app || !app.owner || online || app.copyOf || app.cutOff || app.phase === "Removing" || !(mine || admin)) {
      wish = null;
      return;
    }
    void app.phase;
    api
      .GET("/v0/apps/{name}/wishes", { params: { path: { name } } })
      .then(must)
      .then(
        (w) => (wish = w[0] ?? null),
        (e: unknown) => {
          const what = "what it looked for on the internet";
          if (!absent(e) && !missedOnce.includes(what)) missedOnce = [...missedOnce, what];
        },
      );
  });
  const wishing = $derived(!!wish && mine && wish.hosts[0] !== later && !onlineAsked);

  // As AppActsFor decides whether it has anything to show.
  const authMode = $derived(obj(obj(spec.access).auth).mode);
  const links = $derived(app ? app.platformApi.length + app.appTools.length + app.usedBy.length : 0);
  const actsFor = $derived(!!app && ((!!spec.mcp && authMode === "oidc") || links > 0 || !!obj(spec.access).platformEvents || (admin && authMode === "oidc" && !spec.copyOf)));
  const missing = $derived(app?.credentials.filter((c) => !c.set && !c.optional) ?? []);
  const downWeek = $derived(week ? week.down.reduce((n, x) => n + x, 0) : 0);

  // The one sentence, and the line under it.
  const sentence = $derived.by(() => {
    if (!app) return "";
    if (app.cutOff) return `${title} is cut off from the network.`;
    if (isDown(app)) return working ? `${title} does not start.` : `${title} is down.`;
    if (certWait) return `${title} waits for its certificate.`;
    if (app.phase === "Installing" || app.phase === "") return `${title} is on the way.`;
    if (app.phase === "Ready" && !isUp(app)) return `${title} does not answer.`;
    if (app.phase === "NeedsAttention") return `${title} needs a look.`;
    if (app.phase === "Ready") return `${title} is running.`;
    return `${title} is ${appState(app).label.toLowerCase()}.`;
  });
  const sub = $derived.by(() => {
    if (!app) return "";
    if (working) return task(working, title);
    if (app.cutOff) return "Nobody opens it, and it reaches nothing outside. Its data is untouched.";
    if (paused) return pausedLine(app.paused);
    if (certWait) return certWait === "being issued" ? "Its address opens once the certificate is there, usually within a minute." : `${ready?.reason === "CertificateLimit" ? "Only time helps here" : "What holds it up"}: ${certWait}.`;
    if (isDown(app) || (app.phase === "Ready" && !isUp(app))) return trouble[0]?.message ? `${trouble[0].message[0]?.toUpperCase()}${trouble[0].message.slice(1)}.` : "It does not pass its health check.";
    const used = useLine(use);
    return [used, app.lastBackup ? `backed up ${ago(app.lastBackup.at)}` : "", app.url ? "" : "no web address"].filter(Boolean).join(", ").replace(/^./, (x) => x.toUpperCase()) + ".";
  });
  const dot = $derived(!app ? "" : app.cutOff || (isDown(app) && !working) ? "bad" : appState(app).tone === "ok" || paused ? "" : "warn");
  // It only raises the area's mark: Your apps sets it from every app.
  $effect(() => {
    if (dot === "bad" || waiting.length) dots.set("/apps", "bad");
    else if (working && !dots.get("/apps")) dots.set("/apps", "warn");
  });

  // Who may open it, in a few words.
  const who = $derived(
    !app ? "" : app.owner ? `Only ${app.owner}` : app.open ? "Anyone with the address" : app.firstSignIn.pending ? "Only the cell's admins, until its setup is done" : app.groups.length ? andList([...new Set(app.groups)]) : "Everyone with an account",
  );
  const asks = $derived.by(() => {
    if (!app) return "";
    if (app.cutOff) return `What could ${title} have read before it was cut off?`;
    if (certWait && !certCalm) return `Why does ${title} get no certificate?`;
    if (!certCalm && (trouble.length || !isUp(app))) return `Why does ${title} fail?`;
    if (app.adapted && misfits(app.adapted.state)) return `Do our changes to ${title} still fit the new version?`;
    return `Is ${title} close to its limits?`;
  });

  // More room for its volumes and its Postgres database (E-383): one way,
  // since a rollback keeps the new size. Sizes in GiB; a size that is no
  // whole GiB stays as it is.
  const gib = (q: unknown) => {
    const m = /^(\d+(?:\.\d+)?)(Mi|Gi|Ti)$/.exec(String(q ?? ""));
    return m ? Number(m[1]) * { Mi: 1 / 1024, Gi: 1, Ti: 1024 }[m[2] as "Mi" | "Gi" | "Ti"] : 0;
  };
  const vols = $derived((Array.isArray(needs.volumes) ? (needs.volumes as unknown[]) : []).map(obj));
  // A database without a size ("0") has the operator's 1Gi.
  const db = $derived.by((): Record<string, unknown> => {
    const d = obj(needs.database);
    return { ...d, size: !d.size || d.size === "0" ? "1Gi" : d.size };
  });
  const growable = $derived(vols.some((v) => gib(v.size)) || (db.engine === "postgres" && gib(db.size) > 0));
  const growAsked = $derived(changes.some((c) => isOpen(c) && c.action === "update" && ("volumes" in obj(obj(c.patch).needs) || "database" in obj(obj(c.patch).needs))));
  let room = $state<Record<string, number>>({});
  let roomFailed = $state<unknown>(null);
  function editRoom() {
    roomFailed = null;
    room = Object.fromEntries([...vols.filter((v) => gib(v.size)).map((v) => [`v:${v.name}`, Math.ceil(gib(v.size))]), ...(db.engine === "postgres" && gib(db.size) ? [["db", Math.ceil(gib(db.size))]] : [])]);
    peek = "room";
  }
  const roomWas = (k: string) => gib(k === "db" ? db.size : vols.find((v) => `v:${v.name}` === k)?.size);
  const grows = $derived(Object.entries(room).filter(([k, n]) => n > roomWas(k)));
  async function saveRoom() {
    if (asking || !grows.length) return;
    asking = true;
    roomFailed = null;
    const r = room;
    const grown = (k: string, was: unknown) => ((r[k] ?? 0) > roomWas(k) ? `${r[k]}Gi` : was);
    const p: Record<string, unknown> = {};
    if (grows.some(([k]) => k.startsWith("v:"))) p.volumes = vols.map((v) => ({ ...v, size: grown(`v:${v.name}`, v.size) }));
    if (grows.some(([k]) => k === "db")) p.database = { size: grown("db", db.size) };
    const what = grows.map(([k, n]) => `${k === "db" ? "the database" : `volume ${k.slice(2)}`} to ${n} GB`).join(", ");
    try {
      await patch({ needs: p }, `More room: ${what}, from the console`);
      peek = "";
    } catch (e) {
      roomFailed = e;
    }
    asking = false;
  }

  // What its Git source brings by itself (E-363), and whether a new build
  // of a company app applies itself: its own choice, else the cell's (E-385).
  const gitSource = $derived(source?.input.kind === "git" && source.start && !app?.adapted ? source : undefined);
  const following = $derived(gitSource?.updates?.follow ?? "hold");
  let cellSource = $state<"apply" | "wait">("wait");
  $effect(() => {
    if (!gitSource || app?.owner) return;
    api
      .GET("/v0/update-settings")
      .then(must)
      .then(
        (r) => (cellSource = r.sourceUpdates),
        (e: unknown) => !absent(e) && (missedOnce = [...missedOnce, "the cell's update settings"]),
      );
  });
  const applies = $derived(gitSource?.updates?.apply ?? cellSource);
  async function setUpdates(follow: "hold" | "commits" | "releases", apply: "apply" | "wait" | undefined) {
    if (!gitSource) return;
    note = null;
    try {
      must(await api.PUT("/v0/deploys/{name}/updates", { params: { path: { name: gitSource.name } }, body: { follow, apply } }));
      await reload.run();
    } catch (e) {
      note = { text: why(e), bad: true };
    }
  }

  // Deciding on a waiting change right here, as the person may (mayDecide).
  let said = $state<Record<string, { word: string; error?: unknown }>>({});
  let deciding = $state("");
  async function decide(c: Change, yes: boolean) {
    deciding = c.name;
    try {
      if (yes) must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
      else must(await api.POST("/v0/changes/{name}/reject", { params: { path: { name: c.name } } }));
      said[c.name] = { word: yes ? "Approved" : "Declined" };
      await reload.run();
    } catch (e) {
      said[c.name] = { word: "", error: e };
    } finally {
      deciding = "";
    }
  }
  const markOf = $derived(app ? mark(logoKeys(app)) : undefined);
  const recent = $derived(changes.find((c) => c.phase !== "WaitingForApproval"));
  const close = () => (peek = "");
</script>

{#snippet sure(key: string, label: string, run: () => void, primary = false)}
  {#if confirming === key}
    <button class="b p" onclick={run}>Yes, {label.toLowerCase()}</button><button class="b" onclick={() => (confirming = "")}>Cancel</button>
  {:else}
    <button class="b" class:p={primary} onclick={() => (confirming = key)}>{label}</button>
  {/if}
{/snippet}
{#snippet segs<T extends string>(label: string, value: T, options: [T, string][], pick: (v: T) => void)}
  <span class="seg2 segs" role="group" aria-label={label}>{#each options as [v, t] (v)}<button type="button" class:on={value === v} aria-pressed={value === v} onclick={() => value !== v && pick(v)}>{t}</button>{/each}</span>
{/snippet}
{#snippet more(p: Peek, label = "Open")}<button class="lk" onclick={() => (peek = p)}>{label} ›</button>{/snippet}

{#if gone}
  <Head title="There is no app named {name}." sub="It may have just been removed." />
  <div class="dwrap dtop"><a class="lk" href="/apps">All your apps ›</a></div>
{:else if failed && !app}
  <Head title="I could not read {name}." />
  <div class="dwrap dtop"><Failure error={failed} doing="reading the app {name}" onretry={load} /></div>
{:else if !app}
  <Head title="Looking at {name} …" />
{:else}
  <Head title={sentence} {sub} acting={!!working} dot={dot === "bad" ? "bad" : dot === "warn" ? "warn" : ""} about={title} />
  {#if missed.length || missedOnce.length}<p class="missed">I could not read everything just now ({[...missed, ...missedOnce].join(", ")}). <button class="lk" onclick={reload.run}>Try again</button></p>{/if}

  {#if waiting.length || (admin && shown.length) || wishing}
    <Need>
      {#if wishing && wish}
        <Row icon="globe" title="{title} wants to reach {wish.hosts[0]}{wish.hosts.length > 1 ? ` and ${wish.hosts.length - 1} more` : ''} on the internet" note="The internet is closed for it. Allow it when you know why it needs it; you close it again under What it reaches outside.">
          {#snippet trail()}
            <button class="b p" disabled={asking} onclick={() => setOnline(true)}>Allow the internet</button>
            <button class="b" onclick={() => (later = wish?.hosts[0] ?? "")}>Not now</button>
          {/snippet}
        </Row>
        <Tech cells={[["Its log says", wish.line], ["It looked for", wish.hosts.join(", ")]]} />
      {/if}
      {#each waiting as c (c.name)}
        {@const s = said[c.name]}
        <Row icon="todo" title="{headline(c, title)}?" note={c.reason || safety(c)} href={s?.word ? `/changes/${encodeURIComponent(c.name)}` : undefined}>
          {#snippet trail()}
            {#if s?.word}<span class="okm"><Icon name="check" size={14} />{s.word}</span>
            {:else}
              <button class="b p" disabled={deciding === c.name} onclick={() => decide(c, true)}>Yes</button>
              <button class="b" disabled={deciding === c.name} onclick={() => decide(c, false)}>No</button>
              <a class="lk" href="/changes/{encodeURIComponent(c.name)}">Details</a>
            {/if}
          {/snippet}
        </Row>
        {#if s?.error}<Failure error={s.error} doing="deciding on {headline(c, title).toLowerCase()}" onretry={() => delete said[c.name]} />{/if}
      {/each}
      {#if admin}
        {#each shown as c (c.type)}
          <Row icon="warn" title={wrongTitle(c)} note={localTimes(c.message ?? "")}>
            {#snippet trail()}
              <button class="b" onclick={diagnose}>Let Ops diagnose it</button>
              {#if ask.can}<button class="b" onclick={() => ask.open(asks, title, true)}>Ask</button>{/if}
            {/snippet}
          </Row>
        {/each}
      {/if}
    </Need>
  {/if}

  {#if app.cutOff}
    <div class="dwrap dtop">
      <section class="dsec" class:need={admin}>
        {#if admin && sensed}<SensorCut alert={sensed} {title} {cut} {returning} backups={!!app.lastBackup} />
        {:else if admin}<AppMalware {app} {title} check={app.malware} {source} {cut} {returning} offered={offered && offered !== app.version ? offered : ""} onupdate={openUpdate} {onnavigate} onchange={reload.run} />
        {:else}<p class="plain">{cut?.approval.by === "policy:sensor" ? "The platform saw it do something no app does for its work" : cut?.approval.by === "policy:malware" ? "The platform found a malicious package in it" : "An admin decided to keep it apart"} and took it off the network. Its data is untouched; an admin decides when it comes back.</p>{/if}
      </section>
    </div>
  {/if}

  {#if app.firstSignIn.pending && (admin || mine) && app.url && !app.cutOff}
    <div class="dwrap dtop"><section class="dsec need"><FirstSignIn {app} {title} onsetup={finishSetup} /></section></div>
  {/if}

  <!-- What it is and what one does with it: the peek of the design, on top. -->
  <div class="dwrap dtop">
    <section class="dsec top">
      <div class="ap-h">
        <AppIcon {title} mark={markOf} state={badge} size={56} />
        <div class="ap-s">
          <span class="ap-n"><b>{purpose || title}</b>{purpose ? ` · ${title}` : ""} {runs}{host ? ` · ${host}` : ""}{app.owner ? ` · ${app.owner}'s own` : ""}</span>
          <span class="ap-z">
            {#if badge === "work"}<span class="cflag warn"><i></i><span>The agent is repairing it</span></span>
            {:else if badge === "new"}<span class="cflag warn"><i></i><span>The agent is setting it up</span></span>
            {:else}<span class="zs {appState(app).tone}"><i></i>{appState(app).label}</span>{/if}
            {#if useLine(use)}<span>{useLine(use)}</span>{/if}
            {#if week?.use.length}<Pulse days={week.use} label="{title}: requests on each of the last seven days" />{/if}
          </span>
        </div>
        <span class="ap-a">
          {#if admin && pausable && pauseAsked}<span class="okm">{paused ? "It starts in a moment" : "A pause is on its way"}</span>
          {:else if admin && pausable && !paused}{@render sure("pause", "Pause", () => setPaused(true))}{/if}
          {#if admin && !restarting && !asking && app.phase !== "Removing" && !paused}{@render sure("restart", "Restart", restart)}{/if}
          {#if admin && restarting}<span class="okm">A restart is on its way</span>{/if}
          {#if admin && offered && offered !== app.version && !updating && !paused}<button class="b" onclick={openUpdate}>Update to {offered}</button>{/if}
          {#if ask.can}<button class="b" onclick={() => ask.open(`About ${title}: `, title)}><Icon name="chat" size={14} />Ask</button>{/if}
          {#if admin && pausable && paused && !pauseAsked}<button class="b p" onclick={() => setPaused(false)}>Start</button>
          {:else if app.url && !app.cutOff && !paused}<a class="b p" href={app.url} target="_blank" rel="noopener noreferrer">Open<Icon name="go" size={12} /></a>{/if}
        </span>
      </div>
      {#if confirming === "pause"}<p class="small means">{pauseMeans(title, use?.memory)}</p>{/if}
      <div class="rows">
        <Row icon="team" title="Who can use it" note={who}>
          {#snippet trail()}{#if admin && !app!.owner}<button class="lk" onclick={openAccess}>Change ›</button>{/if}{/snippet}
        </Row>
        {#if app.url}
          <Row icon="globe" title="Address" note={host}>
            {#snippet trail()}<button class="lk" onclick={() => copy(app!.url!)}>{copied === app!.url ? "Copied" : "Copy"}</button>{@render more("address", "All addresses")}{/snippet}
          </Row>
        {/if}
        <Row icon="up" title="Version {runs}" note={updating ? "An update waits or runs" : app.runningVersion && app.runningVersion !== app.version ? `${app.version} asked for` : autoUpdate ? "Takes new versions by itself, at night" : offered && offered !== app.version ? `The catalog has ${offered}` : "Each update backs up first and rolls back if it fails"}>
          {#snippet trail()}{#if admin}<button class="lk" onclick={openUpdate}>Change ›</button>{/if}{/snippet}
        </Row>
        <Row icon="backup" title="Backup" note={lastOk ? `${ago(doneAt(lastOk))}, ${plural(backups?.length ?? 0, "backup")} kept` : app.lastBackup ? `${ago(app.lastBackup.at)}` : app.copyOf ? "A copy keeps no backups" : "Nothing backed up yet"}>
          {#snippet trail()}{@render more("backups", "Backups")}{/snippet}
        </Row>
        {#if !admin}{#each shown as c (c.type)}<Row icon="warn" title={wrongTitle(c)} note={localTimes(c.message ?? "")} />{/each}{/if}
        {#if theirs.length}<Row icon="todo" title={theirs.length === 1 ? `${headline(theirs[0]!, title)} waits for a decision` : `${theirs.length} changes wait for a decision`} note="For {deciders(theirs)}" href={theirs.length === 1 ? `/changes/${encodeURIComponent(theirs[0]!.name)}` : "/changes"} />{/if}
        {#if machines.length}<Row icon="server" title="Runs on" note={machines.join(", ")} href="/machines" />{/if}
        {#if app.copyOf}<Row icon="copy" title="Copy of {app.copyOf.app}" note="From backup {app.copyOf.backup}" href="/apps/{encodeURIComponent(app.copyOf.app)}" />{/if}
      </div>
      <Tech
        cells={[
          ["Name in the cell", app.name],
          ["Readiness", ready ? `${ready.status === "True" ? "Ready" : "Not ready"}${ready.reason ? `, ${ready.reason}` : ""}` : "Not checked yet"],
          ["Version", pinned ? `${runs}, image ${shortDigest(pinned)}` : imageApp ? `${runs}, by its tag` : runs],
          ["Phase", app.phase || "Starting"],
          ...(use?.memory !== undefined ? [["Memory now", mb(use.memory)] as [string, string]] : []),
          ...(app.data ? [["Room for data", quantity(app.data.size)] as [string, string]] : []),
        ]}
      />
    </section>
  </div>

  <div class="dgrid">
    {#if app.adapted}<section class="dsec wide old"><AppAdapted {app} {admin} me={username} {onnavigate} onchange={reload.run} /></section>{/if}

    <Section icon="team" title="Who uses it" statement={who} caption={app.reach && !app.owner ? `${reachLine(app.reach)}.` : app.owner ? `A personal app of ${app.owner}${app.expiresAt ? `; it goes away after ${new Date(app.expiresAt).toLocaleDateString()} unless opened` : ""}.` : ""}>
      {#snippet link()}{#if admin && !app!.owner}<button class="lk" onclick={openAccess}>Change ›</button>{/if}{/snippet}
      {#if use}<Row icon="user" title={useLine(use) || "How many use it is not known"} note={use.mayOpen !== undefined ? `${plural(use.mayOpen, "person", "people")} may open it` : use.unknown ?? ""} />{/if}
      {#if !app.firstSignIn.pending && (admin || mine) && app.url && !app.cutOff && ["", "cell", "password", "log", "file", "secret", "command"].includes(app.firstSignIn.way)}<Row icon="login" title="Signing in as its admin" note="How the first admin gets in, and the values for it">{#snippet trail()}{@render more("signin", "Show")}{/snippet}</Row>{/if}
      {#if app.downloads.length || app.clients.length}<Row icon="phone" title="On people's devices" note="Apps for phones and computers, and how they sign in">{#snippet trail()}{@render more("address")}{/snippet}</Row>{/if}
      {#if app.owner && admin}
        <Row icon="team" title="Make it a company app" note="Others can use it then, after an admin's OK">
          {#snippet trail()}<button class="b" onclick={() => toDeploy(async () => made(must(await api.POST("/v0/deploys", { body: { kind: "app", app: name } }))))}>Start</button>{/snippet}
        </Row>
      {/if}
      {#if app.open}<p class="small">It has no sign-in of the cell, so it cannot be limited to groups.</p>{/if}
    </Section>

    <Section icon="globe" title="Addresses" statement={host || (block ? "A database on its own" : "No web address")} caption={block ? "Apps reach it inside the cell; clients from outside connect under Databases." : `${app.hosts.length ? `${plural(app.hosts.length, "more name")}, ` : ""}${app.ports.length ? `${plural(app.ports.length, "port")}, ` : ""}each with its certificate.`}>
      {#snippet link()}{@render more("address")}{/snippet}
      {#each app.hosts as h (h.name)}
        <Row icon="globe" title={h.name} note={h.address}>{#snippet trail()}<button class="lk" onclick={() => copy(h.address)}>{copied === h.address ? "Copied" : "Copy"}</button>{/snippet}</Row>
      {/each}
      {#if app.domain}<Row icon="mail" title={app.domain.name} note="Its own domain: {app.domain.state}" />{/if}
    </Section>

    <Section icon="up" title="Version and updates" statement={updating ? "An update is on its way" : `Runs ${app.adapted?.on ? app.adapted.on.replace(/^v/, "") : runs}`} caption={app.adapted ? "With your changes to its source." : autoUpdate ? "Takes the catalog's new versions by itself, at night in the update window." : offered && !app.owner && !app.copyOf ? "Holds its version: updates from the catalog wait for you." : "An update backs up first and rolls back by itself if the health check fails."}>
      {#if admin && offered && !app.owner && !app.copyOf && !app.adapted}
        <Row icon="reset" title={autoUpdate ? "Updates by itself" : "Holds its version"} note={autoAsked ? "A change of its updates is on its way" : offered !== app.version ? `The catalog has ${offered}` : "The catalog has no newer version"}>
          {#snippet trail()}{#if !autoAsked}<button class="b" onclick={() => setAutoUpdate(!autoUpdate)}>{autoUpdate ? "Hold this version" : "Update by itself"}</button>{/if}{/snippet}
        </Row>
      {/if}
      {#if admin}<Row icon="up" title="Another version" note="Typed, or the one the catalog offers">{#snippet trail()}<button class="lk" onclick={openUpdate}>Choose ›</button>{/snippet}</Row>{/if}
      {#if admin && source && !app.adapted && again(source) === "read"}
        <Row icon="reset" title="Update from source" note="From {given(source)}">
          {#snippet trail()}<button class="b" onclick={() => toDeploy(async () => must(await api.POST("/v0/deploys/{name}/again", { params: { path: { name: source!.name } }, body: {} })))}>Update</button>{/snippet}
        </Row>
      {/if}
      {#if admin && gitSource}
        <Row icon="reset" title="Updates from its repository" note={following === "releases" ? "Takes each new release by itself" : following === "commits" ? `Takes each new commit of ${gitSource.input.ref || "the default branch"} by itself` : "Holds this version: Update from source takes what is new"}>
          {#snippet trail()}{@render segs("Updates from its repository", following, [["hold", "Hold this version"], ["releases", "Each new release"], ["commits", "Every new commit"]], (f) => setUpdates(f, gitSource!.updates?.apply))}{/snippet}
        </Row>
        {#if !app.owner && following !== "hold"}
          <Row icon="check" title="New builds" note={applies === "apply" ? "Backed up first and rolled back if unhealthy; anything more waits for an admin" : "Each waits for an admin's approval"}>
            {#snippet trail()}{@render segs("New builds", applies, [["wait", "Wait for an admin"], ["apply", "Apply by themselves"]], (a) => setUpdates(following, a))}{/snippet}
          </Row>
        {/if}
      {/if}
      {#if admin && !app.adapted && !app.copyOf && !block}<Row icon="wrench" title="Change what it can do" note="Run your own changed copy of its source">{#snippet trail()}<button class="lk" onclick={() => (changing = true)}>Start ›</button>{/snippet}</Row>{/if}
    </Section>

    <Section icon="backup" title="Backups" statement={lastOk ? `Backed up ${ago(doneAt(lastOk))}` : app.copyOf ? "A copy keeps no backups" : "Nothing backed up yet"} caption={paused ? "It is paused: the backup its pause took holds all of its data, and the next one comes once it starts." : app.restoreTest ? `The last restore test ${app.restoreTest.passed ? "came up healthy" : "failed"}, ${ago(app.restoreTest.at)}.` : backups?.length ? `${plural(backups.length, "backup")} kept.` : ""}>
      {#snippet link()}{#if admin && !app!.copyOf && !paused}<button class="lk" onclick={backupNow}>Back up now ›</button>{/if}{/snippet}
      {#each (backups ?? []).slice(0, 3) as b (b.name)}
        <Row icon="backup" title={ago(doneAt(b))} note={incomplete(b) ? "Without its keys" : b.phase === "Completed" ? "Complete" : b.phase === "Failed" ? (b.message?.split(" Details: ")[0] ?? "Failed") : b.phase === "Running" ? "Running" : "Queued"}>
          {#snippet trail()}{#if admin && b.phase === "Completed"}{@render sure(`restore:${b.name}`, "Bring back", () => restore(b))}{/if}{/snippet}
        </Row>
      {/each}
      {#if (backups?.length ?? 0) > 3}<button class="lk sm" onclick={() => (peek = "backups")}>All {backups?.length} backups ›</button>{/if}
    </Section>

    <Section icon="net" title="What it works with" statement={missing.length ? `${plural(missing.length, "key is", "keys are")} missing` : app.without.length ? `It runs without ${andList(app.without.map((w) => w.message.split(": ")[0]!.toLowerCase()))}` : "It has what it needs"} caption="Keys, mail, AI and the other apps it works with for people.">
      {#if app.credentials.length}<Row icon="key" title="Keys" note="{app.credentials.filter((c) => c.set).length} of {app.credentials.length} set">{#snippet trail()}{@render more("keys")}{/snippet}</Row>{/if}
      {#if wish && !mine && !onlineAsked}
        <Row icon="globe" title="Looked for {wish.hosts[0]}{wish.hosts.length > 1 ? ` and ${wish.hosts.length - 1} more` : ''} on the internet" note="The internet is closed for it. Its owner decides whether it may reach it." />
        <Tech cells={[["Its log says", wish.line], ["It looked for", wish.hosts.join(", ")]]} />
      {/if}
      {#if app.mail}<Row icon="mail" title={app.mail.sends ? `Sends mail as ${app.mail.address}` : "Sends no mail"} note={app.mail.relay ? `Through ${app.mail.relay}` : app.mail.sends ? "Through the cell's mail server" : app.owner ? "A personal app sends nothing as the company" : "A copy sends nothing"}>{#snippet trail()}{@render more("mail", "Login")}{/snippet}</Row>
      {:else if needs.mail === true}<Row icon="mail" title={app.without.some((w) => w.need === "mail") ? "Sends no mail" : "No mail login yet"} note={app.without.find((w) => w.need === "mail")?.message ?? (waitFor("mail") || `${title} starts once the cell's mail server gives it one`)} />{/if}
      {#if needs.mailboxes === true}<Row icon="mail" title="People's mail" note={app.mailboxes ? "Each person's own mailbox is there when they sign in" : waitFor("mailboxes") || "Connecting to the cell's mail server"}>{#snippet trail()}{#if app!.mailboxes}{@render more("mail", "Connection")}{/if}{/snippet}</Row>{/if}
      {#if needs.turn === true}<Row icon="phone" title="Calls between browsers" note={app.without.find((w) => w.need === "turn")?.message ?? (waitFor("turn") || "Relayed through the cell when people are on different networks")} />{/if}
      {#if wantsCalls}
        <Row icon="phone" title="Calls" note={app.sfu?.message || (app.sfu?.ready ? "The call server answers" : waitFor("call server") || "Setting up the call server")}>{#snippet trail()}{@render more("calls", "How calls get in")}{/snippet}</Row>
        {#each app.ports.filter((x) => x.name === "sfu-tcp" || x.name === "sfu-udp") as x (x.name)}
          {@const n = x.name === "sfu-udp" ? app.sfu?.udpPort : app.sfu?.tcpPort}
          <Row icon="net" title="Media over {x.name === 'sfu-udp' ? 'UDP' : 'TCP'}{n ? ` ${n}` : ''}" note={x.state === "Open" ? `Open at ${x.address ?? ""}:${n ?? ""}` : x.message || x.state} />
        {/each}
      {/if}
      {#if (Array.isArray(needs.models) && needs.models.length) || needs.speech === true}<Row icon="ai" title="AI" note="The models it calls, under names of its own">{#snippet trail()}{@render more("models")}{/snippet}</Row>{/if}
      {#if actsFor}<Row icon="robot" title="In people's names" note={links ? `${plural(links, "link")} to people's assistants and other apps` : "It can act as the person signed in to it"}>{#snippet trail()}{@render more("acts")}{/snippet}</Row>{/if}
      {#if wired && (wired.by || wired.to)}<Row icon="map" title="What uses it and what it uses" note="{wired.by} {wired.by === 1 ? 'thing uses' : 'things use'} it, it uses {wired.to}, over a week">{#snippet trail()}{@render more("wiring")}{/snippet}</Row>{/if}
      <Row icon="lan" title="What it reaches outside" note={online ? "The internet and what it was given" : "Only what it was given"}>{#snippet trail()}{@render more("reach")}{/snippet}</Row>
    </Section>

    {#if app.purpose || admin}
      <Section icon="know" title="What it is for" statement={purpose || "Nobody said yet"} caption={app.purpose ? basis(app.purpose) : ""}>
        {#if admin}{@const named = app.usedFor}<Row icon="tools" title="Its short name" note={named ? `People see it as "${app.usedFor}"` : "Not named: people see what its jobs say"}>{#snippet trail()}<button class="lk" onclick={openUsedFor}>{named ? "Change" : "Name it"} ›</button>{/snippet}</Row>{/if}
        {#if app.purpose}<Row icon="spark" title="Its jobs" note={plural(app.purpose.capabilities.length, "job")}>{#snippet trail()}{@render more("purpose")}{/snippet}</Row>{/if}
        {#if admin && !app.cutOff && app.knowledge}<Row icon="know" title="In Knowledge" note={app.knowledge.off ? "Its content stays out of Knowledge" : "What people write in it is found in Knowledge"}>{#snippet trail()}{@render more("knowledge")}{/snippet}</Row>{/if}
      </Section>
    {/if}

    <Section icon="shield" title="Safety" statement={app.malware ? clean(app.malware).text : "Not checked for malicious packages yet"} caption="Its packages are compared every night with a list of known malicious ones.">
      {#if !app.cutOff}<MalwareLimits check={app.malware} />{/if}
      {#if admin && needs.malwareScan === true}<AppScan app={name} />{/if}
      {#if week}
        <Outages days={week.down.map((s, i) => ({ bad: s > 0, title: `${i === 6 ? "Today" : i === 5 ? "Yesterday" : `${6 - i} days ago`}: ${s > 0 ? `${took(s)} without answers` : "answered"}` }))} label="The last seven days, today on the right: a hollow stroke is a day with an outage" />
        <p class="small">{downWeek ? `${took(downWeek)} without answers in seven days.` : "It answered all week."}</p>
      {/if}
    </Section>

    {#if app.data || nodes.length > 1 || mine || (admin && app.setup)}
      <Section icon="db" title="Data and machines" statement={app.data ? `${quantity(app.data.size)} of room for its data` : "No data of its own"} caption={app.data ? (copyOn ? "Each volume has a copy on two machines." : `One copy, on the machine ${title} runs on.`) : ""}>
        {#if admin && app.data && app.data.volumes > 0 && !app.owner}
          <Row icon="copy" title={copyOn ? "Second copy on" : "Second copy off"} note={copyAsked ? "A change of the second copy is on its way" : copyOn ? `Costs ${quantity(app.data.size)} more disk` : `Would cost ${quantity(app.data.size)} more disk; most apps do not need it`}>
            {#snippet trail()}{#if !copyAsked}{@render sure("copy", copyOn ? "Drop the second copy" : "Keep a second copy", () => setCopy(!copyOn))}{/if}{/snippet}
          </Row>
        {/if}
        {#if admin && app.data && growable}<Row icon="db" title="Room" note={growAsked ? "More room is on its way" : `${quantity(app.data.size)} for its data`}>{#snippet trail()}{#if !growAsked}<button class="lk" onclick={editRoom}>Give it more room ›</button>{/if}{/snippet}</Row>{/if}
        {#if nodes.length > 1}<Row icon="server" title="Where it runs" note={machines.join(", ") || "No machine yet"}>{#snippet trail()}{@render more("placement", "Change")}{/snippet}</Row>{/if}
        {#if admin && app.setup}<Row icon="sliders" title="Its setup" note="Database, cache, sign-in, storage, settings">{#snippet trail()}{@render more("setup", "Change its setup")}{/snippet}</Row>{/if}
        {#if mine}<Row icon="files" title="Data from another app" note="Copy data in from an app you may use">{#snippet trail()}{@render more("datacopy")}{/snippet}</Row>{/if}
        {#if mine && needs.database}<Row icon="db" title="Its database" note="Connect a client of your own">{#snippet trail()}{@render more("database")}{/snippet}</Row>{/if}
      </Section>
    {/if}

    {#if admin && pods}
      <Section icon="server" title="What runs inside" statement={count ? plural(count, "container") : "Nothing runs right now"} caption="Each container's live log, the events, and its use over time.">
        {#each pods as p (p.name)}
          {#each p.containers as c (c.name)}
            <Row icon="server" title={c.name} note="{status(c).word}{c.memoryUsed !== undefined ? `, ${mb(c.memoryUsed)}` : ''}{c.cpuUsed !== undefined ? `, ${cores(c.cpuUsed)} cores` : ''}">
              {#snippet trail()}<button class="lk" onclick={() => (inspect = { pod: p, c })}>Log ›</button>{/snippet}
            </Row>
          {/each}
        {/each}
        <Row icon="log" title="Use over time" note="Processor, memory and how people reach it">{#snippet trail()}{@render more("history")}{/snippet}</Row>
        <Row icon="bell" title="Events" note={events.length ? `the newest ${ago(events[0]!.last)}` : "Nothing happened lately"}>{#snippet trail()}{#if events.length}{@render more("events")}{/if}{/snippet}</Row>
      </Section>
    {/if}

    {#if app.commandRules.length}
      <Section icon="tools" title="Commands that run by themselves" statement={plural(app.commandRules.length, "rule")} caption="An admin let these run when approving one like it. Anything else Ops runs in it waits for you.">
        {#each app.commandRules as r, i (i)}
          <Row icon="tools" title={r.like} note="{r.user ? `as ${r.user}, ` : ''}{({ read: 'only reads', add: 'only adds', change: 'changes, backed up first', delete: 'deletes, backed up first' })[r.effect]}">
            {#snippet trail()}{#if admin}<button class="b" onclick={() => takeBack(i + 1)}>Take back</button>{/if}{/snippet}
          </Row>
        {/each}
      </Section>
    {/if}

    <AskBand title="Something about {title}?" sub="Ask me anything about it. I look and answer here, with what I checked." placeholder="Ask about {title} …" about={title} suggest={[`Who uses ${title}?`, asks, `What did you do with ${title} lately?`]} />

    {#if (admin || mine) && app.phase !== "Removing"}
      <Section icon="x" title="Remove it" statement="When nobody needs it any more" caption={mine ? "It is your own app: it goes at once." : "The removal is a change: it runs once someone approves it."}>
        {#each removals as [key, label, danger] (key)}
          <Row icon={danger ? "x" : "backup"} title={label} note={danger ? `${title} goes, and its data with it.` : `${title} goes; its data stays.`}>
            {#snippet trail()}{@render sure(key, "Remove", () => remove(danger))}{/snippet}
          </Row>
        {/each}
      </Section>
    {/if}

    {#if recent}<Last text="Last here: {headline(recent, title)}, {ended(recent).label.toLowerCase()}, {ago(recent.createdAt)}" label={title} />{/if}
  </div>

  <!-- One click deeper: the older views, as they are. -->
  {#if peek === "access"}
    <Sheet title="Who can use {title}" icon="team" onclose={close}>
      <p class="says">A new choice is a change: it applies once someone approves it.</p>
      {#if accessFailed}<Failure error={accessFailed} doing="changing who can use {title}" />{/if}
      {#if !app.open}
        <h3 class="sh">Groups</h3>
        {#if groups}
          {#each groups as g (g.name)}
            <label class="pick"><input type="checkbox" checked={picked.includes(g.name)} onchange={() => tick(g.name)} /><span>{g.name}</span><small>{plural(g.members.length, "member")}</small></label>
          {:else}<p class="small">There is no group yet.</p>{/each}
          <p class="small">{picked.length ? "Only members of the ticked groups." : "No group ticked: everyone with an account of the cell."}</p>
          <div class="acts"><button class="b p" disabled={asking} onclick={saveAccess}>Propose</button></div>
        {/if}
      {/if}
      {#if app.reach}
        <h3 class="sh">From where it opens</h3>
        {#each reaches as r (r.reach)}
          <label class="pick"><input type="radio" name="reach" checked={reachPick === r.reach} onchange={() => (reachPick = r.reach)} /><span>{r.label}<small>{r.hint}</small></span></label>
        {/each}
        <div class="acts"><button class="b p" disabled={asking || reachPick === app.reach} onclick={saveReach}>Propose</button></div>
      {/if}
    </Sheet>
  {:else if peek === "update"}
    <Sheet title="Update {title}" icon="up" onclose={close}>
      <p class="says">Runs {runs}. The update backs up first and rolls back by itself if the health check fails.</p>
      <form class="form" onsubmit={(e) => (e.preventDefault(), askUpdate())}>
        <label class="field">New version <input class="mono" bind:value={nextVersion} autocomplete="off" spellcheck="false" /></label>
        {#if offered && offered !== app.version && nextVersion.trim() !== offered}<button type="button" class="lk" onclick={() => (nextVersion = offered)}>Take {offered} from the catalog</button>{/if}
        {#if updating}<p class="small">An update of this app is already on its way.</p>{/if}
        {#if updateFailed}<Failure error={updateFailed} doing="asking for version {nextVersion} of {title}" />{/if}
        <p class="small">{imageApp ? "I read this version's image at its registry now, and the change runs exactly that image once someone approves it." : "The update is a change: it runs once someone approves it."}</p>
        <div class="acts"><button class="b p" type="submit" disabled={!nextVersion.trim() || nextVersion.trim() === app.version || updating || asking}>Ask for the update</button></div>
      </form>
    </Sheet>
  {:else if peek === "usedFor"}
    <Sheet title="What {title} is for" icon="know" onclose={close}>
      <p class="says">One or two words, the way people in your company say it, such as Passwords or Invoices. It stands above the product's name on the apps page.</p>
      <form class="form" onsubmit={(e) => (e.preventDefault(), saveUsedFor())}>
        <label class="field">Its short name <input bind:value={usedFor} maxlength="40" placeholder="Passwords" autocomplete="off" /></label>
        {#if usedForFailed}<Failure error={usedForFailed} doing="naming what {title} is for" />{/if}
        <div class="acts"><button class="b p" type="submit" disabled={asking || usedFor.trim() === (app.usedFor ?? "")}>{usedFor.trim() ? "Save" : "Take the name back"}</button></div>
      </form>
    </Sheet>
  {:else if peek === "address"}
    <Sheet title="Addresses of {title}" icon="globe" wide onclose={close}>
      {#if !block}<AppDomain {app} {admin} {changes} ask={patch} />{/if}
      <AppClients {app} />
      <AppPorts {app} {admin} {changes} {act} {outcome} bind:asking {host} {copy} {copied} {wantsCalls} bind:note />
    </Sheet>
  {:else if peek === "backups"}
    <Sheet title="Backups of {title}" icon="backup" onclose={close}>
      {#each backups ?? [] as b (b.name)}
        <Row icon="backup" title={ago(doneAt(b))} note={b.phase === "Failed" && b.message ? b.message.split(" Details: ")[0]! : b.reason || b.message || b.name}>
          {#snippet trail()}
            {#if admin && b.phase === "Completed"}
              {#if !incomplete(b)}{@render sure(`copy:${b.name}`, "Copy", () => openCopy(b))}{/if}
              {@render sure(`restore:${b.name}`, "Bring back", () => restore(b))}
            {:else}<span class="okm">{incomplete(b) ? "Without its keys" : b.phase}</span>{/if}
          {/snippet}
        </Row>
      {:else}<p class="small">{app.copyOf ? `A copy keeps no backups: it came from backup ${app.copyOf.backup} of ${app.copyOf.app}.` : `${title} has no backup yet.`}</p>{/each}
    </Sheet>
  {:else if peek === "mail"}
    <Sheet title="Mail of {title}" icon="mail" onclose={close}>
      {#if app.mail}
        <Row icon="mail" title={app.mail.sends ? `Sends as ${app.mail.address}` : "Sends no mail"} note={app.mail.relay ? `Relayed through ${app.mail.relay}, the mail server the cell sends through.` : "Delivered by the cell's mail server. It sends from this address only; replies to it are refused, since nobody reads them."}>
          {#snippet trail()}{#if app!.mail?.sends}<button class="lk" onclick={() => copy(app!.mail!.address)}>{copied === app!.mail!.address ? "Copied" : "Copy"}</button>{/if}{/snippet}
        </Row>
        <Tech cells={[["Server", "mail.cell-system.svc.cluster.local:2525, inside the cell"], ["User", app.mail.address], ["Password", `Secret cell-smtp in app-${app.name}`]]} />
      {/if}
      {#if app.mailboxes}
        <h3 class="sh">People's mail</h3>
        <p class="small">No mail password to make or paste. {title} opens only the mailbox of the person signed in, while their account is active and they have a mailbox on the cell.</p>
        <Tech cells={[["IMAP", `${app.mailboxes.host}:993, TLS`], ["SMTP", `${app.mailboxes.host}:465, TLS`], ["Sign-in", `OAUTHBEARER or XOAUTH2 with the person's token from ${title}'s own login`], ["Scope", "urn:ietf:params:oauth:scope:mail"]]} />
      {/if}
    </Sheet>
  {:else if peek === "calls"}
    {@const sfu = app.sfu}
    {@const callPorts = app.ports.filter((x) => x.name === "sfu-tcp" || x.name === "sfu-udp")}
    <Sheet title="Calls of {title}" icon="phone" wide onclose={close}>
      <p class="says">{title} has a call server of its own, which the cell runs, updates and repairs.</p>
      <CallPath
        label="How a call reaches {title}"
        callers={sfu?.reach === "Internet" ? "from anywhere" : sfu?.reach === "Router" ? "once the router forwards" : sfu?.reach === "Network" ? "in your network only" : sfu?.reach === "Cell" ? "none yet" : "browsers and phones"}
        through={{ text: sfu?.tcpPort ? `TCP ${sfu.tcpPort} · UDP ${sfu.udpPort}` : "media", ok: !!sfu?.ready && sfu.reach === "Internet" && callPorts.length === 2 && callPorts.every((x) => x.state === "Open") }}
        server={{ title: "Call server", note: `LiveKit${sfu?.image ? ` ${sfu.image.split("@")[0]?.split(":").pop()}` : ""} · ${sfu?.ready ? "answers" : "starting"}`, mark: mark(["livekit"]), ready: !!sfu?.ready }}
        app={{ title, mark: markOf }}
        to={sfu?.webhook ? "tokens · events" : "tokens"}
      />
      {#if sfu?.message}<p class="small">{sfu.message}</p>{/if}
      {#if sfu}<Row icon="net" title="Signaling" note="Browsers join here with a token {title} signs">{#snippet trail()}<button class="lk" onclick={() => copy(app!.sfu!.url)}>{copied === app!.sfu!.url ? "Copied" : "Copy"}</button>{/snippet}</Row>{/if}
      {#each callPorts as x (x.name)}
        {@const n = x.name === "sfu-udp" ? sfu?.udpPort : sfu?.tcpPort}
        <Row icon="net" title="Media over {x.name === 'sfu-udp' ? 'UDP' : 'TCP'}{n ? ` ${n}` : ''}" note={x.state === "Open" ? `${x.name === "sfu-udp" ? "Audio and video, the fast way" : "For networks that let no UDP through"}, at ${x.address ?? ""}:${n ?? ""}` : x.message || x.state} />
      {/each}
      {#if sfu}
        <Tech cells={[["API", `http://cell-sfu.app-${app.name}.svc.cluster.local:7880, inside the cell`], ["Key", `Secret cell-sfu in app-${app.name}, keys apiKey and apiSecret`], ["Events", sfu.webhook || "none: the manifest names no needs.sfu.webhookPath"], ...(sfu.image ? [["Image", sfu.image] as [string, string]] : [])]} />
      {/if}
    </Sheet>
  {:else if peek === "room"}
    <Sheet title="More room for {title}" icon="db" onclose={close}>
      <p class="says">A volume or the database only grows: no rollback makes it smaller again. {mine ? "It is your app: the new sizes apply at once." : "The new sizes are a change: they apply once someone approves it."}</p>
      <div class="form">
        {#each Object.keys(room) as k (k)}
          <label class="field">{k === "db" ? "Database" : `Volume ${k.slice(2)}`}, in GB <input class="mono" type="number" min={Math.ceil(roomWas(k))} max="10000" step="1" bind:value={room[k]} /><small>Has {roomWas(k)} GB now.</small></label>
        {/each}
        {#if grows.length}<p class="small">Takes {grows.reduce((n, [k, v]) => n + v - roomWas(k), 0)} GB more of the cell's disk{copyOn ? ", twice with the second copy" : ""}.</p>{/if}
        {#if roomFailed}<Failure error={roomFailed} doing="giving {title} more room" />{/if}
        <div class="acts"><button class="b p" disabled={!grows.length || asking} onclick={saveRoom}>{mine ? "Grow it now" : "Propose"}</button></div>
      </div>
    </Sheet>
  {:else if peek === "keys"}
    <Sheet title="Keys of {title}" icon="key" wide onclose={close}><AppKeys {app} may={admin && !app.copyOf && (!app.owner || mine)} onsaved={reload.run} /></Sheet>
  {:else if peek === "models"}
    <Sheet title="AI of {title}" icon="ai" wide onclose={close}><AppModels {app} {admin} me={username} {changes} {act} {outcome} bind:asking /></Sheet>
  {:else if peek === "acts"}
    <Sheet title="{title} in people's name" icon="robot" wide onclose={close}><AppActsFor {app} {admin} {changes} ask={patch} /></Sheet>
  {:else if peek === "wiring"}
    <Sheet title="What {title} works with" icon="map" wide onclose={close}><AppWiring app={name} {title} /></Sheet>
  {:else if peek === "reach"}
    <Sheet title="What {title} reaches outside" icon="lan" wide onclose={close}><AppReach {app} {admin} {nodes} {changes} {act} {outcome} bind:asking {mine} {online} {onlineAsked} {setOnline} bind:note /></Sheet>
  {:else if peek === "purpose" && app.purpose}
    <Sheet title="What {title} is for" icon="know" wide onclose={close}><AppPurpose app={name} {title} purpose={app.purpose} onsaved={admin ? reload.run : undefined} /></Sheet>
  {:else if peek === "knowledge"}
    <Sheet title="{title} in Knowledge" icon="know" wide onclose={close}><AppKnowledge {app} up={isUp(app)} {changes} task={note?.task} onswitch={setKnowledge} onrestart={restart} ondiagnose={diagnose} /></Sheet>
  {:else if peek === "placement"}
    <Sheet title="Where {title} runs" icon="server" wide onclose={close}><Placement {app} {nodes} {admin} asked={placementAsked} propose={setPlacement} /></Sheet>
  {:else if peek === "setup" && app.setup}
    <Sheet title="Setup of {title}" icon="sliders" wide onclose={close}><DeployStart d={{ found: app.setup, proposedName: app.name }} busy={false} app={{ personal: !!app.owner, onsave: setup }} /></Sheet>
  {:else if peek === "datacopy"}
    <Sheet title="Data into {title}" icon="files" wide onclose={close}><AppDataCopy {app} {changes} onchange={reload.run} load={reload.run} /></Sheet>
  {:else if peek === "database" && needs.database}
    <Sheet title="Database of {title}" icon="db" wide onclose={close}><PersonalDatabase app={name} {title} engine={obj(needs.database).engine as string | undefined} /></Sheet>
  {:else if peek === "signin"}
    <Sheet title="Signing in to {title}" icon="login" wide onclose={close}><FirstSignIn {app} {title} onsetup={finishSetup} /></Sheet>
  {:else if peek === "events"}
    <Sheet title="Events of {title}" icon="bell" wide onclose={close}><EventList events={events.slice(0, 30)} label="Events of {title}" /></Sheet>
  {:else if peek === "history"}
    <Sheet title="{title} over time" icon="log" wide onclose={close}>
      <div class="span"><Spans bind:value={span} /></div>
      {#if history?.usage}
        {@const cpu = series(history.usage, "cpu")}
        {@const memory = series(history.usage, "memory")}
        {@const marks = marksOf(history.usage.actions)}
        <UsageChart label="Processor, all containers" points={cpu} step={history.usage.step} end={history.end} span={spanMs(span)} max={roof(cpu)} format={(v) => `${cores(v)} cores`} {marks} />
        <UsageChart label="Memory, all containers" points={memory} step={history.usage.step} end={history.end} span={spanMs(span)} max={history.usage.memoryLimit ? Math.max(history.usage.memoryLimit, roof(memory) / 1.15) : roof(memory)} format={mb} {marks} />
        <Reserved usage={history.usage} memory={memory.at(-1)?.v} cpu={cpu.at(-1)?.v} />
        <ReachCharts usage={history.usage} end={history.end} span={spanMs(span)} {marks} />
        <ChartActions actions={history.usage.actions ?? []} target="app/{name}" />
      {:else if history?.failed}
        <Failure error={history.failed} doing="reading the use of {title}" onretry={() => tries++} />
      {:else}<p class="small">Reading …</p>{/if}
    </Sheet>
  {/if}

  {#if note}
    <p class="toast" class:bad={note.bad} role={note.bad ? "alert" : "status"}>
      <span>{note.text}{#if note.task} <a class="lk" href={itemPath("/agents", note.task)}>Follow Ops ›</a>{/if}</span>
      <button class="x" aria-label="Close" onclick={() => (note = null)}><Icon name="x" size={12} /></button>
    </p>
  {/if}
  {#if admin && inspected}<ContainerPanel app={name} pod={inspected.pod} container={inspected.c} gone={inspected.gone} {events} onclose={() => (inspect = null)} />{/if}
  {#if admin && changing}<AppChange {app} {onnavigate} onclose={() => (changing = false)} />{/if}
{/if}

<style>
  .missed {
    margin: var(--s3) var(--pad) 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
    white-space: nowrap;
  }
  .lk.sm {
    font-size: var(--t-sm);
    margin-top: 8px;
  }
  .plain {
    margin: 0;
  }
  .small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
    margin: 6px 0 0;
  }
  /* What a pause does, under the buttons while the person decides (E-569). */
  .means {
    text-align: right;
    margin: 8px 0 0;
  }
  @media (max-width: 720px) {
    .means {
      text-align: left;
    }
  }

  /* The app on top: what it is, how it stands, and what one does with it. */
  .ap-h {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: var(--s4);
    margin: 0 0 var(--s3);
  }
  .ap-s {
    display: grid;
    gap: 6px;
    min-width: 0;
  }
  .ap-n {
    font-size: var(--t-sm);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .ap-n b {
    color: var(--ink);
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .ap-z {
    display: flex;
    align-items: center;
    gap: 6px 12px;
    flex-wrap: wrap;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .ap-a {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
    justify-content: flex-end;
  }
  .ap-a .b {
    gap: 6px;
    text-decoration: none;
  }
  .zs {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    white-space: nowrap;
    color: var(--ink);
  }
  .zs i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ok);
    flex: none;
  }
  .zs.wait i {
    background: var(--warn);
  }
  .zs.bad i {
    background: var(--bad);
  }
  .zs.none i {
    background: var(--mute);
  }
  /* What became of the last action, wherever on the page it started. */
  .toast {
    position: fixed;
    z-index: 60;
    bottom: var(--s6);
    left: calc(var(--nav-w) + (100vw - var(--nav-w)) / 2);
    translate: -50% 0;
    max-width: min(560px, calc(100vw - 2 * var(--s4)));
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 0;
    padding: 10px 12px 10px 16px;
    border-radius: var(--r-md);
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    box-shadow: var(--shadow-sm);
    animation: rise 0.3s var(--ease) both;
  }
  .toast.bad {
    background: var(--bad);
    color: var(--white);
  }
  .toast .lk {
    color: inherit;
    text-decoration: underline;
  }
  .x {
    border: 0;
    background: none;
    color: inherit;
    cursor: pointer;
    display: grid;
    place-items: center;
    padding: 4px;
  }
  @media (max-width: 720px) {
    .toast {
      left: 50%;
    }
  }
  .rows {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    column-gap: var(--s6);
  }
  .rows :global(.prow) {
    border-top: 1px solid var(--hl);
  }
  .old {
    padding-top: var(--s2);
  }
  .segs {
    flex-wrap: wrap;
  }
  .segs button {
    border: 0;
    background: none;
    font: inherit;
    color: var(--mute);
    padding: 4px 10px;
    border-radius: var(--r-pill);
    cursor: pointer;
    white-space: nowrap;
  }
  .segs button.on {
    background: var(--surface);
    color: var(--ink);
    box-shadow: var(--shadow-sm);
  }

  /* In a sheet. */
  .says {
    margin: 0 0 var(--s3);
    color: var(--t2);
  }
  .sh {
    margin: var(--s4) 0 var(--s1);
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--mute);
  }
  .pick {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    gap: 10px;
    align-items: start;
    padding: 8px 0;
    border-top: 1px solid var(--hl);
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .pick small {
    display: block;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .acts {
    display: flex;
    gap: 6px;
    margin-top: var(--s3);
  }
  .form {
    display: grid;
    gap: var(--s3);
  }
  .field {
    display: grid;
    gap: 6px;
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .field small {
    color: var(--mute);
    font-weight: 400;
    font-size: var(--t-cap);
  }
  .field input {
    font: inherit;
    padding: 8px 12px;
    border-radius: var(--r-md);
    border: 1px solid var(--line);
    background: var(--bg-page);
    color: var(--ink);
  }
  .span {
    margin-bottom: var(--s3);
  }

  @container sheet (max-width: 750px) {
    .ap-h {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .ap-a {
      grid-column: 1 / -1;
      justify-content: flex-start;
    }
    .rows {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
