<script lang="ts">
  // One deploy on its own page (E-186, E-410): which app it brings and where
  // it stands, at a glance; what waits for a person (its start, the one
  // look before the install, credentials, a failure and the ways on); its
  // phases connected, each opening what happens in it, with the packer's
  // conversation in its preparation; and what is inside the app, each part
  // one click deeper down to every variable and file. Credentials go one
  // way: the page sends them and keeps nothing; the API never returns them
  // (E-103).
  import { api, must } from "../lib/api/client";
  import { grants, type Change } from "../lib/change";
  import type { components } from "../lib/api/schema";
  import { addNote, again, andList, deployState, ended, failure, focus, given, made, missing, outside, ownUpdate, phases, serviceGroups, startable, takesCredentials, uniqueServices, UPDATES, uploadProblem, type AppService, type Deploy, type PhaseKey } from "../lib/deploy";
  import type { Entry } from "../lib/files";
  import { imageKey, imageKeys, serviceKeys, sourceMark as sourceMark_ } from "../lib/logos";
  import { badPackages } from "../lib/malware";
  import { newest, STALE } from "../lib/newest";
  import { tagTone } from "../lib/phase";
  import { itemPath } from "../lib/route";
  import type { Task } from "../lib/task";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import Mark from "../lib/ui/Mark.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import { page, repo as repoOf } from "../lib/adapted";
  import AlreadyHere from "./AlreadyHere.svelte";
  import AppPurpose from "./AppPurpose.svelte";
  import DeployAsks from "./DeployAsks.svelte";
  import DeployFailure from "./DeployFailure.svelte";
  import DeployMalware from "./DeployMalware.svelte";
  import DeployOverview from "./DeployOverview.svelte";
  import DeployPipeline from "./DeployPipeline.svelte";
  import DeployStart from "./DeployStart.svelte";
  import Grants from "./Grants.svelte";
  import MalwareLimits from "./MalwareLimits.svelte";
  import TaskView from "./TaskView.svelte";

  let { name, me = "", onnavigate }: { name: string; me?: string; onnavigate: (href: string) => void } = $props();
  let d = $state<Deploy | null>(null);
  let failed = $state("");
  let busy = $state(false);
  let note = $state<{ text: string; bad?: boolean } | null>(null);

  const why = (e: unknown) => (e instanceof Error ? e.message : String(e));
  const path = () => ({ params: { path: { name } } });

  const guard = newest();
  async function load() {
    try {
      const answer = await guard(api.GET("/v0/deploys/{name}", path()));
      if (answer === STALE) return;
      d = must(answer);
      failed = "";
    } catch (e) {
      failed = why(e);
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
      note = { text: why(e), bad: true };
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
  let prepareProblem = $state("");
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
      .catch((e) => (prepareProblem = why(e)));
  });

  // The source's tree, once per deploy: the overview counts and maps it,
  // the files drawer shows it.
  let tree = $state<{ key: string; files: Entry[]; truncated: boolean } | null>(null);
  let treeFailed = $state("");
  const treeKey = $derived(d?.source ? `${d.name}@${d.source}` : "");
  $effect(() => {
    const key = treeKey;
    if (!key || tree?.key === key) return;
    let gone = false;
    api
      .GET("/v0/deploys/{name}/tree", path())
      .then((r) => {
        if (gone) return;
        const t = must(r);
        tree = { key, files: t.files, truncated: !!t.truncated };
        treeFailed = "";
      })
      .catch((e) => !gone && (treeFailed = why(e)));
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
      .catch((e) => !gone && (note = { text: `The packer's task is not readable now: ${why(e)}`, bad: true }));
    return () => {
      gone = true;
    };
  });

  // The phases; the one shown follows where it stands until a person picks one.
  const steps = $derived(d ? phases(d) : []);
  let picked = $state<PhaseKey | null>(null);
  const selected = $derived<PhaseKey>(picked ?? (steps.length ? focus(steps).key : "read"));
  const shown = $derived(steps.find((p) => p.key === selected));
  const toWork = () => {
    picked = "prepare";
    document.getElementById("phases")?.scrollIntoView({ behavior: "smooth", block: "start" });
  };

  // What it prepared, in plain words, and the one click that installs it.
  let adjusting = $state(false);
  // What the app gets, as the approval slip says it (E-222): read from the
  // change the install approves, with the addresses one click deeper.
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
      .catch((e) => !gone && (note = { text: `What it gets is not readable now: ${why(e)}`, bad: true }));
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
  let yaml = $state("");
  function give(e: SubmitEvent) {
    e.preventDefault();
    act(async () => {
      must(await api.PUT("/v0/deploys/{name}/manifest", { ...path(), body: { manifestYaml: yaml, reason: "manifest written in the console" } }));
      yaml = "";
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
  // with one; nothing changes until someone installs it. Elsewhere (it
  // installs now, an upload, an update waiting) only asking is offered.
  const adds = $derived.by(() => {
    if (!d?.start || d.cancelled) return "";
    if (d.stage === "WaitingForApproval" && !d.start.follows && !d.start.appUID) return "adjust";
    const kind = again(d);
    return kind === "read" || kind === "text" ? "again" : "";
  });
  function addService(s: AppService, helpers: AppService[]) {
    if (!d?.start) return;
    const st = d.start;
    const note = addNote(s, helpers);
    if (adds === "again") return runAgain(note);
    act(async () => {
      const next = must(await api.POST("/v0/deploys/{name}/adjust", { ...path(), body: { name: st.name, mode: st.mode, ...(st.port ? { port: st.port } : {}), note } }));
      onnavigate(itemPath("/deploys", next.name));
    });
  }
  let overview = $state<DeployOverview>();
  const sg = $derived(serviceGroups(d?.services));

  // The sandbox of own apps cannot run it (E-490): its image runs as it is
  // for the company, once an admin installs it there.
  function toCompany() {
    const app = d?.start?.name;
    if (app) act(async () => onnavigate(itemPath("/deploys", made(must(await api.POST("/v0/deploys", { body: { kind: "app", app } }))).name)));
  }

  // Ops looks into a failure as an ask task of its own.
  function ask() {
    if (!d) return;
    const x = d;
    act(async () => {
      const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", input: `Deploy ${x.name} of app ${title} failed: ${x.summary} Find out why and what I can do.` } }));
      onnavigate(itemPath("/agents", t.name));
    });
  }

  const title = $derived(d ? (d.start?.name ?? d.proposedName ?? d.name) : name);
  const now = $derived(d ? deployState(d) : null);
  const domain = location.hostname.startsWith("console.") ? location.hostname.slice("console.".length) : "";
  const at = $derived(d ? (d.history.at(-1)?.at ?? d.createdAt) : "");
  const failedPhase = $derived(steps.find((p) => p.state === "failed"));
  // An update of an app that keeps the company's changes (E-497).
  const own = $derived(!!d && ownUpdate(d));
  const takes = $derived(d?.adapts?.take ? d.adapts.take.slice(0, 20) : "");
  // In a person's words: where it stands now.
  const status = $derived.by(() => {
    if (!d) return "";
    if (bad) return `It brings ${badPackages(bad)}.`;
    if (prepares) return `Preparing it as ${d.proposedName || d.name}.`;
    switch (d.stage) {
      case "Queued":
      case "Reading":
        return "Fetching what you gave.";
      case "Understood":
        return d.start ? "Starting." : "Read and understood: it waits for its start.";
      case "Build":
        return d.task ? "The packer prepares it." : "The cell builds it.";
      case "WaitingForYou":
        return missing(d).length ? "Waits for credentials only you know." : d.asks?.length ? "Waits for your yes or no." : "The packer asks you something.";
      case "WaitingForApproval":
        return own ? "They fit: look at what it brings, then take it." : "Ready to install: look at what it gets, then install it.";
      case "Try":
        return d.summary;
      case "Start":
        return own ? "Updating." : "Installing.";
      case "Check":
        return "Checking that it answers.";
      case "Ready":
        return d.url ? `Runs at ${d.url.replace(/^https:\/\//, "")}.` : "Runs.";
      case "Failed":
        return `${failure(d, failedPhase)}, ${ago(at)}.`;
      case "Cancelled":
        return `Cancelled ${ago(at)}.`;
    }
  });
  // The logo of what it brings: the app's own when known, the image's.
  const heroKeys = $derived(d ? [title, d.input.kind === "image" && d.input.url ? imageKey(d.input.url) : "", d.input.catalog ?? "", d.input.url?.split("/").pop() ?? ""].filter(Boolean) : []);
  // Where it came from, with the host's mark.
  const sourceMark = $derived(d ? sourceMark_(d.input.kind, d.input.url) : undefined);
  const repo = $derived(d?.input.kind === "git" ? (d.input.url ?? "").replace(/^https?:\/\/[^/]+\//, "").replace(/\.git$/, "") : "");
  // A phase's time: how long it ran, from its first entry to the next phase's.
  const lasted = (k: PhaseKey) => {
    const p = steps.find((x) => x.key === k);
    const first = p?.entries[0]?.at;
    if (!first || !d) return "";
    const after = d.history.find((h) => Date.parse(h.at) > Date.parse(p!.entries.at(-1)!.at) && !p!.entries.includes(h))?.at;
    const ms = (after ? Date.parse(after) : p!.state === "live" || p!.state === "you" ? Date.now() : Date.parse(p!.entries.at(-1)!.at)) - Date.parse(first);
    const s = Math.max(0, Math.round(ms / 1000));
    return s < 60 ? `${s} s` : s < 3600 ? `${Math.round(s / 60)} min` : `${Math.round(s / 360) / 10} h`;
  };
  const stageWord: Record<string, string> = { Queued: "Queued", Reading: "Fetching", Understood: "Understood", Build: "Preparing", WaitingForYou: "Waits for you", WaitingForApproval: "Ready to install", Start: "Installing", Try: "Trying it on a copy", Check: "Checking", Ready: "Running", Failed: "Failed", Cancelled: "Cancelled" };
  const PHASE_STATE: Record<string, string> = { done: "Done", live: "Now", you: "Waits for you", failed: "Failed", stopped: "Cancelled", todo: "To come", skipped: "Not needed" };
</script>

<nav class="crumb" aria-label="Breadcrumb"><a href="/apps">Apps</a><span aria-hidden="true">/</span><span>{title}</span></nav>

{#if failed}<p class="fail" role="alert">{failed}</p>{/if}

{#if d && now}
  <header class="hero">
    <Logo keys={heroKeys} {title} size={60} busy={d.stage === "Build" && !!d.task} />
    <div class="who">
      <h1>{title}</h1>
      <p class="src">
        {#if sourceMark}<Mark mark={sourceMark} size={14} />{/if}
        {#if repo}<span class="mono">{repo}</span>{:else}<span>{given(d)}</span>{/if}
        {#if d.input.ref}<span class="sep" aria-hidden="true"></span><Icon name="branch" size={13} /><span class="mono">{d.input.ref}</span>{/if}
        {#if d.input.path}<span class="sep" aria-hidden="true"></span><Icon name="folder" size={13} /><span class="mono">{d.input.path}</span>{/if}
        {#if d.commit}<span class="sep" aria-hidden="true"></span><Icon name="commit" size={13} /><span class="mono">{d.commit.slice(0, 7)}</span>{/if}
      </p>
      <p class="status">
        <Tag tone={tagTone(now.tone)}>{now.label}</Tag>
        <span>{status}</span>
      </p>
    </div>
    <div class="end">
      {#if d.stage === "Ready" && d.url}
        <Button href={d.url} external size="lg">Open {title}<Icon name="external" size={14} stroke={2} /></Button>
      {:else if d.stage === "Failed" && again(d) !== "none"}
        <Button size="lg" disabled={busy} onclick={() => (again(d!) === "files" ? openRerun() : runAgain())}><Icon name="restart" size={14} stroke={2} />Try again</Button>
      {/if}
    </div>
  </header>

  {#if note}<p class={note.bad ? "fail" : "note"} role={note.bad ? "alert" : "status"}>{note.text}</p>{/if}

  <!-- What waits for a person, first. -->
  {#if d.malware && !ended(d)}
    {@const m = d.malware}
    {#if m.open || m.replacement || m.decision}
      <div class="now">
        <DeployMalware
          {d}
          check={m}
          {busy}
          onreplace={() => act(async () => must(await api.POST("/v0/deploys/{name}/malware/replace", path())))}
          onaccept={(body) => act(async () => must(await api.POST("/v0/deploys/{name}/malware/accept", { ...path(), body })))}
          onfile={d.source && overview ? (p) => overview?.showFile(p) : undefined}
          onwork={() => onnavigate(itemPath("/agents", m.replacement!.task))}
          oncancel={cancel}
        />
      </div>
    {/if}
  {/if}
  <!-- A second app for a job the company has an app for: said before it is in. -->
  {#if !ended(d) && !d.start?.follows}
    <div style:--above="24px"><AlreadyHere ids={d.purpose?.capabilities.map((j) => j.capability) ?? []} text={d.input.url ?? d.proposedName ?? ""} except={d.start?.name ?? d.app} /></div>
  {/if}
  {#if d.stage === "Failed" && failedPhase}
    <div class="now"><DeployFailure {d} phase={failedPhase} task={packer} {busy} onagain={(n) => runAgain(n)} onask={ask} onwork={d.task ? toWork : undefined} oncompany={outside(d) ? toCompany : undefined} /></div>
  {:else if prepares}
    <p class="note now" role="status"><span class="spinner" aria-hidden="true"></span>Preparing {title}: the platform starts it and the packer reads what it needs.</p>
  {:else if startable(d) && !bad}
    {#if prepareProblem}<p class="fail" role="alert">{prepareProblem}</p>{/if}
    <div class="now"><DeployStart {d} {busy} onstart={(body) => act(async () => must(await api.POST("/v0/deploys/{name}/start", { ...path(), body })))} /></div>
  {:else if d.stage === "WaitingForApproval" && d.change && !adjusting}
    <section class="now ready" aria-labelledby="h-install">
      <div class="rh">
        <div>
          {#if own}
            <h2 id="h-install">{takes ? `${takes} with your changes is ready` : "Your changed copy is ready"}</h2>
            <p>{approving?.reason ?? ""} Nothing changes until you take it; the platform takes a snapshot first and rolls back on its own if it does not start.</p>
          {:else}
            <h2 id="h-install">{title} is ready to install</h2>
            <p>This is what it gets. Nothing runs until you install it; the platform takes a snapshot first and rolls back on its own if it does not start.</p>
          {/if}
        </div>
        <div class="buttons">
          <Button size="lg" disabled={busy} onclick={install}>{own ? `Update ${title}` : `Install ${title}`}</Button>
          {#if !d.start?.appUID}<Button kind="outline" size="lg" disabled={busy} onclick={() => (adjusting = true)}>Adjust</Button>{/if}
        </div>
      </div>
      {#if !own}<ul class="gets">
        {#if d.services?.length}
          <li class="svcs">
            <span class="logos">{#each [...sg.app, ...sg.cell].slice(0, 6) as s (s.name)}<Logo keys={serviceKeys(s)} title={s.name} size={22} />{/each}</span>
            {sg.app.length + sg.cell.length} services run
          </li>
          {#if sg.out.length}
            <li class="left"><button type="button" onclick={() => overview?.openServices()}><Icon name="alert" size={15} stroke={2} />Without {andList(sg.out.map((s) => s.name))}<Icon name="right" size={13} stroke={2} /></button></li>
          {/if}
        {:else if d.detected?.scan?.services?.length}
          {@const svcs = uniqueServices(d.detected.scan.services)}
          <li class="svcs">
            <span class="logos">{#each svcs.slice(0, 6) as s (s.name)}<Logo keys={s.image ? imageKeys(s.image) : ["docker"]} title={s.name} size={22} />{/each}</span>
            {svcs.length} services
          </li>
        {/if}
      </ul>{/if}
      {#if approving && grants(approving).length}<Grants items={grants(approving)} />{/if}
      {#if d.malware}<MalwareLimits check={d.malware} />{/if}
    </section>
  {/if}

  {#if d.stage === "WaitingForYou" && !bad && d.asks?.length}
    <DeployAsks asks={d.asks} {title} {busy} ondecide={(allow, refuse) => act(async () => must(await api.POST("/v0/deploys/{name}/allow", { ...path(), body: { allow, refuse } })))} />
  {:else if d.stage === "WaitingForYou" && !bad && d.task && d.question && !missing(d).length}
    <section class="now card asks" aria-labelledby="h-asks">
      <div class="ch">
        <span class="badge agent" aria-hidden="true"><Icon name="agents" size={17} stroke={2} /></span>
        <div>
          <h2 id="h-asks">The packer asks you</h2>
          <p class="q">{d.question}</p>
        </div>
      </div>
      <div><Button onclick={toWork}>Answer it<Icon name="down" size={14} stroke={2} /></Button></div>
    </section>
  {/if}

  {#if adjusting && d.start && d.stage === "WaitingForApproval"}
    <div class="now"><DeployStart {d} {busy} verb="Prepare it again" current={d.start} oncancel={() => (adjusting = false)} onstart={adjust} /></div>
  {/if}

  {#if takesCredentials(d) && !bad && (missing(d).length || d.stage === "WaitingForYou")}
    <section class="now card creds" aria-labelledby="h-creds">
      <div class="ch">
        <span class="badge" aria-hidden="true"><Icon name="key" size={17} stroke={2} /></span>
        <div>
          <h2 id="h-creds">{missing(d).length ? `${missing(d).length === 1 ? "One value" : `${missing(d).length} values`} only you know` : "Credentials"}</h2>
          <p>They go straight into the cell. No agent and no page reads them back; to change one, enter it again.</p>
        </div>
      </div>
      <form onsubmit={enter}>
        {#each d.credentials as c (c.name)}
          <label class="field">
            <span class="cred"><span class="mono">{c.name}</span>{#if c.set}<Tag tone="ok">set</Tag>{:else if c.optional}<Tag>optional</Tag>{/if}</span>
            {#if c.description}<small>{c.description}</small>{/if}
            <textarea class="cred-value mono" rows="1" autocomplete="off" spellcheck="false" bind:value={values[c.name]} placeholder={c.set ? "set; type to replace it" : ""}></textarea>
          </label>
        {/each}
        <div><Button type="submit" disabled={busy || !Object.keys(filled).length}>Save credentials</Button></div>
      </form>
    </section>
  {/if}

  {#if d.adapts}
    <p class="note own">
      <Icon name="branch" size={16} stroke={2} />
      <span>
        A changed copy of <a class="mono" href={page(d.adapts.project)} target="_blank" rel="noopener noreferrer">{repoOf(d.adapts.project).path}</a>{#if takes}, {d.fit && d.fit.result !== "Fits" ? "tried with" : "put on"} its version {takes}{:else if d.fit?.version}, on its version {d.fit.version}{/if}{#if d.fit?.commitCount}: {d.fit.commitCount} {d.fit.commitCount === 1 ? "commit" : "commits"} of yours, {d.fit.fileCount ?? 0} {d.fit.fileCount === 1 ? "file" : "files"} changed{/if}.
        {#if !d.start?.appUID}The cell keeps your changes over the project's new versions.{/if}
      </span>
      {#if d.start?.appUID}<a class="go" href="{itemPath("/apps", d.start.name)}#changes">How your changes stand<Icon name="right" size={13} stroke={2} /></a>{/if}
    </p>
  {/if}

  <!-- The phases, connected; the one picked shows what happens in it. -->
  <section class="sec phases" id="phases" aria-label="Phases">
    <DeployPipeline phases={steps} {selected} onselect={(k) => (picked = k)} id="dp" />
    {#if shown}
      <div class="panel" role="tabpanel" id="dp-panel" aria-labelledby="dp-tab-{shown.key}">
        <div class="ph">
          <h2>{shown.title}</h2>
          <Tag tone={shown.state === "failed" ? "warn" : shown.state === "live" && shown.agent ? "agent" : shown.state === "done" ? "ok" : "neutral"}>{PHASE_STATE[shown.state]}</Tag>
          {#if lasted(shown.key)}<span class="dim">{lasted(shown.key)}{shown.runs > 1 ? `, ${shown.runs} runs` : ""}</span>{/if}
        </div>
        <p class="does">{shown.does}</p>

        <div class="io">
          <div>
            <h3>Goes in</h3>
            <dl>
              {#if shown.key === "read"}
                <div><dt>{d.input.kind === "git" ? "Repository" : d.input.kind === "image" ? "Image" : "Given"}</dt><dd class="mono">{given(d)}</dd></div>
                {#if d.input.path}<div><dt>Folder</dt><dd class="mono">{d.input.path}</dd></div>{/if}
              {:else if shown.key === "understand"}
                <div><dt>Files</dt><dd>{tree ? `${tree.files.filter((f) => f.kind !== "folder").length} in the source` : d.source ? "the fetched source" : given(d)}</dd></div>
              {:else if own && shown.key === "prepare"}
                <div><dt>Recipe</dt><dd class="mono">{d.detected?.path ?? "Dockerfile"}</dd></div>
              {:else if own && shown.key === "install"}
                <div><dt>Version</dt><dd>{takes ? `${takes} with your changes` : "your changed copy"}</dd></div>
              {:else if shown.key === "prepare"}
                <div><dt>Found</dt><dd>{d.detected?.kind === "compose" ? `A Compose file of ${d.detected.services?.length ?? 0} services` : (d.detected?.kind ?? "what the rules found")}</dd></div>
                {#if d.start?.setup}<div><dt>Setup</dt><dd>As chosen at the start</dd></div>{/if}
                {#if d.start?.note}<div><dt>Your note</dt><dd>{d.start.note}</dd></div>{/if}
              {:else if shown.key === "try"}
                <div><dt>Backup</dt><dd class="mono">{d.fit?.trial?.backup ?? "the newest one"}</dd></div>
              {:else if shown.key === "install"}
                <div><dt>Manifest</dt><dd>{d.revision ? `${d.revision} written` : "not yet"}</dd></div>
                {#if d.credentials.length}<div><dt>Credentials</dt><dd>{d.credentials.filter((c) => c.set).length} of {d.credentials.length} set</dd></div>{/if}
              {:else}
                <div><dt>App</dt><dd class="mono">{d.app ?? title}</dd></div>
              {/if}
            </dl>
          </div>
          <div>
            <h3>Comes out</h3>
            <dl>
              {#if shown.key === "read"}
                {#if d.commit}<div><dt>Commit</dt><dd class="mono">{d.commit.slice(0, 10)}</dd></div>{/if}
                {#if takes && d.fit?.result === "Fits"}<div><dt>Put together</dt><dd>With {takes} by Git, nothing collides{d.fit.steps ? `, through ${d.fit.steps} earlier versions` : ""}</dd></div>{/if}
                {#if d.image && d.input.kind === "image"}<div><dt>Image</dt><dd class="mono">{d.image}</dd></div>{/if}
                {#if tree}<div><dt>Source</dt><dd>{tree.files.filter((f) => f.kind !== "folder").length} files kept in the cell</dd></div>{:else if !d.commit}<div><dt>Nothing yet</dt><dd></dd></div>{/if}
              {:else if shown.key === "understand"}
                {#if d.detected}
                  <div><dt>It is</dt><dd>{d.detected.kind === "compose" ? "A Compose file" : d.detected.kind === "dockerfile" ? "A Dockerfile" : d.detected.kind === "image" ? "A finished image" : d.detected.kind === "manifest" ? "An App manifest" : d.detected.kind === "language" ? "Source code without a Dockerfile" : d.detected.kind}{#if d.detected.path}, <span class="mono">{d.detected.path}</span>{/if}</dd></div>
                  {#if d.detected.port}<div><dt>Listens on</dt><dd class="mono">{d.detected.port}</dd></div>{/if}
                  {#if d.detected.scan?.variables?.length}<div><dt>Settings</dt><dd>{d.detected.scan.variables.length} found</dd></div>{/if}
                  {#if d.detected.platforms?.length}<div><dt>Runs on</dt><dd class="mono">{d.detected.platforms.join(", ")}</dd></div>{/if}
                  {#if d.proposedName}<div><dt>Name</dt><dd class="mono">{d.proposedName}</dd></div>{/if}
                  {#if d.malware}<div><dt>Packages</dt><dd><MalwareLimits check={d.malware} /></dd></div>{/if}
                {:else}<div><dt>Nothing yet</dt><dd></dd></div>{/if}
              {:else if shown.key === "prepare"}
                {#if !own}<div><dt>Manifest</dt><dd>{d.revision ? `${d.revision} of at most 5` : "not yet"}</dd></div>{:else if !d.image}<div><dt>Nothing yet</dt><dd></dd></div>{/if}
                {#if d.image && d.input.kind !== "image"}<div><dt>Image</dt><dd class="mono">{d.image}</dd></div>{/if}
              {:else if shown.key === "try"}
                <div><dt>{d.fit?.trial?.state === "Passed" ? "It ran" : d.fit?.trial?.state === "Skipped" ? "Not tried" : d.fit?.trial?.state === "Failed" ? "It did not run" : d.fit?.trial ? "So far" : "Nothing yet"}</dt><dd>{d.fit?.trial?.message ?? ""}</dd></div>
              {:else if shown.key === "install"}
                {#if d.change}<div><dt>Change</dt><dd><a class="mono" href={itemPath("/changes", d.change)}>{d.change}</a></dd></div>{/if}
                {#if d.app}<div><dt>App</dt><dd><a class="mono" href={itemPath("/apps", d.app)}>{d.app}</a></dd></div>{/if}
                {#if !d.change && !d.app}<div><dt>Nothing yet</dt><dd></dd></div>{/if}
              {:else if shown.key === "run" && d.url}
                <div><dt>Address</dt><dd><a class="mono" href={d.url} target="_blank" rel="noopener noreferrer">{d.url.replace(/^https:\/\//, "")}</a></dd></div>
              {:else}
                <div><dt>{shown.state === "done" ? "Healthy" : "Nothing yet"}</dt><dd></dd></div>
              {/if}
            </dl>
          </div>
        </div>

        {#if shown.key === "prepare" && d.task}
          <div class="talk">
            <h3>The packer's work <span>its conversation; answer it or tell it something while it works</span></h3>
            {#key d.task}<TaskView name={d.task} admin embedded ended={ended(d) ? `This deploy ended, so the packer cannot install anything from here. ${again(d) !== "none" ? "Try again above: it reads your words first." : ""}`.trim() : ""} />{/key}
          </div>
        {/if}

        {#if shown.entries.length}
          <ol class="record" aria-label="What the platform recorded in this phase">
            {#each shown.entries as h, i (i)}
              <li><time class="mono" datetime={h.at}>{new Date(h.at).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}</time><span>{(own && UPDATES[h.stage]) || stageWord[h.stage] || h.stage}</span>{#if h.note}<small>{h.note}</small>{/if}</li>
            {/each}
          </ol>
        {/if}
      </div>
    {/if}
  </section>

  {#if d.detected || d.found}
    <section class="sec" aria-labelledby="h-inside">
      <div class="sec-head"><h2 id="h-inside">What is inside</h2><span>{d.detected?.scan?.partial ? "The rules stopped at a limit; the packer reads on." : "One click deeper shows all of it."}</span></div>
      {#if treeFailed}<p class="fail" role="alert">The file tree is not readable now: {treeFailed}</p>{/if}
      {#if d.purpose}<div class="for"><AppPurpose {title} purpose={d.purpose} onfile={d.source && overview ? (p) => overview?.showFile(p) : undefined} /></div>{/if}
      <DeployOverview bind:this={overview} {d} entries={tree?.files ?? null} truncated={tree?.truncated} {used} {domain} onadd={adds && !busy ? addService : undefined} />
    </section>
  {/if}

  <section class="sec" aria-labelledby="h-about">
    <div class="sec-head"><h2 id="h-about">This deploy</h2></div>
    <div class="about">
      <dl>
        <div><dt>Asked by</dt><dd>{d.requester.name}, {ago(d.createdAt)}</dd></div>
        {#if d.start}<div><dt>Started by</dt><dd>{d.start.by}, as {d.start.mode === "personal" ? `a personal app of ${d.start.owner ?? d.start.by}` : "a company app"}</dd></div>{/if}
        <div><dt>Deploy</dt><dd class="mono">{d.name}</dd></div>
        {#if d.start?.follows}<div><dt>Runs again</dt><dd><a class="mono" href={itemPath("/deploys", d.start.follows)}>{d.start.follows}</a></dd></div>{/if}
        {#if d.task}<div><dt>Packer's task</dt><dd><a class="mono" href={itemPath("/agents", d.task)}>{d.task}</a></dd></div>{/if}
      </dl>
      <div class="acts">
        {#if again(d) !== "none" && !rerun}<Button kind="outline" disabled={busy} onclick={openRerun}><Icon name="restart" size={14} stroke={2} />Run again</Button>{/if}
        {#if !ended(d)}<Button kind="warn" disabled={busy} onclick={cancel}>Cancel deploy</Button>{/if}
      </div>
    </div>

    {#if rerun}
      <div class="card again">
        <h3>Run it again</h3>
        {#if again(d) === "files"}
          <label class="field">New files, as a .zip, .tar.gz or .tgz
            <input type="file" accept=".zip,.tar.gz,.tgz" onchange={(e) => (archive = e.currentTarget.files?.[0] ?? null)} /></label>
          {#if archiveProblem}<p class="problem">{archiveProblem}</p>{/if}
          <label class="field">Folder of the app in it, empty for the top
            <input class="mono" bind:value={folder} autocomplete="off" spellcheck="false" /></label>
        {:else if d.input.kind === "git"}
          <label class="field">Branch, tag or commit
            <input class="mono" bind:value={ref} autocomplete="off" spellcheck="false" placeholder="the default branch" /></label>
        {:else if again(d) === "text"}
          <label class="field">The new version of the file
            <textarea bind:value={text} rows="9" spellcheck="false"></textarea></label>
        {/if}
        <div class="buttons">
          <Button disabled={busy || (again(d) === "files" ? !archive || !!archiveProblem : again(d) === "text" && !text.trim())} onclick={() => runAgain()}>Run again</Button>
          <Button kind="plain" onclick={() => (rerun = false)}>Cancel</Button>
        </div>
      </div>
    {/if}

    {#if d.stage === "WaitingForYou" && d.start && !bad}
      <details class="manual">
        <summary>Write its manifest yourself</summary>
        <form class="card" onsubmit={give}>
          <p class="hint">The platform checks it and installs it as this deploy, in place of the packer's.</p>
          <label class="field">App manifest
            <textarea bind:value={yaml} rows="9" spellcheck="false" placeholder={"apiVersion: cell.internal/v1alpha1\nkind: App\nmetadata:\n  name: " + title + "\nspec: ..."}></textarea></label>
          <div><Button type="submit" disabled={busy || !yaml.trim()}>Install this manifest</Button></div>
        </form>
      </details>
    {/if}
  </section>
{:else if !failed}
  <p class="empty plain">Reading the deploy</p>
{/if}

<style>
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
  .hero {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 20px;
    margin: 26px 0 8px;
  }
  .who {
    display: grid;
    gap: 6px;
    min-width: 0;
  }
  h1 {
    margin: 0;
    font-size: 38px;
    line-height: 1.05;
    font-weight: 600;
    letter-spacing: -0.035em;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  .src {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px;
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .src .mono {
    font-size: 12.5px;
  }
  .sep {
    width: 3px;
    height: 3px;
    margin: 0 4px;
    border-radius: 50%;
    background: var(--color-muted);
  }
  .status {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin: 2px 0 0;
    font-size: 14px;
    color: var(--color-ink);
  }
  .end {
    display: flex;
    gap: 10px;
  }
  .now {
    margin-top: 24px;
  }
  .for {
    margin-bottom: 14px;
  }
  .note {
    display: flex;
    align-items: center;
    gap: 10px;
    margin: 16px 0 0;
    padding: 12px 16px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
    font-size: 14px;
  }
  .note.own {
    flex-wrap: wrap;
    margin-top: 24px;
  }
  .note.own > span {
    flex: 1 1 320px;
    overflow-wrap: anywhere;
  }
  .note.own .mono {
    font-size: 13px;
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .card {
    display: grid;
    gap: 14px;
    padding: 22px 24px;
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-line);
    background: var(--color-surface);
  }
  /* The one look before an install (E-355): what the app gets, then Install. */
  .ready {
    display: grid;
    gap: 18px;
    padding: 24px 26px;
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-line-strong);
    background: var(--color-surface);
    box-shadow: var(--shadow-raised);
  }
  .rh {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 16px;
  }
  .rh > div:first-child {
    flex: 1;
    min-width: 260px;
  }
  .ready h2,
  .ch h2 {
    margin: 0;
    font-size: 22px;
    font-weight: 600;
    letter-spacing: -0.02em;
    color: var(--color-ink);
  }
  .rh p,
  .ch p {
    margin: 6px 0 0;
    max-width: 620px;
    font-size: 14px;
    color: var(--color-text);
  }
  .gets {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .gets li {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 34px;
    padding: 4px 12px 4px 10px;
    border-radius: var(--radius-control);
    border: 1px solid var(--color-line);
    background: var(--color-surface-2);
    color: var(--color-ink);
    font-size: 13.5px;
  }
  .gets .logos {
    display: inline-flex;
  }
  .gets li.left {
    padding: 0;
    border-color: var(--color-warn-edge);
    background: var(--color-warn-bg);
  }
  .left button {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 32px;
    padding: 4px 10px 4px 10px;
    border: 0;
    border-radius: inherit;
    background: none;
    color: var(--color-warn-text);
    font-size: 13.5px;
  }
  .left button:hover {
    color: var(--color-ink);
  }
  .left button:focus-visible {
    outline: 2px solid var(--color-agent);
    outline-offset: 2px;
  }
  .gets .logos :global(.logo + .logo) {
    margin-left: -5px;
  }
  .ch {
    display: flex;
    gap: 14px;
  }
  .badge {
    display: grid;
    place-items: center;
    flex: none;
    width: 38px;
    height: 38px;
    border-radius: 12px;
    background: var(--color-tile);
    color: var(--color-ink);
  }
  .badge.agent {
    background: var(--color-agent-tile);
    color: var(--color-agent-ink);
  }
  .ch p.q {
    font-size: 16px;
    line-height: 1.5;
    color: var(--color-ink);
  }
  .creds form {
    display: grid;
    gap: 14px;
    max-width: 640px;
  }
  .field small {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  /* ponytail: masked by -webkit-text-security (Chromium, Safari, current Firefox); a textarea keeps a PEM key's line breaks. */
  .cred-value {
    -webkit-text-security: disc;
    resize: vertical;
  }
  .cred {
    display: flex;
    align-items: center;
    gap: 8px;
    color: var(--color-ink);
  }
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }

  /* The phases and what happens in the one picked. */
  .phases {
    margin-top: 40px;
  }
  .panel {
    display: grid;
    gap: 18px;
    margin-top: 8px;
    padding: 22px 24px 24px;
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-line);
    background: var(--color-surface-2);
  }
  .ph {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
  }
  .ph h2 {
    margin: 0;
    font-size: 18px;
    font-weight: 600;
    color: var(--color-ink);
  }
  .dim {
    font-size: 13px;
    color: var(--color-muted);
  }
  .does {
    margin: -8px 0 0;
    max-width: 720px;
    font-size: 14px;
    color: var(--color-text);
  }
  .io {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
  .io > div {
    padding: 14px 16px;
    border-radius: var(--radius-box);
    border: 1px solid var(--color-line);
    background: var(--color-surface);
  }
  h3 {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 8px;
    margin: 0 0 10px;
    font-size: 12.5px;
    font-weight: 500;
    color: var(--color-muted);
  }
  h3 span {
    font-weight: 400;
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 7px 18px;
    margin: 0;
    font-size: 13.5px;
  }
  dl div {
    display: contents;
  }
  dt {
    color: var(--color-muted);
  }
  dd {
    margin: 0;
    color: var(--color-ink);
    overflow-wrap: anywhere;
  }
  dd a {
    color: var(--color-ink);
    text-decoration: underline;
    text-decoration-color: var(--color-line-strong);
    text-underline-offset: 3px;
  }
  .talk h3 {
    margin-bottom: 12px;
  }
  .record {
    display: grid;
    gap: 2px;
    margin: 0;
    padding: 0;
    list-style: none;
    border-left: 1.5px solid var(--color-line);
  }
  .record li {
    display: grid;
    grid-template-columns: 56px 130px minmax(0, 1fr);
    align-items: baseline;
    gap: 12px;
    padding: 6px 0 6px 14px;
    font-size: 13px;
    color: var(--color-ink);
  }
  .record time {
    font-size: 12px;
    color: var(--color-muted);
  }
  .record small {
    font-size: 12.5px;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }

  /* This deploy: who, what it is, and its actions. */
  .about {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-start;
    justify-content: space-between;
    gap: 16px;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .again {
    max-width: 640px;
    margin-top: 16px;
  }
  .problem {
    margin: 0;
    font-size: 13px;
    color: var(--color-warn-ink);
  }
  .hint {
    margin: 0;
    font-size: 13px;
    color: var(--color-text);
  }
  .manual {
    margin-top: 16px;
    max-width: 640px;
  }
  .manual summary {
    cursor: pointer;
    font-size: 13.5px;
    color: var(--color-text);
  }
  .manual .card {
    margin-top: 12px;
  }
  .empty.plain {
    padding: 0;
    margin-top: 24px;
  }
  @media (max-width: 860px) {
    .hero {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .end {
      grid-column: 1 / -1;
    }
    h1 {
      font-size: 30px;
    }
    .io {
      grid-template-columns: minmax(0, 1fr);
    }
    .record li {
      grid-template-columns: 48px minmax(0, 1fr);
    }
    .record small {
      grid-column: 2;
    }
  }
  @media (max-width: 640px) {
    .panel,
    .ready,
    .card {
      padding: 18px;
    }
  }
</style>
