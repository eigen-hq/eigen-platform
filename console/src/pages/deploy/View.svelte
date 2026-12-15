<script lang="ts">
  // One deploy (E-186, E-410), as the design draws an app: one sentence on
  // where it stands; what waits for the person as to-dos (its start, the
  // look before the install, credentials, a question, a malicious package,
  // a failure and the ways on); the app with its phases as connected
  // stations, each opening what happened in it; the packer's conversation
  // while it prepares; and what is inside, each part one click deeper down
  // to every variable and file. Credentials go one way: the page sends
  // them and keeps nothing; the API never returns them (E-103).
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { grants, type Change } from "../../lib/change";
  import { page as projectPage, repo as repoOf } from "../../lib/adapted";
  import { addNote, again, andList, ended, failure, focus, given, made, missing, outside, ownUpdate, phases, serviceGroups, startable, takesCredentials, uploadProblem, UPDATES, type AppService, type Deploy, type PhaseKey } from "../../lib/deploy";
  import type { Entry } from "../../lib/files";
  import { imageKey, logoKeys, mark, sourceMark } from "../../lib/logos";
  import { badPackages } from "../../lib/malware";
  import { newest, STALE } from "../../lib/newest";
  import { itemPath } from "../../lib/route";
  import type { Task } from "../../lib/task";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import Mark from "../../lib/ui/Mark.svelte";
  import { ask } from "../../shell/ask.svelte";
  import AppIcon, { type AppState } from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Talk from "../../ds/talk/Talk.svelte";
  import Asks from "./Asks.svelte";
  import Failed from "./Failed.svelte";
  import Gets from "./Gets.svelte";
  import Here from "./Here.svelte";
  import Inside from "./Inside.svelte";
  import Limits from "./Limits.svelte";
  import Phases from "./Phases.svelte";
  import Setup from "./Setup.svelte";
  import Stopped from "./Stopped.svelte";
  import Todo from "./Todo.svelte";
  import { bare, span, imageName } from "./words";

  let { name, me = "", onnavigate }: { name: string; me?: string; onnavigate: (href: string) => void } = $props();
  let d = $state<Deploy | null>(null);
  let failed = $state<unknown>(null);
  let busy = $state(false);
  let note = $state<{ text: string; error?: unknown } | null>(null);

  const path = () => ({ params: { path: { name } } });

  const guard = newest();
  async function load() {
    try {
      const answer = await guard(api.GET("/v0/deploys/{name}", path()));
      if (answer === STALE) return;
      d = must(answer);
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  // Quickly while it moves; slowly once it ended (an approval or a run
  // again still shows up).
  const live = $derived(!d || !ended(d));
  $effect(() => {
    load();
    const t = setInterval(load, live ? 3000 : 15000);
    return () => clearInterval(t);
  });

  // Runs an action, then reads the deploy again.
  async function act(what: () => Promise<unknown>, done?: string) {
    busy = true;
    note = null;
    try {
      await what();
      if (done) note = { text: done };
      await load();
    } catch (e) {
      note = { text: "", error: e };
    } finally {
      busy = false;
    }
  }

  // Agent first (E-355): a person's own deploy, freshly read, prepares by
  // itself for the company under the proposed name; Install is their one
  // look at what it prepared. One that does not start (a name taken, no
  // port found) shows the setup instead.
  const PREPARES = new Set(["git", "upload", "image", "compose", "manifest", "catalog"]);
  let preparing = false;
  let prepareProblem = $state<unknown>(null);
  // Stopped at packages known as malicious (E-463): nothing starts.
  const bad = $derived(d && !ended(d) ? (d.malware?.open ?? 0) : 0);
  const prepares = $derived(!!d && startable(d) && !bad && !prepareProblem && d.requester.name === me && PREPARES.has(d.input.kind) && Date.now() - Date.parse(d.createdAt) < 15 * 60_000);
  $effect(() => {
    if (!d || !prepares || preparing) return;
    preparing = true;
    const body = { name: d.proposedName || d.name, mode: "company" as const };
    api
      .POST("/v0/deploys/{name}/start", { ...path(), body })
      .then((r) => {
        must(r);
        return load();
      })
      .catch((e: unknown) => (prepareProblem = e));
  });

  // The source's tree, once per deploy: the sections count and map it,
  // the files sheet shows it.
  let tree = $state<{ key: string; files: Entry[]; truncated: boolean } | null>(null);
  let treeFailed = $state<unknown>(null);
  const treeKey = $derived(d?.source ? `${d.name}@${d.source}` : "");
  let treeTry = $state(0);
  $effect(() => {
    const key = treeKey;
    void treeTry;
    if (!key || tree?.key === key) return;
    let gone = false;
    api
      .GET("/v0/deploys/{name}/tree", path())
      .then((r) => {
        if (gone) return;
        const t = must(r);
        tree = { key, files: t.files, truncated: !!t.truncated };
        treeFailed = null;
      })
      .catch((e: unknown) => !gone && (treeFailed = e));
    return () => {
      gone = true;
    };
  });
  // The files the platform read, from the top of the source.
  const used = $derived(new Map((d?.detected?.scan?.files ?? []).map((f) => [[d?.input.path, f.path].filter(Boolean).join("/"), f.kind] as const)));

  // The packer's task, for a failure's cause and options.
  let packer = $state<Task | null>(null);
  const packerKey = $derived(d?.stage === "Failed" && d.task ? d.task : "");
  $effect(() => {
    const t = packerKey;
    if (!t) return;
    let gone = false;
    api
      .GET("/v0/tasks/{name}", { params: { path: { name: t } } })
      .then((r) => !gone && (packer = must(r)))
      .catch((e: unknown) => !gone && (note = { text: "", error: e }));
    return () => {
      gone = true;
    };
  });

  // The phases; a click opens one.
  const steps = $derived(d ? phases(d) : []);
  let opened = $state<PhaseKey | null>(null);
  const shown = $derived(steps.find((p) => p.key === opened));
  const toWork = () => document.getElementById("work")?.scrollIntoView({ behavior: "smooth", block: "start" });

  // What the app gets, as the approval says it (E-222): read from the
  // change the install approves.
  let adjusting = $state(false);
  let approving = $state<Change | null>(null);
  const changeKey = $derived(d?.stage === "WaitingForApproval" && d.change ? d.change : "");
  $effect(() => {
    const c = changeKey;
    approving = null;
    if (!c) return;
    let gone = false;
    api
      .GET("/v0/changes/{name}", { params: { path: { name: c } } })
      .then((r) => !gone && (approving = must(r)))
      .catch((e: unknown) => !gone && (note = { text: "", error: e }));
    return () => {
      gone = true;
    };
  });
  function install() {
    const change = d?.change;
    if (!change) return;
    // The approval names the app's revision the change was made for: none
    // for an install, the running app's for an update.
    const at = { params: { path: { name: change } } };
    act(async () => {
      const revision = must(await api.GET("/v0/changes/{name}", at)).revision ?? "";
      must(await api.POST("/v0/changes/{name}/approve", { ...at, body: { revision } }));
    });
  }
  function adjust(body: components["schemas"]["DeployStartRequest"]) {
    act(async () => {
      const next = must(await api.POST("/v0/deploys/{name}/adjust", { ...path(), body }));
      // The same deploy: nothing changed, it stays ready to install.
      if (next.name === d?.name) adjusting = false;
      else onnavigate(itemPath("/deploys", next.name));
    });
  }

  // Credentials: only the filled fields go, and the fields empty after.
  let values = $state<Record<string, string>>({});
  const filled = $derived(Object.fromEntries(Object.entries(values).filter(([, v]) => v)));
  function enter(e: SubmitEvent) {
    e.preventDefault();
    if (!Object.keys(filled).length) return;
    const sent = filled;
    act(async () => {
      must(await api.PUT("/v0/deploys/{name}/credentials", { ...path(), body: { values: sent } }));
      values = {};
    }, "Saved in the cell. Nobody sees them again, not even here.");
  }

  // A manifest written by a person, when the platform could not make one.
  let writing = $state(false);
  let yaml = $state("");
  function give(e: SubmitEvent) {
    e.preventDefault();
    act(async () => {
      must(await api.PUT("/v0/deploys/{name}/manifest", { ...path(), body: { manifestYaml: yaml, reason: "manifest written in the console" } }));
      yaml = "";
      writing = false;
    });
  }

  // Run again: read anew (with a note for the packer, E-411), with a new
  // version of the file, or new files.
  let rerun = $state(false);
  let text = $state("");
  let archive = $state<File | null>(null);
  // The folder of the app in the archive: a new release may name it anew.
  let folder = $state("");
  // A Git deploy may take another branch, tag or commit (E-363).
  let ref = $state("");
  const archiveProblem = $derived(archive ? uploadProblem(archive) : "");
  function runAgain(packerNote = "") {
    if (!d) return;
    const kind = again(d);
    const body: components["schemas"]["DeployAgainRequest"] = {
      ...(kind === "text" && text ? { text } : {}),
      ...(d.input.kind === "git" && rerun && ref.trim() !== (d.input.ref ?? "") ? { ref: ref.trim() } : {}),
      ...(packerNote ? { note: packerNote } : {}),
    };
    act(async () => {
      const next =
        kind === "files" && archive
          ? must(await api.POST("/v0/deploys/upload", { params: { query: { file: archive.name, again: name, path: folder.trim() } }, body: "", bodySerializer: () => archive, headers: { "Content-Type": "application/octet-stream" } }))
          : must(await api.POST("/v0/deploys/{name}/again", { ...path(), body }));
      onnavigate(itemPath("/deploys", next.name));
    });
  }
  const cancel = () => act(async () => must(await api.POST("/v0/deploys/{name}/cancel", path())));
  function openRerun() {
    if (!d) return;
    ref = d.input.ref ?? "";
    text = d.input.text ?? "";
    archive = null;
    folder = d.input.path ?? "";
    rerun = true;
  }
  // A left-out service, added (E-414): before the install the packer
  // prepares it again with a note (adjust), after it the deploy runs again
  // with one; nothing changes until someone installs it. Elsewhere only
  // asking is offered.
  const adds = $derived.by(() => {
    if (!d?.start || d.cancelled) return "";
    if (d.stage === "WaitingForApproval" && !d.start.follows && !d.start.appUID) return "adjust";
    const kind = again(d);
    return kind === "read" || kind === "text" ? "again" : "";
  });
  function addService(s: AppService, helpers: AppService[]) {
    if (!d?.start) return;
    const st = d.start;
    const n = addNote(s, helpers);
    if (adds === "again") return runAgain(n);
    act(async () => {
      const next = must(await api.POST("/v0/deploys/{name}/adjust", { ...path(), body: { name: st.name, mode: st.mode, ...(st.port ? { port: st.port } : {}), note: n } }));
      onnavigate(itemPath("/deploys", next.name));
    });
  }
  let inside = $state<Inside>();
  const sg = $derived(serviceGroups(d?.services));

  // The sandbox of own apps cannot run it (E-490): its image runs as it is
  // for the company, once an admin installs it there.
  function toCompany() {
    const app = d?.start?.name;
    if (app) act(async () => onnavigate(itemPath("/deploys", made(must(await api.POST("/v0/deploys", { body: { kind: "app", app } }))).name)));
  }
  // Ops looks into a failure as an ask task of its own.
  function askOps() {
    if (!d) return;
    const x = d;
    act(async () => {
      const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", input: `Deploy ${x.name} of app ${title} failed: ${x.summary} Find out why and what I can do.` } }));
      onnavigate(itemPath("/agents", t.name));
    });
  }

  const title = $derived(d ? (d.start?.name ?? d.proposedName ?? d.name) : name);
  const domain = location.hostname.startsWith("console.") ? location.hostname.slice("console.".length) : "";
  const at = $derived(d ? (d.history.at(-1)?.at ?? d.createdAt) : "");
  const failedPhase = $derived(steps.find((p) => p.state === "failed"));
  // An update of an app that keeps the company's changes (E-497).
  const own = $derived(!!d && ownUpdate(d));
  const takes = $derived(d?.adapts?.take ? d.adapts.take.slice(0, 20) : "");
  const asksYou = $derived(!!d && d.stage === "WaitingForYou" && !bad && !!d.asks?.length);
  const questions = $derived(!!d && d.stage === "WaitingForYou" && !bad && !!d.task && !!d.question && !missing(d).length && !d.asks?.length);
  const credsDue = $derived(!!d && takesCredentials(d) && !bad && (missing(d).length > 0 || d.stage === "WaitingForYou"));
  const approval = $derived(!!d && d.stage === "WaitingForApproval" && !!d.change && !adjusting);
  const working = $derived(!!d && !bad && (prepares || ["Queued", "Reading", "Build", "Start", "Try", "Check"].includes(d.stage) || (d.stage === "Understood" && !!d.start)));

  // The page's one sentence, in the person's words, and the line under it.
  const head = $derived.by((): { title: string; sub: string; acting?: boolean; dot?: "" | "warn" | "bad" } => {
    if (!d) return { title: "" , sub: "" };
    if (bad) return { title: `${title} brings something malicious.`, sub: `I stopped it before anything ran: it brings ${badPackages(bad)}.`, dot: "bad" };
    if (prepares) return { title: `I am preparing ${title}.`, sub: "I start it and read what it needs. You see what it gets before anything is installed.", acting: true };
    switch (d.stage) {
      case "Queued":
      case "Reading":
        return { title: `${title} is on its way.`, sub: "I fetch what you gave and read it. Nothing runs yet.", acting: true };
      case "Understood":
        return d.start ? { title: `I am starting ${title}.`, sub: "In a moment I prepare it to run.", acting: true } : { title: `I have read ${title}.`, sub: "Name it and say who it is for, then I prepare it.", dot: "bad" };
      case "Build":
        return { title: d.task ? `I am preparing ${title}.` : `The cell builds ${title}.`, sub: "I write how it runs and build it. You see what it gets before anything is installed.", acting: true };
      case "WaitingForYou":
        return missing(d).length
          ? { title: `${title} needs ${missing(d).length === 1 ? "a value" : `${missing(d).length} values`} only you know.`, sub: "Enter them below. They go straight into the cell.", dot: "bad" }
          : d.asks?.length
            ? { title: `${title} wants to reach outside.`, sub: "It runs only once you say yes or no.", dot: "bad" }
            : { title: "I have a question for you.", sub: d.question || "Answer it in my conversation below.", dot: "bad" };
      case "WaitingForApproval":
        return own
          ? { title: takes ? `${takes} with your changes is ready.` : "Your changed copy is ready.", sub: "Look at what it brings, then take it.", dot: "bad" }
          : { title: `${title} is ready to install.`, sub: "Look at what it gets, then install it.", dot: "bad" };
      case "Start":
        return { title: own ? `I am updating ${title}.` : `I am installing ${title}.`, sub: "I took a snapshot first and roll back by myself if it does not start.", acting: true };
      case "Try":
        return { title: `I am trying ${title} on a copy.`, sub: "Nobody sees the copy, and it reaches nothing outside.", acting: true };
      case "Check":
        return { title: `I am checking that ${title} answers.`, sub: "Once it does, it runs for everyone it is for.", acting: true };
      case "Ready":
        return { title: `${title} runs.`, sub: d.url ? `At ${bare(d.url)}. Backups, updates and repairs are mine from here.` : "Backups, updates and repairs are mine from here.", dot: "" };
      case "Failed":
        return { title: d.fit && d.fit.result !== "Fits" ? `${failure(d, failedPhase)}.` : `I could not ${VERB[failedPhase?.key ?? ""] ?? "set up"} ${title}.`, sub: own ? "Nothing changed: the app runs as before." : "Nothing of it runs. Below is why, and what you can do.", dot: "bad" };
      case "Cancelled":
        return { title: `${title} was cancelled.`, sub: `Nothing of it runs, since ${ago(at)}.`, dot: "" };
    }
  });
  // The app's tile and its state.
  const heroMark = $derived(d ? mark([...logoKeys({ name: title }), d.input.kind === "image" && d.input.url ? imageKey(d.input.url) : "", d.input.catalog ?? ""].filter(Boolean)) : undefined);
  const tileState = $derived<AppState>(!d ? "" : bad || d.stage === "Failed" || d.stage === "WaitingForYou" || d.stage === "WaitingForApproval" || (startable(d) && !prepares) ? "need" : d.stage === "Ready" ? "" : d.stage === "Cancelled" ? "sleep" : "new");
  const src = $derived(d ? sourceMark(d.input.kind, d.input.url) : undefined);
  const repo = $derived(d?.input.kind === "git" ? (d.input.url ?? "").replace(/^https?:\/\/[^/]+\//, "").replace(/\.git$/, "") : "");
  // A phase's time: how long it ran, from its first entry to the next phase's.
  function lasted(k: PhaseKey) {
    const p = steps.find((x) => x.key === k);
    const first = p?.entries[0]?.at;
    if (!first || !d || k === "run") return "";
    const after = d.history.find((h) => Date.parse(h.at) > Date.parse(p!.entries.at(-1)!.at) && !p!.entries.includes(h))?.at;
    return span((after ? Date.parse(after) : p!.state === "live" || p!.state === "you" ? Date.now() : Date.parse(p!.entries.at(-1)!.at)) - Date.parse(first));
  }
  const stageWord: Record<string, string> = { Queued: "Queued", Reading: "Fetching", Understood: "Understood", Build: "Preparing", WaitingForYou: "Waits for you", WaitingForApproval: "Ready to install", Start: "Installing", Try: "Trying it on a copy", Check: "Checking", Ready: "Running", Failed: "Failed", Cancelled: "Cancelled" };
  const word = (stage: string) => (own && UPDATES[stage]) || stageWord[stage] || stage;
  const PHASE_STATE: Record<string, string> = { done: "Done", live: "Now", you: "Waits for you", failed: "Failed", stopped: "Cancelled", todo: "To come", skipped: "Not needed" };
  const isKind = (k: string) => ({ compose: "A Compose file", dockerfile: "A Dockerfile", image: "A finished image", manifest: "An App manifest", language: "Source code without a Dockerfile" })[k] ?? k;
  const latest = $derived(d?.history.at(-1));
  const VERB: Record<string, string> = { read: "fetch", understand: "read", prepare: "prepare", try: "try", install: "install", check: "start", run: "keep running" };
  // Something to show of what is inside.
  const inside_ = $derived(!!d && (!!d.detected?.scan?.services?.length || !!d.source || !!d.detected?.scan?.variables?.length || !!d.found || !!d.purpose));
</script>

{#snippet flag()}
  {#if d}
    {#if working}<span class="cflag warn"><i></i><span class="agentv">{d.task && (d.stage === "Build" || prepares) ? "The packer works on it" : "The agent sets it up"}</span></span>
    {:else if tileState === "need"}<span class="cflag bad"><i></i><span>{bad ? "Stopped" : d.stage === "Failed" ? "Failed" : "Waits for you"}</span></span>
    {:else if d.stage === "Ready"}<span class="zs"><i class="ok"></i><span>Runs</span></span>
    {:else}<span class="zs"><i></i><span>{word(d.stage)}</span></span>{/if}
  {/if}
{/snippet}

{#if !d && failed}
  <Head title="This deploy did not open." />
  <div class="dwrap dtop"><Failure error={failed} doing="reading the deploy {name}" onretry={load} /></div>
{:else if !d}
  <Head title="Opening the deploy …" />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} dot={head.dot} about="the deploy of {title}" />

  <div class="dwrap dtop stack">
  {#if note?.error || prepareProblem || (failed && d)}
      {#if note?.error}<Failure error={note.error} doing="this step" onretry={() => (note = null)} />{/if}
      {#if prepareProblem}<Failure error={prepareProblem} doing="preparing {title} by itself; set it up below" />{/if}
      {#if failed}<Failure error={failed} doing="reading the deploy again" onretry={load} />{/if}
  {/if}

  <!-- What waits for the person, first. -->
    {#if d.malware && !ended(d)}
      {@const m = d.malware}
      {#if m.open || m.replacement || m.decision}
        <Stopped
          {d}
          check={m}
          {busy}
          onreplace={() => act(async () => must(await api.POST("/v0/deploys/{name}/malware/replace", path())))}
          onaccept={(body) => act(async () => must(await api.POST("/v0/deploys/{name}/malware/accept", { ...path(), body })))}
          onfile={d.source && inside ? (p) => inside?.showFile(p) : undefined}
          onwork={() => onnavigate(itemPath("/agents", m.replacement!.task))}
          oncancel={cancel}
        />
      {/if}
    {/if}
    {#if d.stage === "Failed" && failedPhase}
      <Failed {d} phase={failedPhase} task={packer} {busy} onagain={(n) => runAgain(n)} onask={askOps} onwork={d.task ? toWork : undefined} oncompany={outside(d) ? toCompany : undefined} />
    {/if}
    {#if asksYou}
      <Asks asks={d.asks!} {title} {busy} when={ago(at)} ondecide={(allow, refuse) => act(async () => must(await api.POST("/v0/deploys/{name}/allow", { ...path(), body: { allow, refuse } })))} />
    {/if}
    {#if questions}
      <Todo when={ago(at)} question={d.question!} sub="I wait for your answer before I go on. Answer it in my conversation below.">
        {#snippet buttons()}<button class="b p" onclick={toWork}>Answer it</button>{/snippet}
      </Todo>
    {/if}
    {#if credsDue}
      <Todo when={ago(at)} icon="key" question={missing(d).length ? `${missing(d).length === 1 ? "One value" : `${missing(d).length} values`} only you know` : "Its credentials"} sub="They go straight into the cell. No agent and no page reads them back; to change one, enter it again.">
        <form id="creds" class="creds" onsubmit={enter}>
          {#each d.credentials as c (c.name)}
            <label class="cr">
              <span class="cn"><b>{c.description || c.name}</b><small>{c.description ? `${c.name} · ` : ""}{c.set ? "set; type to replace it" : c.optional ? "optional" : "needed"}</small></span>
              <input type="password" autocomplete="off" spellcheck="false" aria-label={c.name} bind:value={values[c.name]} />
            </label>
          {/each}
        </form>
        {#if note?.text}<p class="okn"><Icon name="check" size={14} />{note.text}</p>{/if}
        {#snippet buttons()}<button class="b p" type="submit" form="creds" disabled={busy || !Object.keys(filled).length}>{d?.credentials.length === 1 ? "Save it" : "Save them"}</button>{/snippet}
      </Todo>
    {/if}
    {#if approval}
      <Todo when={ago(at)} question={own ? (takes ? `Take ${takes} with your changes?` : "Take your changed copy?") : `Install ${title}?`} sub={own ? `${approving?.reason ?? ""} Nothing changes until you take it; I take a snapshot first and roll back by myself if it does not start.`.trim() : "Nothing runs until you say yes. I take a snapshot first and roll back by myself if it does not start."}>
        {#if !own}
          {#if approving && grants(approving).length}<Gets items={grants(approving)} />{/if}
          {#if sg.out.length}
            <Row icon="warn" title="Without {andList(sg.out.map((s) => s.name))}" note="It runs without {sg.out.length === 1 ? 'this service' : 'these services'} of its own.">
              {#snippet trail()}<button class="lk" onclick={() => inside?.openServices()}>See why ›</button>{/snippet}
            </Row>
          {/if}
        {/if}
        {#if d.malware}<Limits check={d.malware} />{/if}
        {#snippet buttons()}
          <button class="b p" disabled={busy} onclick={install}>{own ? "Update" : "Install"}</button>
          {#if !d?.start?.appUID}<button class="b" disabled={busy} onclick={() => (adjusting = true)}>Adjust</button>{/if}
          {#if ask.can}<button class="b q" onclick={() => ask.open(`About installing ${title}: `, title)}><Icon name="chat" size={14} />Ask first</button>{/if}
        {/snippet}
      </Todo>
    {/if}
    {#if !ended(d) && !d.start?.follows}
      <Here ids={d.purpose?.capabilities.map((j) => j.capability) ?? []} text={d.input.url ?? d.proposedName ?? ""} except={d.start?.name ?? d.app} />
    {/if}

  {#if startable(d) && !bad && !prepares}
    <Setup {d} {busy} onstart={(body) => act(async () => must(await api.POST("/v0/deploys/{name}/start", { ...path(), body })))} />
  {:else if adjusting && d.start && d.stage === "WaitingForApproval"}
    <Setup {d} {busy} verb="Prepare it again" current={d.start} oncancel={() => (adjusting = false)} onstart={adjust} />
  {/if}

  <!-- The app and its phases. -->
    <section class="dsec app" aria-label="{title} and its phases">
      <div class="ap-h">
        <AppIcon {title} mark={heroMark} state={tileState} size={48} />
        <span class="ap-s">
          <b>{title}</b>
          <small>{#if src}<Mark mark={src} size={13} />{/if}<span>{repo || (d.input.kind === "image" ? imageName(d.input.url) : given(d))}</span></small>
          <span class="ap-z">{@render flag()}<span>{d.stage === "Ready" && d.url ? bare(d.url) : `since ${ago(d.createdAt)}`}</span></span>
        </span>
        <span class="ap-a">
          {#if d.stage === "Ready" && d.url}<a class="b p" href={d.url} target="_blank" rel="noopener noreferrer">Open<Icon name="go" /></a>
          {:else if d.stage === "Failed" && again(d) !== "none"}<button class="b p" disabled={busy} onclick={() => (again(d!) === "files" ? openRerun() : runAgain())}><Icon name="reset" />Try again</button>{/if}
          {#if d.app && d.stage === "Ready"}<a class="b" href={itemPath("/apps", d.app)}>Its page</a>{/if}
        </span>
      </div>
      <Phases phases={steps} {lasted} onopen={(k) => (opened = k)} />
      {#if d.adapts}
        <Row icon="tools" title="A changed copy of {repoOf(d.adapts.project).path}" note={[takes ? `${d.fit && d.fit.result !== "Fits" ? "Tried with" : "Put on"} its version ${takes}` : d.fit?.version ? `On its version ${d.fit.version}` : "", d.fit?.commitCount ? `${plural(d.fit.commitCount, "commit")} of yours, ${plural(d.fit.fileCount ?? 0, "file")} changed` : "", d.start?.appUID ? "" : "The cell keeps your changes over the project's new versions"].filter(Boolean).join(" · ")}>
          {#snippet trail()}{#if d!.start?.appUID}<a class="lk" href="{itemPath('/apps', d!.start.name)}#changes">How they stand ›</a>{:else}<a class="lk" href={projectPage(d!.adapts!.project)} target="_blank" rel="noopener noreferrer">Project ›</a>{/if}{/snippet}
        </Row>
      {/if}
      <Tech
        cells={[
          ["Given", given(d)],
          ...(d.input.ref ? [["Branch, tag or commit", d.input.ref] as [string, string]] : []),
          ...(d.commit ? [["Commit", d.commit.slice(0, 10)] as [string, string]] : []),
          ...(d.detected ? [["It is", `${isKind(d.detected.kind)}${d.detected.port ? `, port ${d.detected.port}` : ""}`] as [string, string]] : []),
          ...(d.image ? [["Image", d.image] as [string, string]] : []),
          ["Deploy", d.name],
        ]}
      />
    </section>

  {#if d.task}
      <section class="dsec work" id="work" aria-label="My work on it">
        <div class="ch"><span class="ct"><Icon name="robot" /><span>The packer's work</span></span><a class="lk" href={itemPath("/agents", d.task)}>Open the task ›</a></div>
        <div class="ds-b"><b>{d.stage === "Build" ? "Here is what I do" : questions ? "I wait for your answer" : "What I did"}</b><span>{ended(d) ? "This deploy ended, so I cannot install anything from here." : "Answer me, or tell me something while I work. I read it before my next step."}{ended(d) && again(d) !== "none" ? " Try it again above: I read your words first." : ""}</span></div>
        {#key d.task}<Talk task={d.task} at="page" admin />{/key}
      </section>
  {/if}
  </div>

  {#if inside_}
    <div class="dh">
      <span class="ct"><Icon name="apps" /><span>What is inside</span></span>
      {#if d.detected?.scan?.partial}<span class="dh-n">I stopped at a limit; the packer reads on</span>{/if}
    </div>
    {#if treeFailed}<div class="dwrap col"><Failure error={treeFailed} doing="reading its files" onretry={() => ((tree = null), treeTry++)} /></div>{/if}
  {/if}
  <div class="dgrid">
    {#if inside_}
      <Inside bind:this={inside} {d} entries={tree?.files ?? null} truncated={tree?.truncated} {used} {domain} onadd={adds && !busy ? addService : undefined} />
    {/if}
    <Section icon="log" title="This deploy" statement="Asked by {d.requester.name}, {ago(d.createdAt)}" caption={d.start ? `Started by ${d.start.by} as ${d.start.mode === "personal" ? `a personal app of ${d.start.owner ?? d.start.by}` : "a company app"}.` : "Not started yet."}>
      {#if d.start?.follows}<Row icon="reset" title="It runs an earlier deploy again" note={d.start.follows} href={itemPath("/deploys", d.start.follows)} />{/if}
      {#if again(d) !== "none"}
        <Row icon="reset" title="Run it again" note={again(d) === "files" ? "With new files" : d.input.kind === "git" ? "Read anew, on any branch, tag or commit" : again(d) === "text" ? "With a new version of the file" : "Read anew"}>
          {#snippet trail()}<button class="b" disabled={busy} onclick={openRerun}>Run again</button>{/snippet}
        </Row>
      {/if}
      {#if d.stage === "WaitingForYou" && d.start && !bad}
        <Row icon="files" title="Write its manifest yourself" note="I check it and install it in place of mine">
          {#snippet trail()}<button class="b" onclick={() => (writing = true)}>Write it</button>{/snippet}
        </Row>
      {/if}
      {#if !ended(d)}
        <Row icon="x" title="Cancel it" note="Nothing of it stays in the cell">
          {#snippet trail()}<button class="b" disabled={busy} onclick={cancel}>Cancel deploy</button>{/snippet}
        </Row>
      {/if}
    </Section>
    <AskBand title="Something about {title}?" sub="Ask me anything about it. I look and answer here, with what I checked." placeholder="Ask about {title} …" about="the deploy {d.name} of {title}" suggest={d.stage === "Failed" ? ["Why did it fail?", "What can I change to make it run?"] : ["What does it need from the cell?", "Who can open it once it runs?"]} />
    {#if latest}<Last text="Last here: {word(latest.stage).toLowerCase()}, {ago(latest.at)}" href={d.change ? itemPath("/changes", d.change) : "/changes"} label="your apps" />{/if}
  </div>
{/if}

{#if shown && d}
  <Sheet title={shown.title} icon="log" onclose={() => (opened = null)}>
    <p class="ph"><span class="zs"><i class={shown.state === "done" ? "ok" : shown.state === "failed" || shown.state === "you" ? "bad" : ""}></i><span>{PHASE_STATE[shown.state]}</span></span>{#if lasted(shown.key)}<span>{lasted(shown.key)}{shown.runs > 1 ? `, ${shown.runs} runs` : ""}</span>{/if}</p>
    <p class="does">{shown.does}</p>
    {#if shown.entries.length}
      <h3>What happened</h3>
      <ol class="rec">
        {#each shown.entries as h, i (i)}
          <li><time datetime={h.at}>{new Date(h.at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}</time><span><b>{word(h.stage)}</b>{#if h.note}<small>{h.note}</small>{/if}</span></li>
        {/each}
      </ol>
    {/if}
    {#if shown.key === "prepare" && d.task}<Row icon="robot" title="My conversation" note="Everything I did and asked while preparing it">{#snippet trail()}<button class="lk" onclick={() => ((opened = null), toWork())}>Open ›</button>{/snippet}</Row>{/if}
    {#if shown.key === "install" && d.change}<Row icon="log" title="The change that installs it" note={d.change} href={itemPath("/changes", d.change)} />{/if}
    {#if shown.key === "run" && d.url}<Row icon="globe" title="Its address" note={bare(d.url)} />{/if}
    {#if shown.key === "understand" && d.malware}<Limits check={d.malware} />{/if}
  </Sheet>
{/if}

{#if rerun && d}
  <Sheet title="Run it again" icon="reset" onclose={() => (rerun = false)}>
    <form class="again" onsubmit={(e) => (e.preventDefault(), runAgain())}>
      {#if again(d) === "files"}
        <label class="ln"><span>New files, as a .zip, .tar.gz or .tgz</span><input class="fi" type="file" accept=".zip,.tar.gz,.tgz" onchange={(e) => (archive = e.currentTarget.files?.[0] ?? null)} /></label>
        {#if archiveProblem}<p class="bad">{archiveProblem}</p>{/if}
        <label class="ln"><span>Folder of the app in it, empty for the top</span><input class="fi tt" bind:value={folder} autocomplete="off" spellcheck="false" /></label>
      {:else if d.input.kind === "git"}
        <label class="ln"><span>Branch, tag or commit</span><input class="fi tt" bind:value={ref} autocomplete="off" spellcheck="false" placeholder="the default branch" /></label>
      {:else if again(d) === "text"}
        <label class="ln"><span>The new version of the file</span><textarea class="fi tt" bind:value={text} rows="9" spellcheck="false"></textarea></label>
      {/if}
      <p class="does">I read it anew and prepare it again. Nothing is installed before you say so.</p>
      <div class="acts"><button class="b p" type="submit" disabled={busy || (again(d) === "files" ? !archive || !!archiveProblem : again(d) === "text" && !text.trim())}>Run again</button><button class="b" type="button" onclick={() => (rerun = false)}>Cancel</button></div>
    </form>
  </Sheet>
{/if}

{#if writing && d}
  <Sheet title="Write its manifest yourself" icon="files" wide onclose={() => (writing = false)}>
    <form class="again" onsubmit={give}>
      <p class="does">I check it and install it as this deploy, in place of mine.</p>
      <label class="ln"><span>App manifest</span><textarea class="fi tt" bind:value={yaml} rows="12" spellcheck="false" placeholder={"apiVersion: cell.internal/v1alpha1\nkind: App\nmetadata:\n  name: " + title + "\nspec: ..."}></textarea></label>
      <div class="acts"><button class="b p" type="submit" disabled={busy || !yaml.trim()}>Install this manifest</button></div>
    </form>
  </Sheet>
{/if}

<style>
  .tt {
    font-family: "Geist Mono Variable", ui-monospace, monospace;
  }
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s3);
  }
  .stack > :global([aria-live]:empty) {
    display: none;
  }
  .work {
    scroll-margin-top: var(--s5);
  }
  .app {
    display: grid;
    gap: var(--s5);
  }
  .ap-h {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    gap: var(--s4);
    align-items: center;
  }
  .ap-s {
    display: grid;
    gap: 2px;
    min-width: 0;
  }
  .ap-s b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    overflow-wrap: anywhere;
  }
  .ap-s small {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ap-s small span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .ap-z {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 4px 12px;
    margin-top: 4px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .zs {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--ink);
  }
  .zs i {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--mute);
  }
  .zs i.ok {
    background: var(--ok);
  }
  .zs i.bad {
    background: var(--bad);
  }
  .ap-a {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
    justify-content: flex-end;
  }
  .ap-a .b {
    height: 32px;
    padding: 0 14px;
    text-decoration: none;
  }
  .work :global(.tk),
  .work :global(.talk) {
    margin-top: var(--s3);
  }
  .work .ch .lk,
  .app .lk {
    font-size: var(--t-sm);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
    white-space: nowrap;
  }
  .creds {
    display: grid;
    gap: 8px;
  }
  .cr {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 8px 12px;
    align-items: center;
  }
  .cn b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .cn small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .cr input,
  .fi {
    width: 100%;
    min-width: 0;
    height: 36px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-sm);
    background: var(--bg-page);
    color: var(--ink);
    box-shadow: inset 0 0 0 1px var(--hl);
    font-size: var(--t-sm);
    outline: 0;
  }
  textarea.fi {
    height: auto;
    padding: 10px 12px;
    resize: vertical;
  }
  .cr input:focus-visible,
  .fi:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .okn {
    display: flex;
    align-items: center;
    gap: 6px;
    margin: 8px 0 0;
    font-size: var(--t-cap);
    color: var(--ok);
  }
  .ph {
    display: flex;
    gap: 12px;
    align-items: center;
    margin: 0 0 var(--s2);
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .does {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    color: var(--t2);
    line-height: 1.45;
  }
  h3 {
    margin: var(--s4) 0 var(--s2);
    font-size: var(--t-micro);
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    color: var(--mute);
  }
  .rec {
    list-style: none;
    margin: 0;
    padding: 0;
    position: relative;
  }
  .rec li {
    display: grid;
    grid-template-columns: 48px minmax(0, 1fr);
    gap: 12px;
    padding: 6px 0;
    font-size: var(--t-sm);
  }
  .rec li + li {
    border-top: 1px solid var(--hl);
  }
  .rec time {
    font-size: var(--t-cap);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .rec b {
    font-weight: 600;
  }
  .rec small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .again {
    display: grid;
    gap: var(--s3);
  }
  .ln {
    display: grid;
    gap: 4px;
  }
  .ln span {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .bad {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--bad);
  }
  .acts {
    display: flex;
    gap: 6px;
  }
  .acts .b,
  .app .b {
    height: 32px;
  }
  .b:disabled {
    opacity: 0.5;
    cursor: default;
  }
  @media (max-width: 720px) {
    .ap-h {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .ap-a {
      grid-column: 1 / -1;
      justify-content: flex-start;
    }
    .cr {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
