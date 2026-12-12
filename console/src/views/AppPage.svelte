<script lang="ts">
  // One app on its own page: its state, address, version and who can open
  // it; what waits for a decision and what changed; its backups; for admins
  // the ask box, the actions and what runs inside (containers with their
  // live logs, events). Every action that changes the app is a change request.
  import Failure from "../lib/ui/Failure.svelte";
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { deciders, ended, headline, obj, open, shortDigest, withChange, type Change } from "../lib/change";
  import { isNew, reachChange, reachRows, type Outbound } from "../lib/reach";
  import { incomplete } from "../lib/backup";
  import { again, andList, given, made, money, type Deploy } from "../lib/deploy";
  import { appState, isDown, isUp, waitsForCert } from "../lib/home";
  import { follow } from "../lib/live";
  import { newest, STALE } from "../lib/newest";
  import { audience, authMode, tagTone } from "../lib/phase";
  import { itemPath } from "../lib/route";
  import { cores, mb, type Container, type Pod } from "../lib/container";
  import { askedPorts, portRows, portsChange, portsIn, proto, same, type Port, type PortRow, type Proto } from "../lib/ports";
  import { plural } from "../lib/text";
  import { answeredBy, answering, fastModel, modelLogo, sum, target, usageLine, usageOf, type AppModel as AiModel, type ModelUsage } from "../lib/aimodels";
  import { misfits } from "../lib/adapted";
  import { ago, localTimes } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import ContainerCard from "../lib/ui/ContainerCard.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import EventList from "../lib/ui/EventList.svelte";
  import Flip from "../lib/ui/Flip.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Mark from "../lib/ui/Mark.svelte";
  import { mark } from "../lib/logos";
  import Segmented from "../lib/ui/Segmented.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Spans from "../lib/ui/Spans.svelte";
  import Tile from "../lib/ui/Tile.svelte";
  import UsageChart from "../lib/ui/UsageChart.svelte";
  import PersonalDatabase from "./PersonalDatabase.svelte";
  import Reserved from "../lib/ui/Reserved.svelte";
  import ReachCharts from "../lib/ui/ReachCharts.svelte";
  import ChartActions from "./ChartActions.svelte";
  import { marksOf } from "../lib/audit";
  import { roof, series, spanMs, type Span, type Usage } from "../lib/usage";
  import AppClients from "./AppClients.svelte";
  import AppActsFor from "./AppActsFor.svelte";
  import AppAdapted from "./AppAdapted.svelte";
  import AppChange from "./AppChange.svelte";
  import AppKnowledge from "./AppKnowledge.svelte";
  import AppDomain from "./AppDomain.svelte";
  import Composer from "./Composer.svelte";
  import ContainerPanel from "./ContainerPanel.svelte";
  import Slip from "./Slip.svelte";
  import Placement from "./Placement.svelte";
  import DeployStart from "./DeployStart.svelte";
  import FirstSignIn from "./FirstSignIn.svelte";
  import AppKeys from "./AppKeys.svelte";
  import AppMalware from "./AppMalware.svelte";
  import SensorCut from "./SensorCut.svelte";
  import { cutFor, type Alert } from "../lib/sensor";
  import AppScan from "./AppScan.svelte";
  import AppPurpose from "./AppPurpose.svelte";
  import MalwareLimits from "./MalwareLimits.svelte";

  type App = components["schemas"]["App"];
  type Backup = components["schemas"]["Backup"];
  type AppEvent = components["schemas"]["AppEvent"];
  type Group = components["schemas"]["Group"];

  let {
    app,
    admin,
    me = "",
    machines,
    nodes,
    offered,
    source,
    onnavigate,
    onchange,
  }: { app: App; admin: boolean; me?: string; machines: string[]; nodes: components["schemas"]["Node"][]; offered: string; source?: Deploy; onnavigate: (href: string) => void; onchange: () => void } = $props();
  // null until the list loads; the app's own last backup stands in until then.
  let backups = $state<Backup[] | null>(null);
  let changes = $state<Change[]>([]);
  let events = $state<AppEvent[]>([]);
  let pods = $state<Pod[] | null>(null);
  // The nightly check of its packages (E-463), which the list of apps leaves out.
  let malware = $state<App["malware"]>();
  // What the sensor cut it off for (E-516), while it is cut off.
  let sensed = $state<Alert>();
  let read = $state(false);
  let failed = $state<unknown>("");
  let note = $state<{ text: string; bad?: boolean; task?: string } | null>(null);
  let confirming = $state("");

  // A poll that started before an action may answer after it: drop it.
  const guard = newest();
  async function load() {
    const name = app.name;
    const path = { params: { path: { name } } };
    try {
      const answer = await guard(
        Promise.all([
          api.GET("/v0/apps/{name}/backups", path),
          api.GET("/v0/changes", { params: { query: { app: name } } }),
          // Pods and events show what runs inside: for admins only (E-63).
          admin ? api.GET("/v0/apps/{name}/pods", path) : null,
          admin ? api.GET("/v0/apps/{name}/events", path) : null,
          admin ? api.GET("/v0/apps/{name}", path) : null,
          admin && app.cutOff ? api.GET("/v0/alerts", { params: { query: { app: name } } }) : null,
        ]),
      );
      if (answer === STALE) return;
      const [b, c, p, e, a, x] = answer;
      sensed = x ? cutFor(must(x).alerts).get(name) : undefined;
      backups = must(b).sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      changes = must(c).sort((x, y) => y.createdAt.localeCompare(x.createdAt));
      pods = p ? must(p) : null;
      malware = a ? must(a).malware : undefined;
      read = true;
      events = e ? must(e).sort((x, y) => y.last.localeCompare(x.last)) : [];
      failed = "";
    } catch (e) {
      failed = e;
    }
  }

  // Live events reload at once (a burst counts once). Pods are not on the
  // stream: the poll reads them, quickly while the app is not ready.
  const settled = $derived((app.phase === "Ready" || app.phase === "NeedsAttention") && isUp(app));
  $effect(() => {
    load();
    const t = setInterval(load, settled ? 15000 : 5000);
    return () => clearInterval(t);
  });
  $effect(() => {
    let soon: ReturnType<typeof setTimeout> | undefined;
    const stop = follow(
      (signal) => api.GET("/v0/events", { parseAs: "stream", signal }),
      () => {
        clearTimeout(soon);
        soon = setTimeout(load, 300);
      },
      () => {},
    );
    return () => {
      clearTimeout(soon);
      stop();
    };
  });

  // What all of the app's containers used over the span, for admins,
  // read again every minute.
  let span = $state<Span>("24h");
  let history = $state<{ end: number; usage?: Usage; failed?: string } | null>(null);
  $effect(() => {
    if (!admin) return;
    const name = app.name;
    const range = span;
    let gone = false;
    async function read() {
      const end = Date.now();
      let h: { end: number; usage?: Usage; failed?: string };
      try {
        h = { end, usage: must(await api.GET("/v0/apps/{name}/usage", { params: { path: { name }, query: { range } } })) };
      } catch (e) {
        h = { end, failed: why(e) };
      }
      if (!gone) history = h;
    }
    read();
    const t = setInterval(read, 60000);
    return () => {
      gone = true;
      clearInterval(t);
    };
  });

  const why = (e: unknown) => (e instanceof Error ? e.message : String(e));
  // A deploy that updates the app from its source or makes a personal app
  // a company app; its page shows the rest.
  async function toDeploy(send: () => Promise<Deploy>) {
    note = null;
    try {
      onnavigate(itemPath("/deploys", (await send()).name));
    } catch (e) {
      note = { text: why(e), bad: true };
    }
  }
  // Runs an action, then says what became of it.
  async function act(what: () => Promise<{ text: string; task?: string }>) {
    confirming = "";
    note = null;
    try {
      note = await what();
      onchange();
      await load();
    } catch (e) {
      note = { text: why(e), bad: true };
    }
  }
  // A form that stays open on a refusal needs the failure, and shows it
  // itself; a reload that fails after the change went through is no refusal.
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
  // It counts at once: a failed reload must not bring back the button that asked for it.
  function outcome(c: Change) {
    changes = withChange(changes, c);
    return { text: c.approval.required && !c.approval.decision ? "Sent for approval. It runs once someone approves it." : "Running now." };
  }
  const path = $derived({ params: { path: { name: app.name } } });

  // A backup is not a change: it starts at once.
  const backupNow = () => act(async () => (must(await api.POST("/v0/apps/{name}/backups", path)), { text: "Backup started." }));
  const restore = (b: Backup) =>
    act(async () => outcome(must(await api.POST("/v0/apps/{name}/restore", { ...path, body: { backup: b.name, reason: "restored from the console" } }))));
  // A copy is a new app next to this one, so it needs a yes like an install.
  const openCopy = (b: Backup) =>
    act(async () => outcome(must(await api.POST("/v0/apps/{name}/copy", { ...path, body: { backup: b.name, reason: "copied from the console" } }))));
  const remove = (deleteData: boolean) =>
    act(async () => outcome(must(await api.DELETE("/v0/apps/{name}", { params: { path: { name: app.name }, query: { deleteData, reason: "removed from the console" } } }))));
  // A diagnosis is an agent task, not a change: it only reads.
  const diagnose = () =>
    act(async () => {
      const t = must(await api.POST("/v0/tasks", { body: { kind: "diagnose", app: app.name } }));
      return { text: "Ops is looking into it.", task: t.name };
    });

  // Setup done (E-420): it opens the app to its groups. The admin's click
  // is the approval, as an install from the catalog is.
  async function finishSetup() {
    const c = must(await api.POST("/v0/apps/{name}/first-sign-in/done", path));
    const done = must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
    changes = withChange(changes, done);
    note = { text: `Setup done. Everyone who may use ${title} can open it in a moment.` };
    onchange();
    await load();
  }

  // Its content in Knowledge, on or off (E-479): the admin's click is the
  // approval, as for the setup. It touches nothing of the app itself.
  const setKnowledge = (on: boolean) =>
    act(async () => {
      const reason = on ? "its content comes into Knowledge, from the console" : "its content stays out of Knowledge, from the console";
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { connector: { off: on ? null : true } }, reason } }));
      const done = must(await api.POST("/v0/changes/{name}/approve", { params: { path: { name: c.name } }, body: { revision: c.revision ?? "" } }));
      changes = withChange(changes, done);
      onchange();
      return { text: on ? `${title}'s content comes into Knowledge in a few minutes.` : `${title}'s content leaves Knowledge in a few minutes.` };
    });

  // Who can open it: the groups ticked, proposed as one change.
  let groups = $state<Group[]>([]);
  let editing = $state<string[] | null>(null);
  async function editAccess() {
    note = null;
    try {
      groups = must(await api.GET("/v0/groups"));
      editing = [...new Set(app.groups)];
    } catch (e) {
      note = { text: why(e), bad: true };
    }
  }
  const toggle = (g: string) => (editing = editing!.includes(g) ? editing!.filter((x) => x !== g) : [...editing!, g]);
  const saveAccess = () =>
    act(async () => {
      const c = must(await api.PUT("/v0/apps/{name}/access", { ...path, body: { groups: editing ?? [], reason: "access changed in the console" } }));
      editing = null;
      return outcome(c);
    });

  // A new version: typed, or the one the catalog offers. It is a change
  // like any other: backup first, rolled back if the health check fails.
  let nextVersion = $state<string | null>(null);
  const wanted = $derived(nextVersion?.trim() ?? "");
  const updating = $derived(changes.some((c) => open(c) && c.action === "update"));
  const restarting = $derived(changes.some((c) => open(c) && c.action === "restart"));
  // One request at a time: a second click must not ask for a second update.
  let asking = $state(false);
  async function askUpdate() {
    if (asking) return;
    asking = true;
    await act(async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { version: wanted }, reason: `version ${wanted} from the console` } }));
      nextVersion = null;
      return outcome(c);
    });
    asking = false;
  }
  // A restart starts new pods; settings and data stay. Shown again only
  // once no restart of this app is on its way.
  async function restart() {
    if (asking) return;
    asking = true;
    await act(async () => outcome(must(await api.POST("/v0/apps/{name}/restart", { ...path, body: { reason: "restarted from the console" } }))));
    asking = false;
  }

  // A second copy of the app's data on another machine (E-244), on cells
  // with Longhorn storage only (the API reports data there). Off by default:
  // it costs the disk again on a second machine, and every write goes to both.
  const data = $derived(app.data);
  // Mail the app sends with a login of its own (E-341).
  const mail = $derived(app.mail);
  const wantsMail = $derived(obj(obj(app.spec).needs).mail === true);
  // Why it has none yet, as the operator says it ("mail: ...").
  const mailWait = $derived(app.conditions.find((c) => c.status === "False" && c.message?.startsWith("mail: "))?.message?.slice(6) ?? "");
  // Optional needs it runs without now (E-444): what people go without,
  // never an error. The operator says each as "What: why".
  const without = (need: string) => app.without.find((w) => w.need === need);
  const reason = (w: { message: string }) => w.message.split(": ").slice(1).join(": ");
  const capital = (t: string) => t.charAt(0).toUpperCase() + t.slice(1);
  const mailWithout = $derived(without("mail"));
  const wantsTurn = $derived(obj(obj(app.spec).needs).turn === true);
  const turnWithout = $derived(without("turn"));
  const turnWait = $derived(app.conditions.find((c) => c.status === "False" && c.message?.startsWith("turn: "))?.message?.slice(6) ?? "");
  const goesWithout = $derived(
    app.without.map((w) => ({ key: w.need + (w.name ?? ""), href: w.need === "credential" ? "#h-keys" : w.need === "mail" ? "#h-mail" : "#h-calls", text: w.message.split(": ")[0] })),
  );
  // People's own mailboxes the app reads and sends from (E-446).
  const wantsMailboxes = $derived(obj(obj(app.spec).needs).mailboxes === true);
  const mailboxesWait = $derived(app.conditions.find((c) => c.status === "False" && c.message?.startsWith("mailboxes: "))?.message?.slice(11) ?? "");
  // The app's call server (E-448): a LiveKit of its own the cell runs.
  const sfu = $derived(app.sfu);
  const wantsCalls = $derived(obj(obj(app.spec).needs).sfu !== undefined);
  const callPorts = $derived(app.ports.filter((p) => p.name === "sfu-tcp" || p.name === "sfu-udp"));
  // Callers get through: the server answers, its ports are open, and the
  // cell's address is one the internet reaches.
  const callsReach = $derived(!!sfu?.ready && sfu.reach === "Internet" && callPorts.length === 2 && callPorts.every((p) => p.state === "Open"));
  const callWait = $derived(app.conditions.find((c) => c.status === "False" && c.message?.startsWith("call server"))?.message ?? "");
  const livekit = mark(["livekit"]);
  const copyOn = $derived(obj(app.spec).secondCopy === true);
  const copyAsked = $derived(changes.some((c) => open(c) && c.action === "update" && typeof obj(c.patch).secondCopy === "boolean"));
  const size = $derived(data ? data.size.replace(/^([\d.]+)([KMGTP])i$/, "$1 $2B") : "");
  const copyWord = $derived(
    !data ? "" : !copyOn ? "Off" : ({ On: "On", Copying: "Copying", Waiting: "Waiting for a machine", Off: "Starting" } as const)[data.secondCopy],
  );
  async function setCopy(on: boolean) {
    if (asking) return;
    asking = true;
    await act(async () =>
      outcome(
        must(
          await api.PATCH("/v0/apps/{name}", {
            ...path,
            body: { patch: { secondCopy: on }, reason: on ? "second copy of the data turned on in the console" : "second copy of the data turned off in the console" },
          }),
        ),
      ),
    );
    asking = false;
  }

  // What it reaches outside the cell (E-381, E-386, E-419): ports on the
  // internet besides 80 and 443, and devices in the company's network.
  const outbound = $derived((Array.isArray(obj(obj(app.spec).needs).outbound) ? (obj(obj(app.spec).needs).outbound as unknown[]) : []).map(obj) as Outbound[]);
  const machineIPs = $derived(nodes.flatMap((n) => [n.address, ...(n.address6 ? [n.address6] : [])]));
  // Apps reach devices at IPv6 addresses once the cell's machines have
  // IPv6 (E-432, E-435).
  const ipv6 = $derived(nodes.some((n) => n.address6));
  const reach = $derived(reachRows(outbound, machineIPs, app.officeNames ?? []));
  const internet = $derived(reach.find((r) => !r.office));
  // A company app reaches websites unless it says no, an own app only once
  // its owner allowed it (E-491).
  const online = $derived((obj(obj(app.spec).needs).internet as boolean | undefined) ?? !app.owner);
  const onlineAsked = $derived(changes.find((c) => open(c) && c.action === "update" && "internet" in obj(obj(c.patch).needs)));
  const setOnline = (use: boolean) => setup({ internet: { use } });
  // What its log says it did not find out there; asked again with the page.
  let wish = $state<{ hosts: string[]; line: string } | null>(null);
  let later = $state("");
  $effect(() => {
    const name = app.name;
    if (!app.owner || online || app.copyOf || app.phase === "Removing") {
      wish = null;
      return;
    }
    void app.phase;
    api.GET("/v0/apps/{name}/wishes", { params: { path: { name } } }).then(
      (r) => app.name === name && (wish = r.data?.[0] ?? null),
      () => {}, // the page itself says when the API does not answer
    );
  });
  // What the owner's apps together may spend on the models (E-492).
  let aiLimit = $state<components["schemas"]["MyModels"]>();
  $effect(() => {
    if (app.owner === me && aiModels.length) api.GET("/v0/me/models").then((r) => (aiLimit = r.data), () => {});
  });
  const devices = $derived(reach.filter((r) => r.office));
  const reachAsked = $derived(changes.find((c) => open(c) && c.action === "update" && "outbound" in obj(obj(c.patch).needs)));
  // The devices a change waiting or running would add, shown as asked for.
  const askedDevices = $derived.by(() => {
    const list = obj(obj(reachAsked?.patch).needs).outbound;
    return Array.isArray(list) ? reachRows(list.map(obj) as Outbound[], machineIPs, app.officeNames ?? []).filter((r) => r.office && isNew(r, outbound)) : [];
  });
  // The drawer edits a draft of the whole list, proposed as one change:
  // the patch replaces the list.
  let reachDraft = $state<Outbound[] | null>(null);
  const device = () => ({ purpose: "", address: "", ports: "one" as "one" | "every", port: null as number | null, protocol: "TCP" as Proto });
  let dev = $state(device());
  const picks: [string, string, number][] = [
    ["File server", "Office file server", 445],
    ["Directory (LDAPS)", "Office directory", 636],
    ["Printer", "Office printer", 631],
    ["NFS share", "Office NFS share", 2049],
  ];
  const devEntry = $derived.by((): Outbound | null => {
    const address = dev.address.trim();
    const purpose = dev.purpose.trim();
    if (!address || !purpose || (dev.ports === "one" && !dev.port)) return null;
    return dev.ports === "every" ? { address, port: 0, purpose } : { address, port: dev.port ?? 0, protocol: dev.protocol, purpose };
  });
  const devClash = $derived(!!devEntry && !!reachDraft?.some((o) => o.address === devEntry.address && o.port === devEntry.port && (o.protocol || "TCP") === (devEntry.protocol || "TCP")));
  const reachDrafted = $derived(reachDraft ? reachChange(outbound, reachDraft) : "");
  // The API names the address it refuses first (E-419).
  const refused = $derived(note?.bad && note.text.startsWith("needs.outbound: ") ? note.text.slice(16).split(/[ :]/)[0] : "");
  function editReach() {
    note = null;
    dev = device();
    reachDraft = outbound.map((o) => ({ ...o }));
  }
  function addDevice(e: SubmitEvent) {
    e.preventDefault();
    if (!devEntry || !reachDraft || devClash) return;
    reachDraft = [...reachDraft, devEntry];
    dev = device();
  }
  async function saveReach() {
    if (asking || !reachDraft || !reachDrafted) return;
    asking = true;
    const list = reachDraft;
    await act(async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { needs: { outbound: list } }, reason: `${reachDrafted.charAt(0).toUpperCase()}${reachDrafted.slice(1)}, from the console` } }));
      reachDraft = null;
      return outcome(c);
    });
    asking = false;
  }
  // The models it calls under names of its own, and the cell's speech
  // (E-447). An admin points a name at another model: a change of the app
  // that restarts nothing, since the app sends the same name.
  const aiModels = $derived.by(() => {
    const list = obj(obj(app.spec).needs).models;
    return (Array.isArray(list) ? list.map(obj) : []) as AiModel[];
  });
  const speaks = $derived(obj(obj(app.spec).needs).speech === true);
  const aiAsked = $derived(changes.find((c) => open(c) && c.action === "update" && "models" in obj(obj(c.patch).needs)));
  // The model a change on its way gives a name, when it gives another.
  const aiAskedFor = $derived.by(() => {
    const list = obj(obj(aiAsked?.patch).needs).models;
    return new Map(((Array.isArray(list) ? list.map(obj) : []) as AiModel[]).map((m) => [m.name, target(m)]));
  });
  let aiView = $state<{ models: components["schemas"]["Models"] | null; cell: components["schemas"]["CellModel"][]; usage: ModelUsage[]; failed?: string } | null>(null);
  $effect(() => {
    if (!admin || (!aiModels.length && !speaks)) return;
    const account = `app-${app.name}`;
    let gone = false;
    async function read() {
      try {
        const [m, c, u] = await Promise.all([api.GET("/v0/models"), api.GET("/v0/models/cell"), api.GET("/v0/models/usage")]);
        const v = { models: must(m), cell: must(c), usage: must(u).accounts.find((a) => a.account === account)?.models ?? [] };
        if (!gone) aiView = v;
      } catch (e) {
        if (!gone) aiView = { models: null, cell: [], usage: [], failed: why(e) };
      }
    }
    read();
    const t = setInterval(read, 60000);
    return () => {
      gone = true;
      clearInterval(t);
    };
  });
  const heard = $derived(aiView?.usage.filter((u) => u.operation === "transcription") ?? []);
  const spoken = $derived(aiView?.usage.filter((u) => u.operation === "speech") ?? []);
  // The models an admin may pick: the cell's usual and fast one (E-485),
  // each provider's own, and the models the cell runs; any other model of a
  // provider by its name.
  const aiChoices = $derived([
    { value: "default", model: "The cell's usual model", by: `thinks things through${aiView?.models?.model ? `, now ${aiView.models.model}` : ""}` },
    { value: "fast", model: "The cell's fast model", by: `short, simple work${aiView?.models?.model ? `, now ${fastModel(aiView.models)}` : ""}` },
    ...(aiView?.models?.providers.filter((p) => p.provider !== "cell").map((p) => ({ value: `${p.name}/${p.model}`, model: p.model, by: `from ${p.name}` })) ?? []),
    ...(aiView?.cell.filter((m) => !m.embeddings).map((m) => ({ value: m.model, model: m.model, by: "runs in the cell" })) ?? []),
  ]);
  let aiEditing = $state<{ name: string; pick: string; other: string } | null>(null);
  function editModel(m: AiModel) {
    const t = target(m);
    aiEditing = aiChoices.some((c) => c.value === t) ? { name: m.name, pick: t, other: "" } : { name: m.name, pick: "other", other: t };
  }
  async function saveModel(e: SubmitEvent) {
    e.preventDefault();
    const d = aiEditing;
    if (asking || !d) return;
    const model = (d.pick === "other" ? d.other : d.pick).trim();
    const was = aiModels.find((m) => m.name === d.name);
    if (!model || !was || model === target(was)) {
      aiEditing = null;
      return;
    }
    asking = true;
    const list = aiModels.map((m) => (m.name === d.name ? { name: m.name, ...(model === "default" ? {} : { model }) } : m));
    await act(async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { needs: { models: list } }, reason: `Its ${d.name} model is now ${model}, from the console` } }));
      aiEditing = null;
      return outcome(c);
    });
    asking = false;
  }

  // Updates from the catalog in the cell's update window (E-380): on for
  // catalog apps of an image, a change of the app to turn off or on.
  const autoUpdate = $derived(obj(app.spec).autoUpdate === true);
  const autoAsked = $derived(changes.some((c) => open(c) && c.action === "update" && typeof obj(c.patch).autoUpdate === "boolean"));
  async function setAutoUpdate(on: boolean) {
    await act(async () =>
      outcome(
        must(
          await api.PATCH("/v0/apps/{name}", {
            ...path,
            body: { patch: { autoUpdate: on }, reason: on ? "updates from the catalog turned on in the console" : "held at its version in the console: no more updates from the catalog" },
          }),
        ),
      ),
    );
  }

  // The company's changed copy of its project (E-497), and the way there.
  const adapted = $derived(app.adapted);
  let changing = $state(false);
  // What its Git source brings by itself (E-363): nothing until a person
  // runs it again, each new release, or each new commit of its branch.
  const gitSource = $derived(source?.input.kind === "git" && source.start && !app.adapted ? source : undefined);
  const following = $derived(gitSource?.updates?.follow ?? "hold");
  // Whether a company app's new build applies itself (E-385): its own
  // choice, else the cell's.
  let cellSource = $state<"apply" | "wait">("wait");
  $effect(() => {
    if (!gitSource || app.owner) return;
    api.GET("/v0/update-settings").then(
      (r) => (cellSource = must(r).sourceUpdates),
      () => {},
    );
  });
  const applies = $derived(gitSource?.updates?.apply ?? cellSource);
  const followText = $derived.by(() => {
    if (!gitSource) return "";
    const waits = app.owner
      ? ""
      : applies === "apply"
        ? " A new build applies by itself, backed up first and rolled back if the app is not healthy; anything more waits for an admin."
        : " Each update waits for an admin's approval.";
    if (following === "releases") {
      const since = gitSource.updates?.since;
      return `Takes each new release of its repository${since ? ` after ${since}` : ""} by itself.${waits}`;
    }
    if (following === "commits") return `Takes each new commit of ${gitSource.input.ref || "the default branch"} by itself, within 5 minutes.${waits}`;
    return "Holds this version: Update from source takes what is new.";
  });
  async function setFollow(f: "hold" | "commits" | "releases") {
    if (!gitSource) return;
    note = null;
    try {
      must(await api.PUT("/v0/deploys/{name}/updates", { params: { path: { name: gitSource.name } }, body: { follow: f, apply: gitSource.updates?.apply } }));
      onchange();
    } catch (e) {
      note = { text: why(e), bad: true };
    }
  }
  async function setApply(a: "apply" | "wait") {
    if (!gitSource || following === "hold") return;
    note = null;
    try {
      must(await api.PUT("/v0/deploys/{name}/updates", { params: { path: { name: gitSource.name } }, body: { follow: following, apply: a } }));
      onchange();
    } catch (e) {
      note = { text: why(e), bad: true };
    }
  }

  // More room for its volumes and its Postgres database (E-383): one way, a
  // rollback keeps the new size, so a person approves it. Sizes in GiB; a
  // size the drawer cannot read (MiB that are no whole GiB) stays as it is.
  const gib = (q: unknown) => {
    const m = /^(\d+(?:\.\d+)?)(Mi|Gi|Ti)$/.exec(String(q ?? ""));
    return m ? Number(m[1]) * { Mi: 1 / 1024, Gi: 1, Ti: 1024 }[m[2] as "Mi" | "Gi" | "Ti"] : 0;
  };
  const needs = $derived(obj(obj(app.spec).needs));
  // A database of the cell on its own (E-372): no workload, no web address.
  const block = $derived(!obj(obj(app.spec).source).image && !obj(obj(app.spec).source).helm);
  const vols = $derived((Array.isArray(needs.volumes) ? (needs.volumes as unknown[]) : []).map(obj));
  // A database without a size ("0") has the operator's 1Gi.
  const db = $derived.by((): Record<string, unknown> => {
    const d = obj(needs.database);
    return { ...d, size: !d.size || d.size === "0" ? "1Gi" : d.size };
  });
  const growable = $derived(vols.some((v) => gib(v.size)) || (db.engine === "postgres" && gib(db.size) > 0));
  const growAsked = $derived(changes.some((c) => open(c) && c.action === "update" && ("volumes" in obj(obj(c.patch).needs) || "database" in obj(obj(c.patch).needs))));
  // A person's own personal app is theirs to grow (E-384): no approval.
  const mine = $derived(!!app.owner && app.owner === me);
  // A copy of company data in the owner's own app (E-493): asked here, an
  // admin approves it under Changes.
  type Source = Awaited<ReturnType<typeof listSources>>[number];
  const listSources = async (name: string) => must(await api.GET("/v0/apps/{name}/data-copy", { params: { path: { name } } }));
  const dataCopy = $derived(obj(obj(obj(app.spec).needs).database).copyOf as { app?: string; backup?: string } | undefined);
  const dataAsked = $derived(changes.find((c) => open(c) && c.action === "update" && !!obj(obj(obj(c.patch).needs).database).copyOf));
  let sources = $state<Source[] | null>(null);
  let sourcesFailed = $state("");
  let askingCopy = $state(false);
  async function pickSource() {
    sourcesFailed = "";
    try {
      sources = await listSources(app.name);
    } catch (e) {
      sourcesFailed = why(e);
    }
  }
  async function askCopy(from: string) {
    if (askingCopy) return;
    askingCopy = true;
    try {
      must(await api.POST("/v0/apps/{name}/data-copy", { params: { path: { name: app.name } }, body: { from } }));
      sources = null;
      onchange();
      load();
    } catch (e) {
      sourcesFailed = why(e);
    } finally {
      askingCopy = false;
    }
  }
  // A personal app or a copy takes its data along when it goes (E-318).
  const removals = $derived(
    app.owner || app.copyOf
      ? ([["purge", "Remove it and its data", true]] as const)
      : ([["remove", "Remove, keep the data", false], ["purge", "Remove and delete the data", true]] as const),
  );
  let room = $state<Record<string, number> | null>(null);
  function editRoom() {
    note = null;
    room = Object.fromEntries([
      ...vols.filter((v) => gib(v.size)).map((v) => [`v:${v.name}`, Math.ceil(gib(v.size))]),
      ...(db.engine === "postgres" && gib(db.size) ? [["db", Math.ceil(gib(db.size))]] : []),
    ]);
  }
  const roomWas = (k: string) => gib(k === "db" ? db.size : vols.find((v) => `v:${v.name}` === k)?.size);
  const grows = $derived(room ? Object.entries(room).filter(([k, n]) => n > roomWas(k)) : []);
  async function saveRoom() {
    if (asking || !room || !grows.length) return;
    asking = true;
    const r = room;
    const grown = (k: string, was: unknown) => ((r[k] ?? 0) > roomWas(k) ? `${r[k]}Gi` : was);
    const patch: Record<string, unknown> = {};
    if (grows.some(([k]) => k.startsWith("v:"))) patch.volumes = vols.map((v) => ({ ...v, size: grown(`v:${v.name}`, v.size) }));
    if (grows.some(([k]) => k === "db")) patch.database = { size: grown("db", db.size) };
    const what = grows.map(([k, n]) => `${k === "db" ? "the database" : `volume ${k.slice(2)}`} to ${n} GB`).join(", ");
    await act(async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { needs: patch }, reason: `More room: ${what}, from the console` } }));
      room = null;
      return outcome(c);
    });
    asking = false;
  }

  // Where it runs (E-350): a new placement is a change of the app.
  const placementAsked = $derived(changes.some((c) => open(c) && c.action === "update" && "placement" in obj(c.patch)));
  // Its setup with the switches of a deploy's start (E-361); the change
  // goes through the app's approval like any update.
  let setting = $state(false);
  const setup = (s: components["schemas"]["DeploySetup"]) =>
    act(async () => {
      const done = outcome(must(await api.PUT("/v0/apps/{name}/setup", { ...path, body: { setup: s, reason: "changed its setup in the console" } })));
      setting = false;
      return done;
    });

  async function setPlacement(p: { site?: string; sensitive?: boolean }, reason: string) {
    const patch = { placement: { site: p.site ?? null, sensitive: p.sensitive ?? null } };
    await actOrThrow(async () => outcome(must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch, reason } }))));
  }

  // Ports besides the web address (E-214). The drawer edits a draft of the
  // whole list, proposed as one change: the patch replaces the list, so a
  // second change made from the same list would drop the first one's ports.
  const asked = $derived(askedPorts(changes));
  const rows = $derived(portRows(app, asked));
  const declared = $derived(portsIn(app.spec) ?? []);
  const address = $derived(rows.find((r) => r.address)?.address);
  const blank = () => ({ port: null as number | null, protocol: "UDP" as Proto, name: "", description: "", targetPort: null as number | null, service: "" });
  let draft = $state<Port[] | null>(null);
  let adding = $state(blank());
  const suggested = $derived(adding.port ? `${adding.protocol.toLowerCase()}-${adding.port}` : "");
  const candidate = $derived.by((): Port | null => {
    if (!adding.port) return null;
    const p: Port = { name: adding.name.trim() || suggested, port: adding.port, protocol: adding.protocol };
    if (adding.description.trim()) p.description = adding.description.trim();
    if (adding.targetPort && adding.targetPort !== adding.port) p.targetPort = adding.targetPort;
    if (adding.service.trim()) p.service = adding.service.trim();
    return p;
  });
  const clash = $derived(candidate && draft?.find((d) => d.name === candidate.name || (d.port === candidate.port && proto(d) === proto(candidate))));
  const drafted = $derived(draft ? portsChange(declared, draft) : "");
  function editPorts() {
    note = null;
    adding = blank();
    draft = declared.map((p) => ({ ...p }));
  }
  function addPort(e: SubmitEvent) {
    e.preventDefault();
    if (!candidate || clash || !draft) return;
    draft = [...draft, candidate];
    adding = blank();
  }
  async function savePorts() {
    if (asking || !draft || !drafted) return;
    asking = true;
    const ports = draft;
    await act(async () => {
      const c = must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch: { access: { ports } }, reason: `${drafted.charAt(0).toUpperCase()}${drafted.slice(1)}, from the console` } }));
      draft = null;
      return outcome(c);
    });
    asking = false;
  }
  const portTone = (r: PortRow) => (r.closing ? "neutral" : r.state === "Open" ? "ok" : r.state === "Blocked" ? "warn" : "neutral");
  const portWord = (r: PortRow) =>
    r.closing ? "Closing" : ({ Open: "Open", Internal: "Inside the cell", Waiting: "Opening", Blocked: "Blocked", Asked: "Asked for" } as const)[r.state];
  const leadsTo = (p: Port) => (p.service ? `to ${p.service}` : "to the app's web service");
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

  // One container up close, in a panel over the page. The panel keeps the
  // last known state of a pod that ended.
  let inspect = $state.raw<{ pod: Pod; c: Container } | null>(null);
  const inspected = $derived.by(() => {
    if (!inspect) return null;
    const p = pods?.find((x) => x.name === inspect!.pod.name);
    const c = p?.containers.find((x) => x.name === inspect!.c.name);
    return p && c ? { pod: p, c, gone: false } : { ...inspect, gone: true };
  });

  // The menu of rare actions; a pick closes it.
  let menu = $state<HTMLDivElement>();
  const picked = (run: () => void) => () => (menu?.hidePopover(), run());

  const title = $derived(app.title || app.name);
  const s = $derived(appState(app));
  const host = $derived(app.url?.replace(/^https?:\/\//, "").replace(/\/$/, "") ?? "");
  const trouble = $derived(app.conditions.filter((c) => c.status === "False" && c.message));
  const ready = $derived(app.conditions.find((c) => c.type === "Ready"));
  // Only its certificate is missing (E-477): it is on its way, or Let's
  // Encrypt's limit is used up and only time helps, or something holds it up.
  const certWait = $derived(waitsForCert(app) ? localTimes((ready?.message ?? "").replace(/^certificate: /, "")) : "");
  const certLimit = $derived(ready?.reason === "CertificateLimit");
  const certCalm = $derived(certLimit || certWait === "being issued");
  // Readiness: not ready only counts on a settled app, since an install,
  // a change, a restore or the login proxy keep Ready false while they run.
  const readiness = $derived.by(() => {
    if (app.phase === "Removing") return { word: "Waiting", sub: "It is being removed." };
    if (app.cutOff) return { word: "Cut off", sub: "Nobody opens it, and it reaches nothing outside." };
    if (isUp(app)) return { word: "Ready", sub: "It passes its readiness checks. An update that breaks them rolls back by itself." };
    // A restore that failed while replacing data keeps the app stopped.
    if (ready?.reason === "NeedsAttention")
      return { word: "Stopped", sub: ready.message ? `${ready.message[0]?.toUpperCase()}${ready.message.slice(1)}.` : "A restore failed while replacing its data." };
    if (ready?.reason === "LoginProxyPending")
      return { word: app.phase === "NeedsAttention" ? "Not ready" : "Almost", sub: "Its own check passes, but the login proxy in front of it fails its check." };
    if (certWait) return { word: "Almost", sub: "It waits for the certificate of its address." };
    if (app.phase === "NeedsAttention" || (ready?.reason === "Unhealthy" && app.phase === "Ready"))
      return { word: "Not ready", sub: "It fails its readiness checks." };
    const why: Partial<Record<App["phase"], string>> = {
      Installing: "It is being installed; the checks run once it starts.",
      Updating: "A change is rolling out.",
      RollingBack: "It is rolling back to the version before.",
      Restoring: "It is coming back from a backup.",
    };
    return { word: "Waiting", sub: why[app.phase] ?? "It has not passed its readiness checks yet." };
  });
  // What cut it off, and whether a way back is under way.
  const cut = $derived(changes.find((c) => c.action === "isolate"));
  const returning = $derived(changes.some((c) => c.action === "reconnect" && open(c)));
  const sentence = $derived.by(() => {
    if (app.cutOff) return `${title} is cut off from the network.`;
    if (isDown(app)) return `${title} is down.`;
    if (certWait) return `${title} waits for its certificate.`;
    if (app.phase === "Ready" && !isUp(app)) return `${title} does not answer.`;
    if (app.phase === "NeedsAttention") return `${title} needs a look.`;
    if (app.phase === "Ready") return `${title} is running.`;
    return `${title} is ${s.label.toLowerCase()}.`;
  });
  const runs = $derived(app.runningVersion || app.version);
  // What the version is fixed to (E-417): the image by its digest, an image
  // installed before by its tag, a chart by its version.
  const imageApp = $derived(!!obj(obj(obj(app.spec).source).image).repository);
  const pinned = $derived(runs === app.version ? app.digest : undefined);
  const waiting = $derived(changes.filter((c) => c.phase === "WaitingForApproval"));
  const recent = $derived(changes.filter((c) => c.phase !== "WaitingForApproval").slice(0, 8));
  // The newest success by when it finished: a queued backup may finish
  // after one that started later.
  const doneAt = (b: Backup) => b.completedAt ?? b.createdAt;
  const lastOk = $derived(
    backups?.filter((b) => b.phase === "Completed").reduce<Backup | undefined>((n, b) => (!n || doneAt(b) > doneAt(n) ? b : n), undefined),
  );
  const backupTone = (b: Backup) => (b.phase === "Failed" || incomplete(b) ? "warn" : b.phase === "Completed" ? "ok" : "neutral");
  const count = $derived(pods?.reduce((n, p) => n + p.containers.length, 0) ?? 0);
  // What an admin may want to ask Ops about this app right now.
  const asks = $derived(
    app.cutOff && sensed
      ? [{ text: `What else did ${title} do before it was cut off?`, icon: "shield" as const }]
      : app.cutOff && !malware?.falseAlarm
      ? [{ text: `What could the malicious package in ${title} have read?`, icon: "shield" as const }]
      : wantsMailboxes && mailboxesWait
      ? [{ text: `Why can't ${title} reach people's mailboxes?`, icon: "mail" as const }]
      : certWait && !certCalm
      ? [{ text: `Why does ${title} get no certificate?`, icon: "lock" as const }]
      : !certCalm && (trouble.length || !isUp(app))
      ? [
          { text: `Why does ${title} fail?`, icon: "pulse" as const },
          { text: `Read the logs of ${title}`, icon: "logs" as const },
        ]
      : adapted && misfits(adapted.state)
        ? [{ text: `What does it mean that our changes to ${title} do not fit ${adapted.newest ?? "the new version"}?`, icon: "branch" as const }]
      : wantsCalls && !callsReach
        ? [{ text: `Why can callers not reach the calls of ${title}?`, icon: "phone" as const }]
        : [{ text: `Is ${title} close to its limits?`, icon: "cpu" as const }],
  );
  const backupWord = (b: Backup) => (incomplete(b) ? "Without its keys" : b.phase === "Completed" ? "Done" : b.phase === "Failed" ? "Failed" : b.phase === "Running" ? "Running" : "Queued");
</script>

{#snippet confirm(key: string, label: string, run: () => void, danger = false)}
  {#if confirming === key}
    <span class="sure">
      <Button kind={danger ? "warn" : "primary"} size="sm" onclick={run}>Yes, {label.toLowerCase()}</Button>
      <Button kind="plain" size="sm" onclick={() => (confirming = "")}>Cancel</Button>
    </span>
  {:else}
    <Button kind={danger ? "warn" : "outline"} size="sm" onclick={() => (confirming = key)}>{label}</Button>
  {/if}
{/snippet}

<nav class="crumb" aria-label="Breadcrumb"><a href="/apps">Apps</a><span aria-hidden="true">/</span><span>{title}</span></nav>

<header class="hero">
  <Logo {app} {title} size={64} />
  <div class="who">
    <p class="id">
      <span class="name">{title}</span>
      {#if host}<span class="chip mono"><Icon name="globe" size={12} stroke={2} />{host}</span>{/if}
      {#each machines as m (m)}<a class="chip mono" href="/machines"><Icon name="server" size={12} stroke={2} />{m}</a>{/each}
      {#if app.copyOf}<a class="chip" href="/apps/{app.copyOf.app}">Copy of {app.copyOf.app}, backup {app.copyOf.backup}</a>{/if}
    </p>
    <h1>{sentence}</h1>
  </div>
  <div class="acts">
    <!-- Every action is a write: viewers see the state only (E-63). -->
    {#if admin}
      {#if restarting}
        <span class="busy">A restart is on its way</span>
      {:else if !asking}
        {@render confirm("restart", "Restart", restart)}
      {/if}
      <button class="more" popovertarget="app-more" aria-label="More actions" title="More actions"><Icon name="more" size={18} stroke={3} /></button>
      <div
        id="app-more"
        class="menu"
        popover
        bind:this={menu}
        ontoggle={(e) => (e as ToggleEvent).newState === "closed" && (confirming === "remove" || confirming === "purge") && (confirming = "")}
      >
        {#if !trouble.length}
          <button class="item" onclick={picked(diagnose)}><Icon name="spark" size={15} stroke={2} /><span>Let Ops diagnose it<small>It only reads.</small></span></button>
        {/if}
        {#if admin && !adapted && !app.copyOf && !block}
          <button class="item" onclick={picked(() => (changing = true))}><Icon name="branch" size={15} stroke={2} /><span>Change what it can do<small>Run your own changed copy of its source.</small></span></button>
        {/if}
        {#if admin && growable && !growAsked && app.data}
          <button class="item" onclick={picked(editRoom)}><Icon name="plus" size={15} stroke={2} /><span>Give it more room<small>Bigger volumes or database, never smaller again.</small></span></button>
        {/if}
        {#if !trouble.length || (admin && growable && !growAsked && app.data) || (admin && !adapted && !app.copyOf && !block)}<hr />{/if}
        {#each removals as [key, label, danger] (key)}
          {#if confirming === key}
            <div class="ask" class:danger>
              <p>{danger ? `${title} goes, and its data with it.` : `${title} goes; its data stays.`} The removal runs once someone approves it.</p>
              <span class="sure">
                <Button kind={danger ? "warn" : "primary"} size="sm" onclick={picked(() => remove(danger))}>Yes, {label.toLowerCase()}</Button>
                <Button kind="plain" size="sm" onclick={() => (confirming = "")}>Cancel</Button>
              </span>
            </div>
          {:else}
            <button class="item" class:danger onclick={() => (confirming = key)}><Icon name={danger ? "x" : "box"} size={15} stroke={2} /><span>{label}</span></button>
          {/if}
        {/each}
      </div>
    {/if}
    {#if app.url && !app.cutOff}
      <a class="open" href={app.url} target="_blank" rel="noopener noreferrer">Open {title}<Icon name="external" size={14} stroke={2} /></a>
    {/if}
  </div>
</header>

{#if failed}<Failure error={failed} />{/if}

{#if note}
  <p class={note.bad ? "fail" : "note"} role={note.bad ? "alert" : "status"}>
    {note.text}
    {#if note.task}<a class="go" href={itemPath("/agents", note.task)}>Follow Ops<Icon name="right" size={13} stroke={2} /></a>{/if}
  </p>
{/if}

{#if app.cutOff}
  {#if admin && sensed}
    <SensorCut alert={sensed} {title} {cut} {returning} backups={!!app.lastBackup} />
  {:else if admin}
    <AppMalware {app} {title} check={malware} {source} {cut} {returning} offered={offered && offered !== app.version ? offered : ""} onupdate={() => (nextVersion = offered)} {onnavigate} onchange={() => (load(), onchange())} />
  {:else}
    <p class="note">{cut?.approval.by === "policy:sensor" ? "The platform saw it do something no app does for its work" : cut?.approval.by === "policy:malware" ? "The platform found a malicious package in it" : "An admin decided to keep it apart"} and took it off the network. Its data is untouched; an admin decides when it comes back.</p>
  {/if}
{:else if certWait}
  <section class="trouble" class:calm={certCalm} aria-labelledby="h-cert">
    <Tile icon="lock" tone={certCalm ? "neutral" : "warn"} size={30} />
    <div>
      <h2 id="h-cert">{certLimit ? "Only time helps here" : certCalm ? "Almost there" : "What holds it up"}</h2>
      <p>Its address opens once the certificate is there{#if certWait === "being issued"}, usually within a minute.{:else}. {certWait[0]?.toUpperCase()}{certWait.slice(1)}.{/if}</p>
    </div>
    {#if admin && !certCalm}<Button kind="outline" onclick={diagnose}>Let Ops diagnose it</Button>{/if}
  </section>
{:else if wish && wish.hosts[0] !== later && !onlineAsked}
  <section class="trouble calm" aria-labelledby="h-wish">
    <Tile icon="globe" tone="neutral" size={30} />
    <div>
      <h2 id="h-wish">{title} wants to reach {wish.hosts[0]}{wish.hosts.length > 1 ? ` and ${wish.hosts.length - 1} more` : ""} on the internet</h2>
      <p>The internet is closed for it. Allow it when you know why it needs it; you close it again under Outside the cell.</p>
      <details class="raw"><summary>What its log says</summary><p class="mono">{wish.line}</p>{#if wish.hosts.length > 1}<p>It looked for {wish.hosts.join(", ")}.</p>{/if}</details>
    </div>
    <span class="wish-acts">{#if mine}<Button onclick={() => setOnline(true)}>Allow the internet</Button>{/if}<Button kind="plain" onclick={() => (later = wish?.hosts[0] ?? "")}>Not now</Button></span>
  </section>
{:else if trouble.length}
  <section class="trouble" aria-labelledby="h-wrong">
    <Tile icon="pulse" tone="warn" size={30} />
    <div>
      <h2 id="h-wrong">What is wrong</h2>
      {#each trouble as c (c.type)}<p>{#if c.reason !== "OwnApp"}<strong>{c.reason || c.type}</strong> {/if}{c.message}</p>{/each}
    </div>
    {#if admin}<Button kind="outline" onclick={diagnose}>Let Ops diagnose it</Button>{/if}
  </section>
{/if}

{#if (admin || (!!me && app.owner === me)) && app.url && !app.cutOff}
  <FirstSignIn {app} {title} onsetup={finishSetup} />
{/if}

{#if admin}
  <div class="composer"><Composer app={app.name} {title} big={false} suggestions={asks} /></div>
{/if}

<section class="facts" aria-label="{title} at a glance">
  <div class="fact">
    <h2><Tile icon="pulse" tone={tagTone(s.tone)} size={26} />Readiness</h2>
    <span class="big">{readiness.word}</span>
    <span class="sub">{readiness.sub}</span>
  </div>
  <div class="fact">
    <h2><Tile icon="shield" size={26} />Version</h2>
    <span class="big">{adapted?.on ? adapted.on.replace(/^v/, "") : runs}</span>
    <span class="sub">
      {#if app.runningVersion && app.runningVersion !== app.version}Asked for {app.version}{updating ? "; the update waits or runs" : ""}.{:else if updating}An update waits or runs.{:else if adapted}With your changes to its source.{:else if admin && offered && offered !== app.version}The catalog has {offered}.{:else}An update backs up first and rolls back by itself if the health check fails.{/if}
    </span>
    {#if pinned}
      <span class="pinned" title={pinned}><Icon name="lock" size={12} stroke={2.2} />Fixed to image <span class="mono">{shortDigest(pinned)}</span></span>
    {:else if imageApp && runs === app.version}
      <span class="pinned"><Icon name="clock" size={12} stroke={2.2} />Runs by its tag: a new version fixes its image</span>
    {/if}
    {#if !app.cutOff && (malware || (admin && read && !app.copyOf && !block))}<div class="checked"><MalwareLimits check={malware} /></div>{/if}
    {#if admin && obj(obj(app.spec).needs).malwareScan === true}<AppScan app={app.name} />{/if}
    {#if admin && (nextVersion === null || source)}
      <span class="more-links">
        {#if adapted}<a class="go" href="#changes">Do your changes still fit?<Icon name="arrow" size={13} stroke={2.2} /></a>
        {:else if nextVersion === null}<button class="go" onclick={() => (nextVersion = offered && offered !== app.version ? offered : app.version)}>Change version<Icon name="arrow" size={13} stroke={2.2} /></button>{/if}
        {#if source && !adapted && again(source) === "read"}
          <button class="go" onclick={() => toDeploy(async () => must(await api.POST("/v0/deploys/{name}/again", { params: { path: { name: source.name } }, body: {} })))}>Update from source<Icon name="arrow" size={13} stroke={2.2} /></button>
        {/if}
        {#if source && !adapted}<a class="from" href={itemPath("/deploys", source.name)}>From {given(source)}</a>{/if}
      </span>
    {/if}
    {#if gitSource}
      <span class="sub">{followText}</span>
      {#if admin}
        <span class="more-links">
          <Segmented
            label="Updates from its repository"
            value={following}
            onpick={setFollow}
            options={[
              ["hold", "Hold this version"],
              ["releases", "Each new release"],
              ["commits", "Every new commit"],
            ]}
          />
        </span>
        {#if !app.owner && following !== "hold"}
          <span class="more-links">
            <Segmented
              label="New builds"
              value={applies}
              onpick={setApply}
              options={[
                ["wait", "Wait for an admin"],
                ["apply", "Apply by themselves"],
              ]}
            />
          </span>
        {/if}
      {/if}
    {/if}
    {#if !adapted && (autoUpdate || (admin && offered && !app.owner && !app.copyOf))}
      <span class="sub">{autoUpdate ? "Takes the catalog's new versions by itself, at night in the update window." : "Holds its version: updates from the catalog wait for you."}</span>
      {#if admin}
        <span class="more-links">
          {#if autoAsked}<span class="muted">A change of its updates is on its way.</span>
          {:else}<button class="go" onclick={() => setAutoUpdate(!autoUpdate)}>{autoUpdate ? "Hold this version" : "Update by itself"}<Icon name="arrow" size={13} stroke={2.2} /></button>{/if}
        </span>
      {/if}
    {/if}
  </div>
  <div class="fact">
    <h2><Tile icon="backups" size={26} />Last backup</h2>
    <span class="big">{lastOk ? ago(doneAt(lastOk)) : !backups && app.lastBackup ? ago(app.lastBackup.at) : "none"}</span>
    <span class="sub">{lastOk && backups ? `${plural(backups.length, "backup")} kept.` : app.lastBackup ? (backups ? "No successful backup is kept." : "") : backups?.length ? "No successful backup yet." : "Nothing backed up yet."}</span>
    {#if admin && !app.copyOf}<span class="more-links"><button class="go" onclick={backupNow}>Back up now<Icon name="arrow" size={13} stroke={2.2} /></button><a href="/backups">All backups</a></span>{/if}
  </div>
</section>

{#if goesWithout.length}
  <p class="goes-without">
    <span class="gw-label">Runs without</span>
    {#each goesWithout as w (w.key)}<a class="gw" href={w.href}>{w.text}</a>{/each}
  </p>
{/if}

{#if waiting.length}
  <section class="sec" aria-labelledby="h-waiting">
    <div class="sec-head">
      <h2 id="h-waiting">Waiting for a decision</h2>
      <span>{`${waiting.length} for ${deciders(waiting)}`}</span>
    </div>
    <ul class="list">
      {#each waiting as c (c.name)}
        <li><Slip change={c} {title} {app} {admin} ondecided={load} /></li>
      {/each}
    </ul>
  </section>
{/if}

{#if adapted}<AppAdapted {app} {admin} {me} {onnavigate} {onchange} />{/if}

{#if app.purpose}
  <section class="sec" aria-labelledby="h-for">
    <div class="sec-head"><h2 id="h-for">What it is for</h2></div>
    <AppPurpose app={app.name} {title} purpose={app.purpose} onsaved={admin ? onchange : undefined} />
  </section>
{/if}

{#if block}
  <p class="block-note">A database of the cell on its own: apps use it with <code class="mono">needs.sharedDatabase: {app.name}</code>, clients from outside under Organization, Databases from outside.</p>
{:else}
  <AppDomain {app} {admin} {changes} ask={(patch, reason) => actOrThrow(async () => outcome(must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch, reason } }))))} />
{/if}
<AppClients {app} />
<AppActsFor {app} {admin} {changes} ask={(patch, reason) => actOrThrow(async () => outcome(must(await api.PATCH("/v0/apps/{name}", { ...path, body: { patch, reason } }))))} />
{#if admin && !app.cutOff}<AppKnowledge {app} up={isUp(app)} {changes} task={note?.task} onswitch={setKnowledge} onrestart={restart} ondiagnose={diagnose} />{/if}

{#if app.hosts.length}
  <section class="sec" aria-labelledby="h-hosts">
    <div class="sec-head">
      <h2 id="h-hosts">Addresses</h2>
      <span>{plural(app.hosts.length, "name")} besides {host}, with its certificate and past the sign-in</span>
    </div>
    <ul class="list ports">
      {#each app.hosts as h (h.name)}
        {@const web = h.address.startsWith("https://")}
        <li class="port ok">
          <span class="plug"><Tag mono>{web ? "HTTPS" : "TLS"}</Tag></span>
          <span class="txt"
            >{h.name}<small
              >{web ? "A web address of its own" : "Any protocol over TLS, on port 443"}{h.domain && h.domain.state !== "Live" ? `. ${h.domain.name} takes over once it is live (see Domains).` : ""}</small
            ></span
          >
          <span class="where">
            <button class="addr" onclick={() => copy(h.address)} aria-label="Copy {h.address}">
              {h.address}<Icon name={copied === h.address ? "check" : "copy"} size={12} stroke={2} />
            </button>
          </span>
        </li>
      {/each}
    </ul>
  </section>
{/if}

{#if wantsMail}
  <section class="sec" aria-labelledby="h-mail">
    <div class="sec-head">
      <h2 id="h-mail">Mail</h2>
      <span>{mailWithout ? `Optional: ${title} runs without mail until the cell can give it` : `${title} sends mail with a login of its own, never the cell's`}</span>
    </div>
    <ul class="list ports">
      <li class="port need" class:ok={mail?.sends} class:warn={!mail && !mailWithout}>
        <span class="plug"><Icon name="mail" size={16} stroke={2} /></span>
        {#if mailWithout}
          <span class="txt">
            Sends no mail
            <small>{capital(reason(mailWithout))}. {title} sends on its own once the cell gives it a mail login, no reinstall needed.</small>
          </span>
          <span class="where">
            {#if admin}<a class="go" href="/organization">Set up the cell's mail<Icon name="arrow" size={13} stroke={2.2} /></a>{/if}
            <Tag>Goes without</Tag>
          </span>
        {:else if !mail}
          <span class="txt">{mailWait ? "No mail login yet" : "Getting its mail login"}<small>{mailWait || `${title} starts once the cell's mail server gives it one.`}</small></span>
          <span class="where"><Tag tone="warn">Waiting</Tag></span>
        {:else if mail.sends}
          <span class="txt">
            Sends as {mail.address}
            <small>{mail.relay ? `Relayed through ${mail.relay}, the mail server the cell sends through.` : "Delivered by the cell's mail server."} It can send from this address only, and replies to it are refused, since nobody reads them.</small>
          </span>
          <span class="where">
            <button class="addr" onclick={() => copy(mail.address)} aria-label="Copy {mail.address}">
              {mail.address}<Icon name={copied === mail.address ? "check" : "copy"} size={12} stroke={2} />
            </button>
            <Tag tone="ok">{mail.relay ? "Relayed" : "Sends"}</Tag>
          </span>
        {:else}
          <span class="txt">
            Sends no mail
            <small>{app.owner ? "A personal app sends nothing as the company. Make it a company app to send mail." : "A copy sends nothing, so people never get its mail twice."}</small>
          </span>
          <span class="where"><Tag>Off</Tag></span>
        {/if}
        {#if mail}
          <details class="raw">
            <summary>Login</summary>
            <dl>
              <dt>Server</dt><dd>mail.cell-system.svc.cluster.local:2525, inside the cell</dd>
              <dt>User</dt><dd>{mail.address}</dd>
              <dt>Password</dt><dd>Secret cell-smtp in app-{app.name}</dd>
            </dl>
          </details>
        {/if}
      </li>
    </ul>
  </section>
{/if}

{#if wantsTurn || wantsCalls}
  <section class="sec" aria-labelledby="h-calls">
    <div class="sec-head">
      <h2 id="h-calls">Calls</h2>
      <span>{wantsCalls ? `${title} has a call server of its own, which the cell runs, updates and repairs` : turnWithout ? `Optional: ${title} runs without a relay until the cell can give it` : `${title} relays calls through the cell's TURN server, so people on different networks reach each other`}</span>
    </div>
    {#if wantsCalls}
    <div class="callmap" class:warn={!callsReach} aria-label="How a call reaches {title}">
      <span class="cnode">
        <span class="cicon"><Icon name="users" size={18} stroke={2} /></span>
        <span class="cname">Callers<small>{sfu?.reach === "Internet" ? "from anywhere" : sfu?.reach === "Router" ? "once the router forwards" : sfu?.reach === "Network" ? "in your network only" : sfu?.reach === "Cell" ? "none yet" : "browsers and phones"}</small></span>
      </span>
      <span class="cline" class:cut={sfu && sfu.reach !== "Internet"}><small>{sfu?.tcpPort ? `TCP ${sfu.tcpPort} · UDP ${sfu.udpPort}` : "media"}</small></span>
      <span class="cnode hub">
        <span class="cicon">{#if livekit}<Mark mark={livekit} size={20} title="LiveKit" />{:else}<Icon name="phone" size={18} stroke={2} />{/if}</span>
        <span class="cname">Call server<small>LiveKit{sfu?.image ? ` ${sfu.image.split("@")[0]?.split(":").pop()}` : ""}</small></span>
        <Tag tone={sfu?.ready ? "ok" : "warn"}>{sfu?.ready ? "Answers" : "Starting"}</Tag>
      </span>
      <span class="cline"><small>{sfu?.webhook ? "tokens · events" : "tokens"}</small></span>
      <span class="cnode">
        <Logo {app} title={title} size={30} />
        <span class="cname">{title}<small>decides who joins</small></span>
      </span>
    </div>
    {/if}
    <ul class="list ports">
      {#if wantsTurn}
      <li class="port need" class:ok={!turnWithout && !turnWait} class:warn={!!turnWait}>
        <span class="plug"><Icon name="phone" size={16} stroke={2} /></span>
        {#if turnWithout}
          <span class="txt">
            Calls go straight between browsers
            <small>People on different networks may not reach each other: {reason(turnWithout)}. Calls get relayed once the cell has one, no reinstall needed.</small>
          </span>
          <span class="where"><Tag>Goes without</Tag></span>
        {:else if turnWait}
          <span class="txt">No relay yet<small>{turnWait}</small></span>
          <span class="where"><Tag tone="warn">Waiting</Tag></span>
        {:else}
          <span class="txt">Relayed through the cell<small>Browsers that cannot reach each other directly go through the relay on the cell's address, with keys that expire.</small></span>
          <span class="where"><Tag tone="ok">Relayed</Tag></span>
        {/if}
      </li>
      {/if}
      {#if wantsCalls}
      {#if sfu}
        <li class="port" class:ok={sfu.ready} class:warn={!sfu.ready}>
          <span class="plug"><Tag mono>WSS</Tag></span>
          <span class="txt">Signaling<small>Browsers join here with a token {title} signs</small></span>
          <span class="where">
            <button class="addr" onclick={() => copy(sfu.url)} aria-label="Copy {sfu.url}">{sfu.url.replace("wss://", "")}<Icon name={copied === sfu.url ? "check" : "copy"} size={12} stroke={2} /></button>
          </span>
          {#if !sfu.ready && callWait}<p class="why">{callWait}</p>{/if}
        </li>
      {/if}
      {#each callPorts as p (p.name)}
        {@const n = p.name === "sfu-udp" ? sfu?.udpPort : sfu?.tcpPort}
        {@const pr = p.name === "sfu-udp" ? "UDP" : "TCP"}
        <li class="port {p.state === 'Open' ? 'ok' : 'warn'}">
          <span class="plug"><Tag mono>{pr}</Tag><b class="num">{n}</b></span>
          <span class="txt">Media over {pr}<small>{pr === "UDP" ? "Audio and video, the fast way" : "For networks that let no UDP through"}</small></span>
          <span class="where">
            {#if p.address}
              {@const at = `${p.address}:${n}`}
              <button class="addr" onclick={() => copy(at)} aria-label="Copy {at}">{at}<Icon name={copied === at ? "check" : "copy"} size={12} stroke={2} /></button>
            {/if}
            <Tag tone={p.state === "Open" ? "ok" : "warn"}>{p.state}</Tag>
          </span>
          {#if p.state !== "Open" && p.message}<p class="why">{p.message}</p>{/if}
        </li>
      {:else}
        {#if !sfu}
          <li class="port warn">
            <span class="plug"><Icon name="phone" size={16} stroke={2} /></span>
            <span class="txt">Setting up the call server<small>{callWait || `The cell starts it once ${title} runs.`}</small></span>
            <span class="where"><Tag tone="warn">Waiting</Tag></span>
          </li>
        {/if}
      {/each}
      {/if}
    </ul>
    {#if sfu?.message}
      <p class="callnote" class:warn={sfu.reach !== "Internet"}>
        <Icon name={sfu.reach === "Internet" ? "globe" : "alert"} size={14} stroke={2} />
        <span>{sfu.message}</span>
      </p>
    {/if}
    {#if sfu}
      <details class="raw calls-raw">
        <summary>For the app's maintainers</summary>
        <dl>
          <dt>API</dt><dd>http://cell-sfu.app-{app.name}.svc.cluster.local:7880, inside the cell</dd>
          <dt>Key</dt><dd>Secret cell-sfu in app-{app.name}, keys apiKey and apiSecret</dd>
          <dt>Events</dt><dd>{sfu.webhook || "none: the manifest names no needs.sfu.webhookPath"}</dd>
          {#if sfu.image}<dt>Image</dt><dd>{sfu.image}</dd>{/if}
        </dl>
      </details>
    {/if}
  </section>
{/if}

<AppKeys {app} may={admin && !app.copyOf && (!app.owner || app.owner === me)} onsaved={() => (onchange(), load())} />

{#if aiModels.length || speaks}
  {@const known = aiView?.models ?? null}
  <section class="sec" aria-labelledby="h-ai">
    <div class="sec-head">
      <h2 id="h-ai">AI</h2>
      <span>{[aiModels.length ? plural(aiModels.length, "model") : "", speaks ? "dictation and reading aloud" : ""].filter(Boolean).join(", ")}, with a key of its own</span>
      {#if aiAsked}<span class="end"><a class="muted" href={itemPath("/changes", aiAsked.name)}>A change of its models is on its way</a></span>{/if}
    </div>
    {#if aiLimit}<p class="hint" class:fail={!!aiLimit.closed || aiLimit.reached}>{aiLimit.closed ?? `Counts toward your AI limit: ${money(aiLimit.spent, aiLimit.currency)} of ${money(aiLimit.limit, aiLimit.currency)} used this month by all your own apps.${aiLimit.reached ? " It is used up: the app gets no answer until next month, or until an admin raises it." : ""}`}</p>{/if}
    <ul class="list ports">
      {#each aiModels as m, i (m.name)}
        {@const t = target(m)}
        {@const used = sum(usageOf(answering(t, known), aiView?.usage ?? []))}
        <li class="port reach ai">
          <span class="plug"><Logo keys={modelLogo(answering(t, known))} icon="spark" size={32} title={t} /></span>
          <span class="txt">
            {m.name}
            <small>Answered by {answeredBy(t, known)}{i === 0 && aiModels.length > 1 ? "; also any name it does not declare" : ""}.</small>
            {#if aiAsked && aiAskedFor.has(m.name) && aiAskedFor.get(m.name) !== t}
              <a class="asked" href={itemPath("/changes", aiAsked.name)}><Tag>Asked for</Tag>{answeredBy(aiAskedFor.get(m.name) ?? "", known)}</a>
            {/if}
          </span>
          <span class="where">
            {#if aiView && !aiView.failed}<small class="use">{used.requests ? usageLine(used) : "No calls since the gateway started"}</small>{/if}
            {#if admin && !aiAsked && aiEditing?.name !== m.name}
              <button class="go" onclick={() => editModel(m)}>Change model<Icon name="arrow" size={13} stroke={2.2} /></button>
            {/if}
          </span>
          {#if aiEditing?.name === m.name}
            <form class="form swap" onsubmit={saveModel}>
              <fieldset class="picks">
                <legend class="vh">Model for {m.name}</legend>
                {#each aiChoices as c (c.value)}
                  <label class="pick" class:on={aiEditing.pick === c.value}>
                    <input type="radio" name="ai-pick" value={c.value} bind:group={aiEditing.pick} />
                    <span class:mono={c.value !== "default" && c.value !== "fast"}>{c.model}</span><small>{c.by}</small>
                  </label>
                {/each}
                <label class="pick" class:on={aiEditing.pick === "other"}>
                  <input type="radio" name="ai-pick" value="other" bind:group={aiEditing.pick} />
                  <span>Another model of a provider</span>
                </label>
              </fieldset>
              {#if aiEditing.pick === "other"}
                <label class="field">
                  Provider and model
                  <input class="mono" bind:value={aiEditing.other} required maxlength="128" placeholder="anthropic/claude-haiku-4-5" autocomplete="off" spellcheck="false" />
                </label>
              {/if}
              <small class="muted">{title} keeps sending the name {m.name}, so it switches without a restart.</small>
              <span class="row">
                <Button type="submit" size="sm" disabled={asking}>Switch</Button>
                <Button kind="plain" size="sm" onclick={() => (aiEditing = null)}>Cancel</Button>
              </span>
            </form>
          {/if}
          <details class="raw">
            <summary>For its maintainers</summary>
            <dl>
              <dt>Name it sends</dt><dd>{app.name}/{m.name}</dd>
              <dt>Template</dt><dd>{`{{ .models.names.${m.name} }}`}</dd>
              <dt>Model</dt><dd>{t}</dd>
            </dl>
          </details>
        </li>
      {/each}
      {#if speaks}
        <li class="port reach ai">
          <span class="plug"><Icon name="mic" size={16} stroke={2} /></span>
          <span class="txt">
            Dictation and reading aloud
            <small>Writes down what is said and reads text aloud, inside the cell.</small>
          </span>
          <span class="where">
            {#if aiView && !aiView.failed}<small class="use">{heard.length || spoken.length ? [...heard, ...spoken].map(usageLine).join(", ") : "Nothing yet since the gateway started"}</small>{/if}
          </span>
          <details class="raw">
            <summary>For its maintainers</summary>
            <dl>
              <dt>Transcription</dt><dd>POST {`{{ .speech.url }}`}/audio/transcriptions, model {`{{ .speech.transcriptionModel }}`}</dd>
              <dt>Voice</dt><dd>POST {`{{ .speech.url }}`}/audio/speech, model {`{{ .speech.speechModel }}`}, WAV</dd>
            </dl>
          </details>
        </li>
      {/if}
    </ul>
    {#if aiView?.failed}<p class="quiet-note tip">Its usage is not readable now: {aiView.failed}</p>{/if}
  </section>
{/if}

{#if wantsMailboxes}
  <section class="sec" aria-labelledby="h-mailboxes">
    <div class="sec-head">
      <h2 id="h-mailboxes">People's mail</h2>
      <span>{title} reads and sends mail for the people who use it</span>
    </div>
    <ul class="list ports">
      <li class="port" class:ok={!!app.mailboxes} class:warn={!app.mailboxes}>
        <span class="plug"><Icon name="mail" size={16} stroke={2} /></span>
        {#if app.mailboxes}
          <span class="txt">
            Each person's own mailbox is there when they sign in
            <small class="wrap">No mail password to make or paste. {title} opens only the mailbox of the person signed in, and only while their account is active and they have a mailbox on the cell.</small>
          </span>
          <span class="where"><Tag tone="ok">Connected</Tag></span>
        {:else}
          <span class="txt">
            {mailboxesWait ? "Reaches no mailbox" : "Connecting to the cell's mail server"}
            <small class="wrap">{mailboxesWait || `${title} starts once the cell's mail server takes its sign-ins.`}</small>
          </span>
          <span class="where"><Tag tone="warn">Waiting</Tag></span>
        {/if}
        {#if app.mailboxes}
          <details class="raw">
            <summary>Connection</summary>
            <dl>
              <dt>IMAP</dt><dd>{app.mailboxes.host}:993, TLS</dd>
              <dt>SMTP</dt><dd>{app.mailboxes.host}:465, TLS</dd>
              <dt>Sign-in</dt><dd>OAUTHBEARER or XOAUTH2 with the person's token from {title}'s own login</dd>
              <dt>Scope</dt><dd>urn:ietf:params:oauth:scope:mail</dd>
            </dl>
          </details>
        {/if}
      </li>
    </ul>
  </section>
{/if}

{#if rows.length || admin}
  <section class="sec" aria-labelledby="h-ports">
    <div class="sec-head">
      <h2 id="h-ports">Ports</h2>
      <span>{declared.length ? `${plural(declared.length, "port")} besides the web address` : "only the web address"}</span>
      {#if admin && !app.owner}
        <span class="end">
          {#if asked}<span class="muted">A port change is on its way.</span>{:else}<button class="go" onclick={editPorts}>Change ports<Icon name="arrow" size={13} stroke={2.2} /></button>{/if}
        </span>
      {/if}
    </div>
    {#if rows.length}
      <ul class="list ports">
        {#each rows as r (`${r.state}:${r.name}`)}
          <li class="port {portTone(r)}" class:closing={r.closing}>
            <span class="plug">
              <Tag mono>{r.protocol}</Tag><b class="num">{r.port}</b>
              {#if r.targetPort && r.targetPort !== r.port}<Icon name="arrow" size={12} stroke={2} /><span class="num inner">{r.targetPort}</span>{/if}
            </span>
            <span class="txt">{r.name}<small>{r.description || leadsTo(r)}</small></span>
            <span class="where">
              {#if r.address && !r.closing}
                <!-- By name first: it outlives a move to another address (E-442). -->
                {@const at = `${host || r.address}:${r.port}`}
                <button class="addr" onclick={() => copy(at)} aria-label="Copy {at}" title={host ? `Also ${r.address}:${r.port}` : undefined}>
                  {at}<Icon name={copied === at ? "check" : "copy"} size={12} stroke={2} />
                </button>
              {/if}
              <Tag tone={portTone(r)}>{portWord(r)}</Tag>
            </span>
            {#if !r.closing && (r.state === "Blocked" || r.state === "Internal" || (r.state === "Waiting" && r.message))}
              <p class="why">{r.message || "An admin sees why."}</p>
            {/if}
          </li>
        {/each}
      </ul>
      {#if app.certificate}
        {@const c = app.certificate}
        <p class="quiet-note tip cert">
          <Icon name="shield" size={13} stroke={2} />
          {c.ready
            ? `${title} encrypts its own connections with a certificate for ${andList(c.names)}, renewed by itself.`
            : `${title} waits for the certificate it encrypts its own connections with${c.message ? `: ${c.message}` : ""}.`}
        </p>
      {/if}
      {#if rows.some((r) => r.state === "Open")}
        <p class="quiet-note tip">A firewall your provider runs in front of the machine must let open ports through as well.</p>
      {/if}
    {:else if app.owner}
      <p class="empty plain">A personal app opens no ports: only its owner reaches it, through the cell's login. Make it a company app to open one.</p>
    {:else}
      <p class="empty plain">{wantsCalls ? `Besides its call server's ports, ${title} is reached on its web address only.` : `${title} is reached on its web address only. Calls, games, mail or devices that speak past the web need a port of their own.`}</p>
    {/if}
  </section>
{/if}

<section class="sec" aria-labelledby="h-reach">
  <div class="sec-head">
    <h2 id="h-reach">Outside the cell</h2>
    <span>{app.copyOf ? "nothing" : devices.length ? `${online || internet ? "the internet and " : ""}${plural(devices.length, "device")} in your network` : online || internet ? "the internet" : "nothing"}</span>
    {#if admin && !app.copyOf}
      <span class="end">
        {#if reachAsked}<a class="muted" href={itemPath("/changes", reachAsked.name)}>A change of what it reaches is on its way</a>{:else}<button class="go" onclick={editReach}>Let it reach a device<Icon name="arrow" size={13} stroke={2.2} /></button>{/if}
      </span>
    {/if}
  </div>
  {#if app.copyOf}
    <p class="empty plain">A copy reaches nothing outside the cell, so it never touches what {app.copyOf.app} uses.</p>
  {:else}
    <ul class="list ports">
      <li class="port reach">
        <span class="plug"><Icon name="globe" size={16} stroke={2} /></span>
        <span class="txt">
          The internet
          <small>{internet?.entries.some((o) => o.port === 0) ? "Every port, ping included" : internet ? `${online ? "Websites on 80 and 443, and " : "Only "}${internet.line}` : online ? "Websites and services, on ports 80 and 443" : "Closed"}</small>
        </span>
        {#if onlineAsked}
          <span class="where"><a href={itemPath("/changes", onlineAsked.name)}><Tag>Changing</Tag></a></span>
        {:else if mine || admin}
          <Flip on={online} label="Websites and services on the internet" onflip={() => setOnline(!online)} />
        {/if}
        {#if internet}
          <details class="raw">
            <summary>Ports</summary>
            <dl>{#each internet.detail as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>
          </details>
        {/if}
      </li>
      {#each devices as r (r.name + r.line)}
        <li class="port reach office" class:warn={!!r.problem}>
          <span class="plug"><Icon name="building" size={16} stroke={2} /></span>
          <span class="txt">{r.name}<small>{r.line}</small></span>
          <span class="where"><Tag>Your network</Tag></span>
          {#if r.problem}<p class="why">{r.problem}</p>{/if}
          <details class="raw">
            <summary>Address and ports</summary>
            <dl>{#each r.detail as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>
          </details>
        </li>
      {/each}
      {#each askedDevices as r (r.name + r.line)}
        <li class="port reach office asked">
          <span class="plug"><Icon name="building" size={16} stroke={2} /></span>
          <span class="txt">{r.name}<small>{r.line}</small></span>
          <span class="where"><a href={itemPath("/changes", reachAsked!.name)}><Tag>Asked for</Tag></a></span>
          <details class="raw">
            <summary>Address and ports</summary>
            <dl>{#each r.detail as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>
          </details>
        </li>
      {/each}
    </ul>
    {#if !devices.length && !askedDevices.length}
      <p class="quiet-note tip">Nothing in your company's own network, such as a file server or a directory. {admin ? "Let it reach a device, or ask the agent when the app cannot reach one." : "An admin can let it reach one."}</p>
    {/if}
  {/if}
</section>

{#if mine && needs.database}
  <PersonalDatabase app={app.name} {title} engine={obj(needs.database).engine as string | undefined} />
{/if}

{#if admin && app.setup}
  {#if setting}
    <DeployStart d={{ found: app.setup, proposedName: app.name }} busy={false} app={{ personal: !!app.owner, onsave: setup }} />
  {:else}
    <section class="sec" aria-labelledby="h-setup">
      <div class="sec-head">
        <h2 id="h-setup">Setup</h2>
        <span>Database, cache, sign-in, storage, settings</span>
        <span class="end"><button class="go" onclick={() => (setting = true)}>Change its setup<Icon name="arrow" size={13} stroke={2.2} /></button></span>
      </div>
    </section>
  {/if}
{/if}

{#if nodes.length > 1}
  <Placement {app} {nodes} {admin} asked={placementAsked} propose={setPlacement} />
{/if}

{#if data && data.volumes > 0 && !app.owner}
  <section class="sec" aria-labelledby="h-copy">
    <div class="sec-head">
      <h2 id="h-copy">Second copy</h2>
      <span>{size} of data in {plural(data.volumes, "volume")}</span>
    </div>
    <div class="copy" class:on={copyOn}>
      <!-- Two machines: the copy it runs on, and the second one, filled once made. -->
      <span class="disks" aria-hidden="true">
        <span class="disk held"></span>
        <span class="disk" class:held={copyOn && data.secondCopy === "On"} class:making={copyOn && data.secondCopy === "Copying"}></span>
      </span>
      <span class="txt">
        {#if !copyOn}
          One copy, on the machine {title} runs on. If that machine dies, {title} waits for it or comes back from its last backup.
        {:else if data.secondCopy === "On"}
          Each volume has a copy on two machines. If one machine dies, {title} starts on the other without losing data.
        {:else if data.secondCopy === "Waiting"}
          Waits for a second machine {title} can run on. <a href="/machines">Join one</a>, and the copy starts by itself.
        {:else}
          Making the second copy: {data.copied} of {plural(data.volumes, "volume")} copied.
        {/if}
      </span>
      <span class="where"><Tag tone={copyOn && data.secondCopy === "On" ? "ok" : copyOn && data.secondCopy === "Waiting" ? "warn" : "neutral"}>{copyWord}</Tag></span>
      {#if admin}
        <div class="copy-act">
          {#if copyAsked}
            <span class="muted">A change of the second copy is on its way.</span>
          {:else if confirming === "copy"}
            <p class="cost">
              {#if copyOn}
                Frees {size} on the second machine. If {title}'s machine dies, it waits for it again.
              {:else}
                Costs another {size} of disk on a second machine, and every write goes to both, so writes get a little slower. Most apps do not need it.
              {/if}
            </p>
            <span class="sure">
              <Button kind={copyOn ? "warn" : "primary"} size="sm" onclick={() => setCopy(!copyOn)}>{copyOn ? "Yes, drop the copy" : "Yes, keep a second copy"}</Button>
              <Button kind="plain" size="sm" onclick={() => (confirming = "")}>Cancel</Button>
            </span>
          {:else if !asking}
            <button class="go" onclick={() => (confirming = "copy")}>{copyOn ? "Drop the second copy" : "Keep a second copy"}<Icon name="arrow" size={13} stroke={2.2} /></button>
          {/if}
        </div>
      {/if}
    </div>
  </section>
{/if}

{#if mine}
  <section class="sec" aria-labelledby="h-data">
    <div class="sec-head">
      <h2 id="h-data">Company data</h2>
      <span>a copy, never the live data</span>
    </div>
    <div class="data">
      <p>
        {#if dataCopy}
          Its database is a copy of the data of {dataCopy.app}, from the backup {dataCopy.backup}. What {title} writes stays in the copy; nobody else sees it, and it goes when {title} goes.
        {:else if dataAsked}
          A copy of company data waits for an admin. <a href={itemPath("/changes", dataAsked.name)}>See the request</a>
        {:else}
          Try {title} on real data: a copy of a company database from its last backup, in {title}'s own database. An admin reads whose app gets which data and says yes. It replaces what {title}'s database holds now.
        {/if}
      </p>
      {#if !dataCopy && !dataAsked}
        <button class="go" onclick={pickSource}>Work on a copy of company data<Icon name="arrow" size={13} stroke={2.2} /></button>
      {/if}
    </div>
    {#if sourcesFailed && !sources}<p class="fail" role="alert">{sourcesFailed}</p>{/if}
  </section>
{/if}

<div class="main" class:solo={!admin}>
  {#if admin}
    <div class="col">
      <section class="sec" aria-labelledby="h-runs">
        <div class="sec-head">
          <h2 id="h-runs">What runs</h2>
          <span>{pods ? `${plural(count, "container")} in ${plural(pods.length, "pod")}` : ""}</span>
          <span class="end"><Spans bind:value={span} /></span>
        </div>
        {#if history?.usage}
          {@const cpu = series(history.usage, "cpu")}
          {@const memory = series(history.usage, "memory")}
          {@const marks = marksOf(history.usage.actions)}
          <div class="history">
            <UsageChart label="Processor, all containers" points={cpu} step={history.usage.step} end={history.end} span={spanMs(span)} max={roof(cpu)} format={(v) => `${cores(v)} cores`} {marks} />
            <UsageChart label="Memory, all containers" points={memory} step={history.usage.step} end={history.end} span={spanMs(span)} max={history.usage.memoryLimit ? Math.max(history.usage.memoryLimit, roof(memory) / 1.15) : roof(memory)} format={mb} {marks} />
            <Reserved usage={history.usage} memory={memory.at(-1)?.v} cpu={cpu.at(-1)?.v} />
            <ReachCharts usage={history.usage} end={history.end} span={spanMs(span)} {marks} />
          </div>
          <ChartActions actions={history.usage.actions ?? []} target="app/{app.name}" />
        {:else if history?.failed}
          <p class="quiet-note">No history: {history.failed}</p>
        {/if}
        {#if pods}
          {#each pods.filter((p) => p.message) as p (p.name)}<p class="quiet-note"><span class="mono">{p.name}</span>: {p.reason ? `${p.reason}, ` : ""}{p.message}</p>{/each}
          {#if count}
            <ul class="cards" aria-label="Containers">
              {#each pods as p (p.name)}
                {#each p.containers as c (c.name)}
                  <li><ContainerCard pod={p} container={c} onopen={() => (inspect = { pod: p, c })} /></li>
                {/each}
              {/each}
            </ul>
            <p class="quiet-note tip">Open a container for its live log.</p>
          {:else}
            <p class="empty plain">Nothing runs right now.</p>
          {/if}
        {/if}
      </section>

      <section class="sec" aria-labelledby="h-events">
        <div class="sec-head">
          <h2 id="h-events">Events</h2>
          <span>the newest first</span>
        </div>
        {#if events.length}
          <EventList events={events.slice(0, 12)} label="Events of {title}" />
        {:else}
          <p class="empty plain">Nothing happened lately.</p>
        {/if}
      </section>
    </div>
  {/if}

  <div class="side">
    <section class="sec" aria-labelledby="h-changes">
      <div class="sec-head">
        <h2 id="h-changes">Changes</h2>
        <span class="end"><a href="/changes">Change log</a></span>
      </div>
      {#if recent.length}
        <ul class="list">
          {#each recent as c (c.name)}
            {@const e = ended(c)}
            <li>
              <a class="line row" href={itemPath("/changes", c.name)}>
                <span class="txt">{headline(c, title)}<small>{c.requester.name}, {ago(c.createdAt)}</small></span>
                <Tag tone={tagTone(e.tone)}>{e.label}</Tag>
              </a>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="empty plain">No change to {title} yet.</p>
      {/if}
    </section>

    <section class="sec" aria-labelledby="h-backups">
      <div class="sec-head">
        <h2 id="h-backups">Backups</h2>
        <span>{backups?.length ? `${backups.length}, newest first` : "none yet"}</span>
      </div>
      {#if backups?.length}
        <ul class="list">
          {#each backups.slice(0, 6) as b (b.name)}
            <li class="line">
              <span class="txt">{ago(b.completedAt ?? b.createdAt)}<small>{b.reason || b.message || b.name}</small></span>
              <Tag tone={backupTone(b)}>{backupWord(b)}</Tag>
              {#if admin && b.phase === "Completed"}
                <span class="sure">
                  {#if !incomplete(b)}{@render confirm(`copy:${b.name}`, "Copy", () => openCopy(b))}{/if}
                  {@render confirm(`restore:${b.name}`, "Bring back", () => restore(b))}
                </span>
              {/if}
            </li>
          {/each}
        </ul>
      {:else}
        <p class="empty plain">{app.copyOf ? `A copy keeps no backups: ${title} came from backup ${app.copyOf.backup} of ${app.copyOf.app}.` : `${title} has no backup yet.`}</p>
      {/if}
    </section>

    <section class="sec" aria-labelledby="h-access">
      <div class="sec-head">
        <h2 id="h-access">Who can open it</h2>
        <span>{app.owner ? "its owner only" : app.firstSignIn.pending ? "admins only, until its setup is done" : authMode(app) === "none" ? "no sign-in of the cell" : app.groups.length ? plural(new Set(app.groups).size, "group") : "everyone with an account"}</span>
      </div>
      <div class="access">
        <p class="chips">
          {#each audience(app) as g (g)}<Tag>{g}</Tag>{/each}
        </p>
        {#if app.owner}
          <p class="hint">Personal app of {app.owner}{app.expiresAt ? `; it goes away after ${new Date(app.expiresAt).toLocaleDateString()} unless opened` : ""}.</p>
          {#if admin}<button class="go" onclick={() => toDeploy(async () => made(must(await api.POST("/v0/deploys", { body: { kind: "app", app: app.name } }))))}>Make it a company app<Icon name="right" size={13} stroke={2} /></button>{/if}
        {/if}
        {#if app.firstSignIn.pending}<p class="hint">Until you mark its setup done, only the cell's admins reach it; then the people above do.</p>{/if}
        {#if authMode(app) === "none"}<p class="hint">This app has no sign-in of the cell, so it cannot be limited to groups.</p>{/if}
        {#if admin && authMode(app) !== "none"}<button class="go" onclick={editAccess}>Change who can open it<Icon name="arrow" size={13} stroke={2.2} /></button>{/if}
      </div>
    </section>
  </div>
</div>

{#if !admin}
  <p class="hint sec">Pods, events and logs are for admins: they can hold anything the app prints.</p>
{/if}

{#if admin && inspected}
  <ContainerPanel app={app.name} pod={inspected.pod} container={inspected.c} gone={inspected.gone} {events} onclose={() => (inspect = null)} />
{/if}

{#if admin && changing}<AppChange {app} {onnavigate} onclose={() => (changing = false)} />{/if}

{#if admin && nextVersion !== null}
  <Drawer title="Update {title}" subtitle="Runs {runs}. The update backs up first and rolls back by itself if the health check fails." onclose={() => (nextVersion = null)}>
    <form class="form" onsubmit={(e) => (e.preventDefault(), askUpdate())}>
      <label class="field">New version <input class="mono" bind:value={nextVersion} autocomplete="off" spellcheck="false" /></label>
      {#if offered && offered !== app.version && wanted !== offered}<button type="button" class="go" onclick={() => (nextVersion = offered)}>Take {offered} from the catalog</button>{/if}
      {#if updating}<p class="hint">An update of this app is already on its way.</p>{/if}
      {#if note?.bad}<p class="fail" role="alert">{note.text}</p>{/if}
      <p class="hint">{imageApp ? "The platform reads this version's image at its registry when you ask, and the change runs exactly that image once someone approves it." : "The update is a change: it runs once someone approves it."}</p>
      <div class="actions">
        <Button type="submit" disabled={!wanted || wanted === app.version || updating || asking}>Ask for the update</Button>
        <Button kind="plain" onclick={() => (nextVersion = null)}>Cancel</Button>
      </div>
    </form>
  </Drawer>
{/if}

{#if admin && editing}
  <Drawer title="Who can open {title}" subtitle="The new groups are a change: they apply once someone approves it." onclose={() => (editing = null)}>
    <div class="form">
      <fieldset class="picks">
        <legend class="vh">Groups</legend>
        {#each groups as g (g.name)}
          <label class="pick row" class:on={editing.includes(g.name)}>
            <input type="checkbox" checked={editing.includes(g.name)} onchange={() => toggle(g.name)} />
            <span>{g.name}</span><small>{plural(g.members.length, "member")}</small>
          </label>
        {:else}
          <p class="hint">There is no group yet.</p>
        {/each}
      </fieldset>
      <p class="hint">{editing.length ? "Only members of the ticked groups." : "No group ticked: everyone with an account of the cell."}</p>
      {#if note?.bad}<p class="fail" role="alert">{note.text}</p>{/if}
      <div class="actions">
        <Button onclick={saveAccess}>Propose</Button>
        <Button kind="plain" onclick={() => (editing = null)}>Cancel</Button>
      </div>
    </div>
  </Drawer>
{/if}

{#if admin && draft}
  <Drawer title="Ports of {title}" subtitle="Each port opens on the cell's address{address ? ` ${address}` : ''} and leads into the app. The new list is a change: it applies once someone approves it." onclose={() => (draft = null)}>
    <div class="form">
      {#if draft.length}
        <ul class="list drafted">
          {#each draft as p (p.name)}
            <li class="line">
              <span class="plug"><Tag mono>{proto(p)}</Tag><b class="num">{p.port}</b></span>
              <span class="txt">{p.name}<small>{p.description || leadsTo(p)}</small></span>
              {#if !declared.some((d) => same(d, p))}<Tag>New</Tag>{/if}
              <button class="x" aria-label="Close port {p.name}" onclick={() => (draft = draft!.filter((d) => d !== p))}><Icon name="x" size={14} stroke={2} /></button>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="hint">No port besides the web address.</p>
      {/if}

      <form class="add" onsubmit={addPort}>
        <h3>Add a port</h3>
        <div class="pair">
          <label class="field">Port <input class="mono" type="number" min="1" max="65535" required bind:value={adding.port} placeholder="7882" /></label>
          <span class="field">Protocol <Segmented label="Protocol" bind:value={adding.protocol} options={[["UDP", "UDP"], ["TCP", "TCP"]]} /></span>
        </div>
        <label class="field">Name <input class="mono" bind:value={adding.name} placeholder={suggested || "media"} pattern={"[a-z]([a-z0-9\\-]{0,13}[a-z0-9])?"} maxlength="15" autocomplete="off" spellcheck="false" /></label>
        <label class="field">What it is for <input bind:value={adding.description} maxlength="200" placeholder="Calls from browsers and phones" autocomplete="off" /></label>
        <details>
          <summary>The app listens on another port or service</summary>
          <div class="pair">
            <label class="field">Port in the app <input class="mono" type="number" min="1" max="65535" bind:value={adding.targetPort} placeholder={adding.port ? String(adding.port) : "same"} /></label>
            <label class="field">Service <input class="mono" bind:value={adding.service} placeholder="the web service" autocomplete="off" spellcheck="false" /></label>
          </div>
          <p class="hint">For an app of several services, such as a chart: the service whose pods take the port. It may read {"{{ .app.name }}"}.</p>
        </details>
        {#if candidate}
          <p class="route" aria-live="polite">
            <span>{address ?? "cell address"}<b>:{candidate.port}</b>/{proto(candidate).toLowerCase()}</span>
            <Icon name="arrow" size={13} stroke={2} />
            <span>{candidate.service ?? title}<b>:{candidate.targetPort ?? candidate.port}</b></span>
          </p>
        {/if}
        {#if clash}<p class="fail" role="alert">The list has {clash.name === candidate?.name ? `a port named ${clash.name}` : `${proto(clash)} ${clash.port}`} already.</p>{/if}
        <Button type="submit" kind="outline" disabled={!candidate || !!clash}><Icon name="plus" size={14} stroke={2} />Add to the list</Button>
      </form>

      {#if drafted}<p class="hint">This {drafted}. A firewall your provider runs in front of the machine must let new ports through as well.</p>{/if}
      {#if note?.bad}<p class="fail" role="alert">{note.text}</p>{/if}
      <div class="actions">
        <Button onclick={savePorts} disabled={!drafted || asking}>Propose</Button>
        <Button kind="plain" onclick={() => (draft = null)}>Cancel</Button>
      </div>
    </div>
  </Drawer>
{/if}

{#if admin && reachDraft}
  <Drawer title="What {title} reaches" subtitle="Besides websites, {title} reaches only what this list names. The new list is a change: it applies once an admin approves it." onclose={() => (reachDraft = null)}>
    <div class="form">
      {#if reachDraft.length}
        <ul class="list drafted">
          {#each reachRows(reachDraft, machineIPs, app.officeNames ?? []) as r (r.name + r.line)}
            <li class="line" class:refused={!!refused && r.entries.some((o) => o.address === refused)}>
              <span class="plug"><Icon name={r.office ? "building" : "globe"} size={15} stroke={2} /></span>
              <span class="txt">{r.name}<small>{r.line}</small></span>
              {#if isNew(r, outbound)}<Tag>New</Tag>{/if}
              <button class="x" aria-label="Stop reaching {r.name}" onclick={() => (reachDraft = reachDraft!.filter((o) => !r.entries.includes(o)))}><Icon name="x" size={14} stroke={2} /></button>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="hint">Websites only, on ports 80 and 443.</p>
      {/if}

      <form class="add" onsubmit={addDevice}>
        <h3>A device in your network</h3>
        <div class="kinds" role="group" aria-label="Kind of device">
          {#each picks as [label, name, port] (label)}
            <button type="button" class="chip" class:on={dev.port === port && dev.ports === "one"} onclick={() => ((dev.port = port), (dev.protocol = "TCP"), (dev.ports = "one"), dev.purpose || (dev.purpose = name))}>{label}<span class="mono">{port}</span></button>
          {/each}
        </div>
        <label class="field">What it is <input bind:value={dev.purpose} maxlength="200" placeholder="Office file server" autocomplete="off" required /></label>
        <label class="field">Address
          <input class="mono" bind:value={dev.address} oninput={() => (dev.address = dev.address.toLowerCase())} placeholder={ipv6 ? "192.168.1.20, fd00::20 or nas.office.lan" : "192.168.1.20 or nas.office.lan"} title={`An ${ipv6 ? "IPv4 or IPv6" : "IPv4"} address, a range such as 192.168.1.0/24, or a full name such as nas.office.lan`} autocomplete="off" spellcheck="false" required pattern={"\\d{1,3}(\\.\\d{1,3}){3}(/\\d{1,2})?|[0-9a-f]*:[0-9a-f:.]*(/\\d{1,3})?|([a-z0-9]([a-z0-9\\-]*[a-z0-9])?\\.)+[a-z][a-z0-9\\-]*"} />
          <small>Its address{ipv6 ? ", IPv4 or IPv6" : ""}, a range such as 192.168.1.0/24 for several devices, or its full name in your network's DNS, such as nas.office.lan: the app follows the name when its address changes. Never the cell's own machines{nodes.length ? ` (${nodes.map((n) => n.address).join(", ")}${ipv6 ? " and their IPv6 addresses" : ""})` : ""}, its internal network or link-local addresses.{ipv6 ? "" : " The cell's machines have no IPv6 address yet, so IPv6 addresses do not work here."}</small>
        </label>
        <span class="field">Ports <Segmented label="Ports" bind:value={dev.ports} options={[["one", "One port"], ["every", "Every port"]]} /></span>
        {#if dev.ports === "one"}
          <div class="pair">
            <label class="field">Port <input class="mono" type="number" min="1" max="65535" required bind:value={dev.port} placeholder="445" /></label>
            <span class="field">Protocol <Segmented label="Protocol" bind:value={dev.protocol} options={[["TCP", "TCP"], ["UDP", "UDP"]]} /></span>
          </div>
        {:else}
          <p class="hint">Every port and protocol, ping included: for a monitor that checks the devices. An admin approves it like any other.</p>
        {/if}
        {#if devEntry}
          <p class="route" aria-live="polite">
            <span>{title}</span>
            <Icon name="arrow" size={13} stroke={2} />
            <span>{devEntry.address}{#if devEntry.port}<b>:{devEntry.port}</b>/{(devEntry.protocol ?? "TCP").toLowerCase()}{:else}<b> every port</b>{/if}</span>
            <span class="muted">{devEntry.purpose}</span>
          </p>
        {/if}
        {#if devClash}<p class="fail" role="alert">The list has {devEntry?.address}{devEntry?.port ? ` on port ${devEntry.port}` : ""} already.</p>{/if}
        <Button type="submit" kind="outline" disabled={!devEntry || devClash}><Icon name="plus" size={14} stroke={2} />Add to the list</Button>
      </form>

      {#if reachDrafted}<p class="hint">This {reachDrafted}.</p>{/if}
      {#if note?.bad}<p class="fail" role="alert">{refused ? `${note.text.slice(16)}. Take it off the list and propose again.` : note.text}</p>{/if}
      <div class="actions">
        <Button onclick={saveReach} disabled={!reachDrafted || asking}>Propose</Button>
        <Button kind="plain" onclick={() => (reachDraft = null)}>Cancel</Button>
      </div>
    </div>
  </Drawer>
{/if}

{#if sources}
  <Drawer title="Which data {title} works on" subtitle="A copy from each database's last backup. An admin approves it; then the copy replaces what {title}'s database holds now." onclose={() => (sources = null)}>
    {#if sourcesFailed}<p class="fail" role="alert">{sourcesFailed}</p>{/if}
    {#if !sources.length}
      <p class="empty plain">No company database has a backup yet. Once an app with a database was backed up, it shows here.</p>
    {:else}
      <ul class="list">
        {#each sources as s (s.app)}
          <li class="port reach">
            <span class="plug"><Logo keys={[s.app]} icon="database" size={28} title={s.title} /></span>
            <span class="txt">{s.title}<small>{s.size}, as of {new Date(s.at).toLocaleString("en", { dateStyle: "medium", timeStyle: "short" })}</small>{#if !s.fits}<small class="over">No machine has room for it: free disk first.</small>{/if}</span>
            <Button size="sm" disabled={askingCopy || !s.fits} onclick={() => askCopy(s.app)}>Ask an admin</Button>
          </li>
        {/each}
      </ul>
    {/if}
  </Drawer>
{/if}

{#if admin && room}
  <Drawer title="More room for {title}" subtitle={`A volume or the database only grows: no rollback makes it smaller again. ${mine ? "It is your app: the new sizes apply at once." : "The new sizes are a change: they apply once someone approves it."}`} onclose={() => (room = null)}>
    <div class="form">
      {#each Object.keys(room) as k (k)}
        <label class="field">{k === "db" ? "Database" : `Volume ${k.slice(2)}`}, in GB
          <input class="mono" type="number" min={Math.ceil(roomWas(k))} max="10000" step="1" required bind:value={room[k]} />
          <small>Has {roomWas(k)} GB now.</small>
        </label>
      {/each}
      {#if grows.length}<p class="hint">Takes {grows.reduce((n, [k, v]) => n + v - roomWas(k), 0)} GB more of the cell's disk{copyOn ? ", twice with the second copy" : ""}.</p>{/if}
      {#if note?.bad}<p class="fail" role="alert">{note.text}</p>{/if}
      <div class="actions">
        <Button onclick={saveRoom} disabled={!grows.length || asking}>{mine ? "Grow it now" : "Propose"}</Button>
        <Button kind="plain" onclick={() => (room = null)}>Cancel</Button>
      </div>
    </div>
  </Drawer>
{/if}

<style>
  .data {
    display: grid;
    gap: 12px;
    justify-items: start;
    padding: 18px 20px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-panel);
    background: var(--color-surface);
  }
  .data p {
    margin: 0;
    max-width: 70ch;
  }
  small.over {
    white-space: normal;
    color: var(--color-warn-text);
  }
  .crumb {
    display: flex;
    gap: 8px;
    font-size: 13px;
    color: var(--color-muted);
  }
  .crumb a:hover,
  .crumb span:last-child {
    color: var(--color-ink);
  }

  /* The head: the app's face, the sentence of where it stands, its actions. */
  .hero {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: start;
    gap: 18px 22px;
    margin-top: 24px;
  }
  .who {
    min-width: 0;
  }
  .id {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 10px;
    margin: 4px 0 12px;
    font-size: 13px;
  }
  .name {
    font-size: 15px;
    font-weight: 500;
    color: var(--color-ink);
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    height: 22px;
    padding: 0 8px;
    border-radius: var(--radius-chip);
    background: var(--color-tile);
    color: var(--color-text);
    font-size: 11.5px;
  }
  a.chip:hover {
    color: var(--color-ink);
  }
  h1 {
    margin: 0;
    font-size: 44px;
    line-height: 1.05;
    font-weight: 500;
    letter-spacing: -0.035em;
    text-wrap: balance;
  }
  .acts {
    position: relative;
    display: flex;
    flex-wrap: wrap;
    justify-content: end;
    align-items: center;
    gap: 8px;
    margin-top: 4px;
  }
  .busy {
    font-size: 13px;
    color: var(--color-muted);
  }
  .open {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 40px;
    padding: 0 16px 0 18px;
    border-radius: var(--radius-tile);
    background: var(--color-ink);
    color: var(--color-on-ink);
    font-weight: 500;
    white-space: nowrap;
  }
  .open:hover {
    background: color-mix(in srgb, var(--color-ink) 88%, var(--color-bg));
  }
  .more {
    display: grid;
    place-items: center;
    width: 34px;
    height: 34px;
    border: 0;
    border-radius: var(--radius-control);
    background: var(--color-surface);
    box-shadow: inset 0 0 0 1px var(--color-line);
    color: var(--color-text);
    anchor-name: --app-more;
  }
  .more:hover {
    background: var(--color-hover);
    color: var(--color-ink);
  }
  /* The menu of rare actions, under its button, on the top layer. */
  .menu {
    position-anchor: --app-more;
    position-area: bottom span-left;
    position-try-fallbacks: flip-inline, flip-block, flip-block flip-inline;
    width: 300px;
    margin: 6px 0;
    padding: 6px;
    border: 0;
    border-radius: var(--radius-box);
    background: var(--color-surface);
    box-shadow: var(--shadow-menu);
    color: var(--color-ink);
  }
  @supports not (anchor-name: --a) {
    .menu {
      inset: 120px 24px auto auto;
    }
  }
  .item {
    display: flex;
    align-items: flex-start;
    gap: 10px;
    width: 100%;
    padding: 9px 10px;
    border: 0;
    border-radius: var(--radius-control);
    background: none;
    color: var(--color-ink);
    font-size: 13.5px;
    text-align: left;
  }
  .item :global(svg) {
    margin-top: 2px;
    color: var(--color-muted);
  }
  .item:hover {
    background: var(--color-hover);
  }
  .item small {
    display: block;
    font-size: 12px;
    color: var(--color-muted);
  }
  .item.danger,
  .item.danger :global(svg) {
    color: var(--color-warn-ink);
  }
  .menu hr {
    margin: 6px 4px;
    border: 0;
    border-top: 1px solid var(--color-hairline);
  }
  .ask {
    display: grid;
    gap: 10px;
    padding: 10px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    box-shadow: inset 0 0 0 1px var(--color-line);
  }
  .ask.danger {
    background: var(--color-warn-bg);
    box-shadow: inset 0 0 0 1px var(--color-warn-edge);
  }
  .ask p {
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .ask.danger p {
    color: var(--color-warn-text);
  }

  .composer {
    margin-top: 36px;
  }
  .note {
    margin: 16px 0 0;
    padding: 10px 14px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
  }
  .note .go,
  .fail .go {
    margin-left: 8px;
  }
  .trouble {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    gap: 14px;
    margin-top: 32px;
    padding: 16px 20px;
    border-radius: var(--radius-panel);
    background: var(--color-warn-bg);
    border: 1px solid var(--color-warn-edge);
    color: var(--color-warn-text);
  }
  .trouble.calm {
    background: var(--color-surface);
    border-color: var(--color-line);
    color: var(--color-text);
  }
  .trouble > div {
    flex: 1 1 300px;
  }
  .wish-acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .trouble h2 {
    margin: 0 0 4px;
    font-size: 15px;
    font-weight: 500;
    color: var(--color-ink);
  }
  .trouble p {
    margin: 0;
  }

  .facts {
    display: flex;
    flex-wrap: wrap;
    margin-top: 36px;
    border-radius: var(--radius-hero);
    background: var(--color-surface);
    border: 1px solid var(--color-line);
    overflow: hidden;
  }
  .fact {
    flex: 1 1 260px;
    max-width: 100%;
    display: flex;
    flex-direction: column;
    padding: 22px 24px 18px;
    box-shadow: -1px 0 0 var(--color-hairline);
  }
  .fact h2 {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    font-size: 13.5px;
    font-weight: 500;
    color: var(--color-text);
  }
  .big {
    margin-top: 8px;
    font-size: 48px;
    line-height: 1.05;
    letter-spacing: -0.045em;
    font-variant-numeric: tabular-nums;
    overflow-wrap: anywhere;
  }
  .sub {
    flex: 1;
    margin-top: 6px;
    font-size: 13px;
    color: var(--color-text);
  }
  .checked {
    margin-top: 8px;
  }
  .pinned {
    display: flex;
    align-items: center;
    gap: 6px;
    margin-top: 8px;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .pinned .mono {
    color: var(--color-ink);
  }
  .more-links {
    display: flex;
    align-items: center;
    gap: 16px;
    margin-top: 16px;
    font-size: 13px;
    color: var(--color-text);
  }
  .more-links a:hover {
    color: var(--color-ink);
  }
  .from {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  /* What runs on the left, the record on the right. */
  .main {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(300px, 380px);
    gap: 0 40px;
    align-items: start;
  }
  .main.solo {
    grid-template-columns: minmax(0, 1fr);
  }
  .solo .side {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 0 40px;
    align-items: start;
  }
  .solo .side > :last-child {
    grid-column: 1 / -1;
  }
  .history {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(220px, 100%), 1fr));
    gap: 14px 28px;
    margin-bottom: 14px;
    padding: 18px 20px;
    border-radius: var(--radius-panel);
    background: var(--color-surface);
    border: 1px solid var(--color-line);
  }
  .cards {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(280px, 100%), 1fr));
    gap: 12px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .quiet-note {
    margin: 0 0 12px;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .quiet-note.tip {
    margin: 10px 0 0;
  }
  .quiet-note.cert {
    display: flex;
    gap: 6px;
    align-items: baseline;
  }
  .line {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    min-height: 54px;
    padding: 8px 18px;
  }
  .txt {
    flex: 1 1 140px;
    min-width: 0;
  }
  .txt small {
    display: block;
    font-size: 12px;
    color: var(--color-muted);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .txt small.wrap {
    white-space: normal;
  }
  .empty.plain {
    padding: 0;
  }
  .access {
    display: grid;
    gap: 12px;
    justify-items: start;
    padding: 16px 18px;
    border-radius: var(--radius-panel);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0;
  }
  /* The second copy: two machines side by side, the second one filled once copied. */
  .copy {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 10px 18px;
    padding: 14px 18px 14px 15px;
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-line);
    border-left: 3px solid var(--color-line-strong);
    background: var(--color-surface);
  }
  .copy.on {
    border-left-color: var(--color-ok);
  }
  .copy .txt {
    font-size: 13.5px;
    color: var(--color-text);
  }
  .disks {
    display: inline-flex;
    gap: 6px;
  }
  .disk {
    width: 22px;
    height: 30px;
    border-radius: 5px;
    border: 1.5px dashed var(--color-muted);
  }
  .disk.held {
    border: 1.5px solid var(--color-ink);
    background: var(--color-ink);
  }
  .disk.making {
    border: 1.5px solid var(--color-ink);
    background: repeating-linear-gradient(135deg, var(--color-ink) 0 3px, transparent 3px 7px);
  }
  .copy-act {
    grid-column: 2 / -1;
    display: grid;
    gap: 8px;
    justify-items: start;
  }
  .cost {
    margin: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  /* How a call reaches the app: callers, the call server, the app. */
  .callmap {
    display: grid;
    grid-template-columns: auto minmax(110px, 1fr) auto minmax(70px, 1fr) auto;
    align-items: center;
    gap: 0 10px;
    margin: 0 0 12px;
    padding: 16px 18px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-card, 12px);
    background: var(--color-surface);
  }
  .cnode {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .cnode.hub {
    padding: 8px 12px;
    border: 1px solid var(--color-line-strong);
    border-radius: var(--radius-control);
  }
  .cicon {
    display: inline-grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: var(--radius-control);
    background: var(--color-bg, transparent);
    color: var(--color-ink);
  }
  .cname {
    display: grid;
    font-size: 13.5px;
    font-weight: 600;
    color: var(--color-ink);
  }
  .cname small {
    font-weight: 400;
    font-size: 12px;
    color: var(--color-muted);
  }
  .cline {
    position: relative;
    display: grid;
    justify-items: center;
    height: 28px;
    border-bottom: 2px solid var(--color-ok);
  }
  .cline small {
    font-family: var(--font-mono);
    font-size: 11px;
    color: var(--color-muted);
    white-space: nowrap;
  }
  .callmap.warn .cline.cut {
    border-bottom: 2px dashed var(--color-warn-edge);
  }
  .callnote {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 10px 0 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .callnote.warn {
    color: var(--color-warn-text);
  }
  .calls-raw {
    margin-top: 10px;
  }
  @media (max-width: 900px) {
    .callmap {
      grid-template-columns: 1fr;
      gap: 6px;
    }
    .cline {
      height: 22px;
      width: 0;
      justify-self: start;
      margin-left: 14px;
      border-bottom: 0;
      border-left: 2px solid var(--color-ok);
    }
    .callmap.warn .cline.cut {
      border-bottom: 0;
      border-left: 2px dashed var(--color-warn-edge);
    }
    .cline small {
      position: absolute;
      left: 12px;
      top: 3px;
    }
  }
  /* A port: its number on the cell's address, where it leads, how it stands. */
  .port {
    display: grid;
    grid-template-columns: minmax(150px, auto) minmax(0, 1fr) auto;
    align-items: center;
    gap: 6px 18px;
    padding: 12px 18px 12px 15px;
    border-left: 3px solid transparent;
  }
  .port.ok {
    border-left-color: var(--color-ok);
  }
  .port.warn {
    border-left-color: var(--color-warn-edge);
    background: color-mix(in srgb, var(--color-warn-bg) 45%, transparent);
  }
  .plug {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    color: var(--color-muted);
  }
  .num {
    font-family: var(--font-mono);
    font-size: 20px;
    font-weight: 600;
    letter-spacing: -0.02em;
    font-variant-numeric: tabular-nums;
    color: var(--color-ink);
  }
  .num.inner {
    font-size: 14px;
    font-weight: 500;
    color: var(--color-text);
  }
  .closing .num {
    color: var(--color-muted);
    text-decoration: line-through;
  }
  .where {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    justify-self: end;
  }
  .addr {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 26px;
    padding: 0 10px;
    border: 1px solid var(--color-line);
    border-radius: var(--radius-chip);
    background: var(--color-surface);
    color: var(--color-ink);
    font-family: var(--font-mono);
    font-size: 12.5px;
    cursor: copy;
  }
  .addr:hover {
    border-color: var(--color-line-strong);
  }
  .why {
    grid-column: 2 / -1;
    margin: 0;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .why::first-letter {
    text-transform: uppercase;
  }
  .warn .why {
    color: var(--color-warn-text);
  }
  .raw {
    grid-column: 2 / -1;
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .raw summary {
    cursor: pointer;
    width: max-content;
  }
  .raw dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 2px 12px;
    margin: 6px 0 0;
  }
  .raw dd {
    margin: 0;
    font-family: var(--font-mono);
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .muted {
    color: var(--color-muted);
  }
  .x {
    display: inline-grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border: 0;
    border-radius: var(--radius-control);
    background: none;
    color: var(--color-muted);
  }
  .x:hover {
    background: var(--color-hover);
    color: var(--color-ink);
  }
  .drafted,
  .add {
    justify-self: stretch;
  }
  .add {
    display: grid;
    gap: 12px;
    padding: 16px 18px;
    border: 1px dashed var(--color-line-strong);
    border-radius: var(--radius-panel);
  }
  .add h3 {
    margin: 0;
    font-size: 14px;
    font-weight: 500;
  }
  .add > :global(.btn) {
    justify-self: start;
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: start;
    gap: 12px;
  }
  summary {
    font-size: 13px;
    color: var(--color-text);
    cursor: pointer;
  }
  details[open] summary {
    margin-bottom: 12px;
  }
  details .hint {
    margin-top: 10px;
  }
  .route {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin: 0;
    padding: 12px 14px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    font-family: var(--font-mono);
    font-size: 13px;
    color: var(--color-text);
  }
  .route b {
    font-weight: 600;
    color: var(--color-ink);
  }
  /* What the app reaches: an icon, the name a person gave it, its address. */
  .port.reach {
    grid-template-columns: 32px minmax(0, 1fr) auto;
  }
  /* A need of the app: its reason reads in full. */
  .port.need {
    grid-template-columns: 24px minmax(0, 1fr) auto;
  }
  .need .txt small {
    white-space: normal;
  }
  @media (max-width: 560px) {
    .port.need {
      grid-template-columns: 24px minmax(0, 1fr);
    }
    .need .where {
      grid-column: 2;
      justify-self: start;
      flex-wrap: wrap;
    }
  }
  /* A model the app calls: what answers its name and what it used. */
  .ai .use {
    font-size: 12.5px;
    color: var(--color-muted);
    font-variant-numeric: tabular-nums;
  }
  .ai .txt small {
    white-space: normal;
  }
  .ai .asked {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    margin-top: 4px;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .ai .swap {
    grid-column: 2 / -1;
    gap: 8px;
    max-width: 520px;
  }
  .swap .pick small {
    font-size: 12px;
    color: var(--color-muted);
  }
  .swap .row {
    display: inline-flex;
    gap: 8px;
  }
  @media (max-width: 640px) {
    .ai .where {
      grid-column: 2 / -1;
      justify-self: start;
      flex-wrap: wrap;
    }
  }
  .reach .plug {
    display: inline-grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
  }
  .reach.office .plug {
    color: var(--color-ink);
  }
  /* It starts with the device's name, which keeps its case. */
  .reach .why::first-letter {
    text-transform: none;
  }
  .drafted .refused {
    box-shadow: inset 3px 0 0 var(--color-warn-edge);
    background: color-mix(in srgb, var(--color-warn-bg) 45%, transparent);
  }
  .reach.asked .plug {
    color: var(--color-muted);
    background: none;
    border: 1px dashed var(--color-line-strong);
  }
  .kinds {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .kinds .chip {
    height: 28px;
    border: 1px solid var(--color-line);
    font-size: 12.5px;
    cursor: pointer;
  }
  .kinds .chip:hover {
    border-color: var(--color-line-strong);
  }
  .kinds .chip .mono {
    margin-left: 6px;
    color: var(--color-muted);
  }
  .kinds .chip.on {
    border-color: var(--color-ink);
    color: var(--color-ink);
  }
  @media (max-width: 640px) {
    .port.reach {
      grid-template-columns: 32px minmax(0, 1fr) auto;
    }
    .port.reach .raw {
      grid-column: 2 / -1;
    }
    .port.reach .txt {
      grid-row: auto;
      grid-column: 2;
    }
    .port.reach .where {
      grid-row: auto;
      grid-column: 2 / -1;
    }
    .port {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    .port .txt {
      grid-row: 2;
      grid-column: 1 / -1;
    }
    .port .where {
      grid-row: 3;
      grid-column: 1 / -1;
      justify-self: start;
    }
    .why {
      grid-column: 1 / -1;
    }
    .port.reach .why {
      grid-column: 2;
    }
  }
  .hint {
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  p.hint.sec {
    margin-top: 48px;
  }
  .sure {
    display: inline-flex;
    gap: 6px;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .form {
    display: grid;
    gap: 14px;
    justify-items: start;
  }
  .form .field {
    justify-self: stretch;
  }
  .picks {
    display: grid;
    justify-self: stretch;
    margin: 0;
    padding: 0;
    border: 0;
  }
  .pick {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 12px;
    border-radius: var(--radius-control);
    cursor: pointer;
  }
  .pick span {
    flex: 1;
  }
  .pick.on {
    background: var(--color-agent-wash);
  }
  .pick input {
    margin: 0;
    accent-color: var(--color-agent);
  }
  @media (max-width: 1020px) {
    .main {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 860px) {
    .hero {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .acts {
      grid-column: 1 / -1;
      justify-content: start;
    }
    h1 {
      font-size: 34px;
    }
    .solo .side {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  .block-note {
    margin: 0 0 24px;
    color: var(--color-text);
  }
  /* What it goes without (E-444): a fact, not a fault, so no warn color. */
  .goes-without {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 8px;
    margin: 16px 0 0;
    font-size: 13px;
  }
  .gw-label {
    color: var(--color-muted);
  }
  .gw {
    display: inline-flex;
    align-items: center;
    min-height: 26px;
    padding: 0 10px;
    border: 1px dashed var(--color-line-strong);
    border-radius: var(--radius-chip);
    color: var(--color-text);
  }
  .gw:hover {
    border-style: solid;
    color: var(--color-ink);
  }
</style>
