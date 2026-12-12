<script lang="ts">
  // Move out with all data (E-507) and bring a cell here (E-508), for
  // admins: everything of the cell into a folder of the backup target, in
  // open formats, with what did not move and what to do about it; and the
  // exports of another cell in the same target, brought in with one click.
  // Shows only what the API delivers.
  import { onMount } from "svelte";
  import { api, must } from "../lib/api/client";
  import type { components, paths } from "../lib/api/schema";
  import { bytes as big } from "../lib/change";
  import { ago } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Failure from "../lib/ui/Failure.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import type { IconName } from "../lib/ui/icons";
  import Logo from "../lib/ui/Logo.svelte";
  import Segmented from "../lib/ui/Segmented.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Tile from "../lib/ui/Tile.svelte";

  type Exports = components["schemas"]["Exports"];
  type Export = components["schemas"]["Export"];
  type Preview = components["schemas"]["MoveInPreview"];
  type Move = components["schemas"]["MoveIn"];
  type Invite = paths["/v0/move-in/invites"]["post"]["responses"]["200"]["content"]["application/json"][number];

  let list = $state<Exports | null>(null);
  let move = $state<Move | null>(null);
  let failed = $state("");
  const message = (e: unknown) => (e instanceof Error ? e.message : String(e));
  const bytes = (n = 0) => (n >= 1 << 20 ? big(n) : n >= 1024 ? `${Math.round(n / 1024)} KB` : `${n} bytes`);
  const plural = (n: number, one: string, many: string) => `${n.toLocaleString()} ${n === 1 ? one : many}`;
  const upper = (t: string) => (t ? t[0]!.toUpperCase() + t.slice(1) : t);

  async function load() {
    try {
      const [l, m] = await Promise.all([api.GET("/v0/exports"), api.GET("/v0/move-in")]);
      list = must(l);
      move = must(m);
      failed = "";
    } catch (e) {
      failed = message(e);
    }
  }
  const live = (p?: string) => p === "Pending" || p === "Running";
  let writing = $derived(list?.exports.some((x) => live(x.phase)) ?? false);
  let moving = $derived(move?.run?.phase === "Running" || (move?.apps ?? []).some((a) => live(a.phase)));
  onMount(() => void load());
  $effect(() => {
    const t = setInterval(load, writing || moving ? 3000 : 20000);
    return () => clearInterval(t);
  });

  let latest = $derived(list?.exports[0]);
  let older = $derived(list?.exports.slice(1) ?? []);

  // The parts of an export as people name them, each with its size.
  const partNames: Record<string, [string, IconName]> = {
    manifests: ["App settings", "apps"],
    people: ["People", "users"],
    groups: ["Groups and departments", "building"],
    settings: ["Cell settings", "wrench"],
    knowledge: ["Knowledge", "book"],
    mail: ["Mail", "mail"],
  };
  const appBytes = (a: Export["apps"][number]) => (a.bytes ?? 0) + (a.databaseBytes ?? 0) + (a.bucketBytes ?? 0);
  function partLine(p: Export["parts"][number]): string {
    if (p.phase === "Failed") return p.message ? "" : "failed";
    if (p.message && !p.count) return p.message;
    const n = p.count ?? 0;
    switch (p.name) {
      case "mail":
        return `${n} ${n === 1 ? "mailbox" : "mailboxes"}, ${(p.messages ?? 0).toLocaleString()} messages`;
      case "people":
        return `${n} ${n === 1 ? "person" : "people"}, as a spreadsheet`;
      case "groups":
        return `${n} ${n === 1 ? "group" : "groups"} with their members`;
      case "knowledge":
        return `${n} ${n === 1 ? "entry" : "entries"}, one Markdown file each`;
      case "manifests":
        return `${n} ${n === 1 ? "app" : "apps"}, as any cell installs them`;
    }
    return "backups, updates, sign-in rules";
  }
  function appLine(a: Export["apps"][number]): string {
    if (a.phase === "Failed") return a.message ? "" : "failed";
    if (live(a.phase) || !a.phase) return a.message || "waiting";
    const bits = a.volumes?.length ? [plural(a.files ?? 0, "file", "files")] : [];
    if (a.database) bits.push(`its ${a.database === "postgres" ? "PostgreSQL" : a.database === "mysql" ? "MySQL" : "MariaDB"} database as SQL`);
    if (a.bucket) bits.push(plural(a.bucketObjects ?? 0, "stored object", "stored objects"));
    if (a.keys) bits.push(plural(a.keys, "key", "keys"));
    return upper(bits.length ? bits.join(", ") : (a.message ?? ""));
  }
  // The share of each part in the whole, for the strip on top.
  function strip(x: Export): { label: string; size: number; tone: string }[] {
    const apps = x.apps.reduce((s, a) => s + appBytes(a), 0);
    const mail = x.parts.find((p) => p.name === "mail")?.bytes ?? 0;
    const rest = x.parts.filter((p) => p.name !== "mail").reduce((s, p) => s + (p.bytes ?? 0), 0);
    return [
      { label: "Apps", size: apps, tone: "apps" },
      { label: "Mail", size: mail, tone: "mail" },
      { label: "People, knowledge, settings", size: rest, tone: "rest" },
    ].filter((s) => s.size > 0);
  }
  function headline(x: Export): string {
    if (live(x.phase)) {
      const done = x.apps.filter((a) => a.phase === "Completed").length;
      return x.apps.length ? `Writing the export: ${done} of ${x.apps.length} apps` : "Writing the export";
    }
    if (x.phase === "Failed") return "The export is not complete";
    return `Everything, ${bytes(x.bytes)}`;
  }
  const when = (x: Export) => (x.completed ? `Finished ${ago(x.completed)}` : x.started ? `Started ${ago(x.started)}` : "Starting");

  let starting = $state(false);
  let startError = $state("");
  async function exportAll() {
    if (starting) return;
    starting = true;
    startError = "";
    try {
      must(await api.POST("/v0/exports"));
      await load();
    } catch (e) {
      startError = message(e);
    } finally {
      starting = false;
    }
  }

  // The export as one zip. The browser keeps a large file on disk while it
  // comes; copying from the backup target is faster for many gigabytes.
  let fetching = $state("");
  let fetchError = $state("");
  async function download(folder: string) {
    if (fetching) return;
    fetching = folder;
    fetchError = "";
    try {
      const r = await api.GET("/v0/exports/{folder}/download", { params: { path: { folder } }, parseAs: "blob" });
      const blob = must(r) as unknown as Blob;
      const a = document.createElement("a");
      a.href = URL.createObjectURL(blob);
      a.download = `${folder}.zip`;
      a.click();
      URL.revokeObjectURL(a.href);
    } catch (e) {
      fetchError = message(e);
    } finally {
      fetching = "";
    }
  }

  let removing = $state("");
  async function remove(folder: string) {
    if (!confirm(`Delete export ${folder} from the backup target? This cannot be undone.`)) return;
    removing = folder;
    fetchError = "";
    try {
      must(await api.DELETE("/v0/exports/{folder}", { params: { path: { folder } } }));
      await load();
    } catch (e) {
      fetchError = message(e);
    } finally {
      removing = "";
    }
  }

  const schedules = [
    ["", "By hand"],
    ["month", "Every month"],
    ["quarter", "Every quarter"],
  ] as const;
  let scheduleError = $state("");
  async function schedule(every: "" | "month" | "quarter") {
    scheduleError = "";
    try {
      must(await api.PUT("/v0/exports/schedule", { body: { every } }));
      await load();
    } catch (e) {
      scheduleError = message(e);
    }
  }

  // Bringing a cell here: check first, then everything at once.
  let checking = $state("");
  let preview = $state<Preview | null>(null);
  let checkError = $state("");
  async function check(folder: string) {
    checking = folder;
    checkError = "";
    preview = null;
    try {
      preview = must(await api.POST("/v0/move-in/check", { body: { folder } }));
    } catch (e) {
      checkError = message(e);
    } finally {
      checking = "";
    }
  }
  let bringing = $state(false);
  let bringError = $state("");
  async function bring() {
    if (!preview || bringing) return;
    bringing = true;
    bringError = "";
    try {
      must(await api.POST("/v0/move-in", { body: { folder: preview.folder } }));
      preview = null;
      await load();
    } catch (e) {
      bringError = message(e);
    } finally {
      bringing = false;
    }
  }
  const stepNames: Record<string, [string, IconName]> = {
    groups: ["Groups and departments", "building"],
    people: ["People", "users"],
    settings: ["Cell settings", "wrench"],
    knowledge: ["Knowledge", "book"],
    mail: ["Mail", "mail"],
    apps: ["Apps", "apps"],
  };
  const appState = { bring: "Comes with its data", here: "Stays as it is", skip: "Cannot come" } as const;
  const phaseTag = (p?: string) => (p === "Completed" || p === "Succeeded" ? "ok" : p === "Failed" ? "warn" : "neutral");
  const phaseWord = (p?: string) => (p === "Completed" || p === "Succeeded" ? "Done" : p === "Failed" ? "Failed" : p === "Running" ? "Running" : "Waiting");

  let inviting = $state(false);
  let invites = $state<Invite[] | null>(null);
  let inviteError = $state("");
  async function invite() {
    if (inviting) return;
    inviting = true;
    inviteError = "";
    try {
      invites = must(await api.POST("/v0/move-in/invites"));
      await load();
    } catch (e) {
      inviteError = message(e);
    } finally {
      inviting = false;
    }
  }
</script>

{#if failed}<p class="fail" role="alert">{failed}</p>{/if}

{#if list}
  <section class="sec" aria-labelledby="h-out">
    <div class="sec-head">
      <h2 id="h-out">Take everything out</h2>
      <span>Every app with its data, the mail, the people, the knowledge and the settings, in formats that open without us.</span>
    </div>
    <div class="out">
      {#if !list.target.configured}
        <div class="where">
          <Tile icon="download" tone="warn" size={40} />
          <span class="wn">
            <strong>Set a backup target first</strong>
            <small>An export is written into the backup target, beside the backups. Without one there is nowhere to put it.</small>
          </span>
        </div>
      {:else if latest}
        <div class="where">
          <Tile icon="download" tone={latest.phase === "Failed" ? "warn" : latest.phase === "Completed" ? "ok" : "neutral"} pulse={live(latest.phase)} size={40} />
          <span class="wn">
            <strong>{headline(latest)}</strong>
            <small>{when(latest)}{latest.by ? `, by ${latest.by}` : latest.scheduled ? ", on schedule" : ""}. In <code class="mono">exports/{latest.folder}</code> of {list.target.where}.</small>
            {#if latest.phase === "Failed" && latest.message}<small class="why">{latest.message}</small>{/if}
          </span>
          {#if latest.phase === "Completed"}
            <Button kind="outline" size="sm" disabled={!!fetching} onclick={() => download(latest!.folder)}><Icon name="download" size={14} /> {fetching === latest.folder ? "Downloading..." : "Download"}</Button>
          {/if}
        </div>
        {#if strip(latest).length && !live(latest.phase)}
          {@const parts = strip(latest)}
          {@const total = parts.reduce((s, p) => s + p.size, 0)}
          <div class="strip" role="img" aria-label={parts.map((p) => `${p.label} ${bytes(p.size)}`).join(", ")}>
            {#each parts as p (p.tone)}<span class={p.tone} style:flex-grow={Math.max(p.size / total, 0.04)}></span>{/each}
          </div>
          <ul class="legend">
            {#each parts as p (p.tone)}<li><span class="dot {p.tone}"></span>{p.label} <strong>{bytes(p.size)}</strong></li>{/each}
          </ul>
        {/if}
        {@const done = latest.apps.filter((a) => a.phase === "Completed")}
        {@const bad = latest.apps.filter((a) => a.phase === "Failed").length}
        <ul class="parts">
          {#if latest.apps.length}
            <li class="group">
              <details open={live(latest.phase) || bad > 0}>
                <summary>
                  <span class="logos">{#each latest.apps.slice(0, 5) as a (a.name)}<Logo app={{ name: a.name }} title={a.title || a.name} size={22} />{/each}</span>
                  <span class="pn"
                    ><strong>{plural(latest.apps.length, "app", "apps")}</strong><small class:msg={bad > 0}
                      >{bad ? `${bad} failed` : live(latest.phase) ? `${done.length} copied` : "Each with its files, database and stored objects"}; open for each one</small
                    ></span
                  >
                  {#if !live(latest.phase) && !bad}<span class="size">{bytes(done.reduce((s, a) => s + appBytes(a), 0))}</span><span class="ok" title="In the backup target, checked"><Icon name="check" size={14} stroke={2.4} /></span>{/if}
                  <span class="turn"><Icon name="right" size={13} stroke={2} /></span>
                </summary>
                <ul class="parts inner">
                  {#each latest.apps as a (a.name)}
                    <li class:failed={a.phase === "Failed" && a.message}>
                      <Logo app={{ name: a.name }} title={a.title || a.name} size={26} />
                      <span class="pn"><strong>{a.title || a.name}</strong><small class:msg={a.phase === "Failed"}>{appLine(a)}</small></span>
                      {#if a.phase === "Completed"}<span class="size">{bytes(appBytes(a))}</span><span class="ok" title="In the backup target, checked"><Icon name="check" size={14} stroke={2.4} /></span>
                      {:else}<Tag tone={phaseTag(a.phase)}>{phaseWord(a.phase)}</Tag>{/if}
                      {#if a.phase === "Failed" && a.message}<div class="failbox"><Failure error={a.message} doing={`the export of ${a.title || a.name}`} onretry={exportAll} /></div>{/if}
                    </li>
                  {/each}
                </ul>
              </details>
            </li>
          {/if}
          {#each latest.parts as p (p.name)}
            <li class:failed={p.phase === "Failed" && p.message}>
              <span class="pi"><Icon name={partNames[p.name]?.[1] ?? "file"} size={15} /></span>
              <span class="pn"><strong>{partNames[p.name]?.[0] ?? p.name}</strong><small class:msg={p.phase === "Failed"}>{partLine(p)}</small></span>
              {#if p.phase === "Completed"}<span class="size">{p.bytes ? bytes(p.bytes) : ""}</span><span class="ok" title="Written and checked"><Icon name="check" size={14} stroke={2.4} /></span>
              {:else}<Tag tone={phaseTag(p.phase)}>{phaseWord(p.phase)}</Tag>{/if}
              {#if p.phase === "Failed" && p.message}<div class="failbox"><Failure error={p.message} doing={`the export of ${partNames[p.name]?.[0] ?? p.name}`} onretry={exportAll} /></div>{/if}
            </li>
          {/each}
        </ul>
        {#if latest.left.length}
          <details class="left">
            <summary><Icon name="right" size={13} stroke={2} /> What does not move, and what to do <span class="n">{latest.left.length}</span></summary>
            <ul>
              {#each latest.left as l (l.what)}
                <li><strong>{l.what}</strong><small>{upper(l.why)}. {l.todo}.</small></li>
              {/each}
            </ul>
          </details>
        {/if}
      {:else}
        <div class="where">
          <Tile icon="download" size={40} />
          <span class="wn">
            <strong>No export yet</strong>
            <small>One click writes everything into <code class="mono">exports/</code> of {list.target.where}. Apps keep running; each pauses only as long as its backup does.</small>
          </span>
        </div>
      {/if}
      {#if list.target.configured}
        <div class="act">
          <Button size="lg" disabled={starting || writing} onclick={exportAll}>{writing ? "Writing..." : starting ? "Starting..." : "Export everything"}</Button>
          <span class="every">
            <Segmented label="Export by itself" value={(list.every || "") as "" | "month" | "quarter"} options={schedules} onpick={schedule} />
            <small>{list.every ? "The newest 4 stay; older ones go." : "Or every month or quarter, for safekeeping or an auditor."}</small>
          </span>
        </div>
        <p class="plain"><Icon name="lock" size={14} /> The export is not encrypted: whoever reads the backup target reads it. A README in the folder says what is where.</p>
      {/if}
      {#if startError}<p class="fail" role="alert">{startError}</p>{/if}
      {#if scheduleError}<p class="fail" role="alert">{scheduleError}</p>{/if}
      {#if fetchError}<p class="fail" role="alert">{fetchError}</p>{/if}
    </div>
    {#if older.length}
      <ul class="list older">
        {#each older as x (x.name)}
          <li class="row">
            <span class="pn"><strong class="mono">{x.folder}</strong><small>{when(x)}{x.scheduled ? ", on schedule" : x.by ? `, by ${x.by}` : ""}{x.phase === "Completed" ? `, ${bytes(x.bytes)}` : ""}</small></span>
            {#if x.phase !== "Completed"}<Tag tone={phaseTag(x.phase)}>{phaseWord(x.phase)}</Tag>{/if}
            {#if x.phase === "Completed"}<Button kind="plain" size="sm" disabled={!!fetching} onclick={() => download(x.folder)}>{fetching === x.folder ? "Downloading..." : "Download"}</Button>{/if}
            {#if !live(x.phase)}<Button kind="plain" size="sm" disabled={removing === x.folder} onclick={() => remove(x.folder)}>Delete</Button>{/if}
          </li>
        {/each}
      </ul>
    {/if}
    {#if list.leftovers.length}
      <div class="unfinished">
        <p class="lh">
          <Icon name="alert" size={14} />
          <span><strong>{plural(list.leftovers.length, "unfinished folder", "unfinished folders")} in the backup target</strong> Nothing uses {list.leftovers.length === 1 ? "it" : "them"}, and no cell can bring {list.leftovers.length === 1 ? "it" : "them"} in. Delete {list.leftovers.length === 1 ? "it" : "one"} unless another cell writes an export into this target right now.</span>
        </p>
        <ul class="list older">
          {#each list.leftovers as l (l.folder)}
            <li class="row">
              <span class="pn"><strong class="mono">{l.folder}</strong><small>{l.why}</small></span>
              <Button kind="plain" size="sm" disabled={removing === l.folder} onclick={() => remove(l.folder)}>{removing === l.folder ? "Deleting..." : "Delete"}</Button>
            </li>
          {/each}
        </ul>
      </div>
    {/if}
  </section>

  <section class="sec" aria-labelledby="h-in">
    <div class="sec-head">
      <h2 id="h-in">Bring a cell here</h2>
      <span>The exports of another cell in this backup target: its apps, data, people and mail come in with one click.</span>
    </div>
    {#if move?.run}
      {@const run = move.run}
      <div class="out">
        <div class="where">
          <Tile icon="download" tone={run.phase === "Failed" ? "warn" : run.phase === "Completed" && !moving ? "ok" : "neutral"} pulse={moving} size={40} />
          <span class="wn">
            <strong>{moving ? `Bringing ${run.from} here` : run.phase === "Failed" ? `${run.from} came in, with gaps` : `${run.from} is here`}</strong>
            <small>Started {ago(run.started)} by {run.by}, from <code class="mono">{run.folder}</code>.</small>
          </span>
        </div>
        <ul class="parts">
          {#each run.steps as st (st.name)}
            <li>
              <span class="pi"><Icon name={stepNames[st.name]?.[1] ?? "file"} size={15} /></span>
              <span class="pn">
                <strong>{stepNames[st.name]?.[0] ?? st.name}</strong>
                <small class:msg={st.phase === "Failed"}>{st.message || (st.total ? `${st.done.toLocaleString()} of ${st.total.toLocaleString()}` : st.phase === "Completed" ? "nothing to bring" : "")}</small>
              </span>
              {#if st.phase === "Completed"}<span class="ok"><Icon name="check" size={14} stroke={2.4} /></span>{:else}<Tag tone={phaseTag(st.phase)}>{phaseWord(st.phase)}</Tag>{/if}
            </li>
          {/each}
          {#each move.apps as a (a.name)}
            <li class="sub">
              <Logo app={{ name: a.name }} title={a.title} size={22} />
              <span class="pn"><strong>{a.title}</strong><small class:msg={a.phase === "Failed"}>{a.message || (a.phase === "Succeeded" ? "running, with its data" : "")}</small></span>
              <Tag tone={phaseTag(a.phase)}>{phaseWord(a.phase)}</Tag>
            </li>
          {/each}
        </ul>
        {#if move.waiting.length || invites}
          <div class="invite">
            <span class="wn">
              <strong>{move.waiting.length ? `${move.waiting.length} ${move.waiting.length === 1 ? "person has" : "people have"} not signed in yet` : "Everyone has an invite"}</strong>
              <small>Passwords never leave a cell: each person sets a new one, and a second factor where the cell asks for one. Apps know them as before.</small>
            </span>
            {#if move.waiting.length}<Button size="sm" disabled={inviting} onclick={invite}>{inviting ? "Sending..." : "Send the invites"}</Button>{/if}
          </div>
          {#if invites}
            <ul class="parts invites">
              {#each invites as i (i.username)}
                <li>
                  <span class="pi"><Icon name="user" size={15} /></span>
                  <span class="pn">
                    <strong>{i.username}</strong>
                    <small class:msg={!!i.error}>{i.error ? i.error : i.mailed ? "Invite mailed, valid for 7 days" : "No mail: hand over this one-time password with the console's address"}</small>
                  </span>
                  {#if i.password}<code class="mono pw">{i.password}</code>{/if}
                </li>
              {/each}
            </ul>
          {/if}
        {/if}
        {#if inviteError}<p class="fail" role="alert">{inviteError}</p>{/if}
      </div>
    {/if}
    {#if list.found.length}
      <ul class="list">
        {#each list.found as f (f.folder)}
          <li class="row found">
            <Tile icon="cell" size={32} />
            <span class="pn">
              <strong>{f.cell}</strong>
              <small>Exported {ago(f.completed)}: {plural(f.apps, "app", "apps")}, {plural(f.people, "person", "people")}, {plural(f.mailboxes, "mailbox", "mailboxes")}, {bytes(f.bytes)}</small>
            </span>
            <Button kind="outline" size="sm" disabled={!!checking || moving} onclick={() => check(f.folder)}>{checking === f.folder ? "Reading..." : "Look inside"}</Button>
          </li>
        {/each}
      </ul>
    {:else if !move?.run}
      <p class="plain">
        {list.target.configured
          ? "No other cell's export is in this backup target. To move a cell here, export it there into this same target; it shows up here."
          : "Set the backup target the other cell used: its exports show up here."}
      </p>
    {/if}
    {#if list.foundError}<p class="fail" role="alert">The exports in the backup target could not be read: {list.foundError}</p>{/if}
    {#if checkError}<p class="fail" role="alert">{checkError}</p>{/if}
  </section>
{/if}

{#if preview}
  {@const p = preview}
  <Drawer title="Bring {p.from} here" subtitle="Exported {ago(p.completed)}. Nothing changes until you bring it in." onclose={() => (preview = null)}>
    <div class="pv">
      <ul class="parts">
        {#each p.apps as a (a.name)}
          <li>
            <Logo app={{ name: a.name }} title={a.title} size={26} />
            <span class="pn"><strong>{a.title}</strong><small class:msg={a.what === "skip"}>{a.why ? upper(a.why) : bytes(a.bytes)}</small></span>
            <Tag tone={a.what === "bring" ? "ok" : a.what === "skip" ? "warn" : "neutral"}>{appState[a.what]}</Tag>
          </li>
        {/each}
        <li>
          <span class="pi"><Icon name="users" size={15} /></span>
          <span class="pn"><strong>People</strong><small
              >{p.people.new} new{p.people.admins.length ? `, of them admins: ${p.people.admins.join(", ")}` : ""}{p.people.here.length
                ? `; ${p.people.here.join(", ")} ${p.people.here.length === 1 ? "is" : "are"} here already and keep the account they have here, which apps see as new`
                : ""}. Each sets a new password from an invite.</small
            ></span>
        </li>
        <li>
          <span class="pi"><Icon name="building" size={15} /></span>
          <span class="pn"><strong>Groups and departments</strong><small>{p.groups} with their members</small></span>
        </li>
        <li>
          <span class="pi"><Icon name="mail" size={15} /></span>
          <span class="pn"><strong>Mail</strong><small class:msg={!!p.mail.why}>{p.mail.why || `${p.mail.mailboxes} mailboxes, ${p.mail.messages.toLocaleString()} messages, ${bytes(p.mail.bytes)}`}</small></span>
        </li>
        <li>
          <span class="pi"><Icon name="book" size={15} /></span>
          <span class="pn"><strong>Knowledge</strong><small>{p.knowledge} entries, with their owners and readers</small></span>
        </li>
        <li>
          <span class="pi"><Icon name="wrench" size={15} /></span>
          <span class="pn"><strong>Cell settings</strong><small>{p.settings ? "How long backups stay, the update window, the sign-in rules" : "Not in the export"}</small></span>
        </li>
      </ul>
      {#if p.left.length}
        <details class="left" open>
          <summary><Icon name="right" size={13} stroke={2} /> What does not come, and what to do <span class="n">{p.left.length}</span></summary>
          <ul>
            {#each p.left as l (l.what)}<li><strong>{l.what}</strong><small>{l.todo}.</small></li>{/each}
          </ul>
        </details>
      {/if}
      {#if bringError}<p class="fail" role="alert">{bringError}</p>{/if}
      <div><Button size="lg" disabled={bringing || !p.apps.some((a) => a.what === "bring") && !p.people.new} onclick={bring}>{bringing ? "Starting..." : "Bring it all in"}</Button></div>
    </div>
  </Drawer>
{/if}

<style>
  .out {
    border-radius: var(--radius-panel);
    border: 1px solid var(--color-line);
    background: var(--color-surface);
    overflow: hidden;
  }
  .where,
  .invite {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 22px 24px;
    background: var(--color-surface-2);
  }
  .invite {
    border-top: 1px solid var(--color-hairline);
    background: none;
  }
  /* On a phone the button goes below the text instead of squeezing it. */
  .wn {
    flex: 1 1 220px;
    min-width: 0;
  }
  .wn strong,
  .wn small {
    display: block;
  }
  .wn strong {
    font-size: 16px;
    font-weight: 500;
  }
  .invite .wn strong {
    font-size: 14px;
  }
  .wn small {
    margin-top: 2px;
    font-size: 13px;
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
  .wn small.why {
    width: fit-content;
    margin-top: 6px;
    padding: 6px 10px;
    border-radius: var(--radius-control);
    background: var(--color-warn-bg);
    color: var(--color-warn-text);
  }
  /* What the export holds, by size: apps, mail, the rest. */
  .strip {
    display: flex;
    gap: 3px;
    height: 10px;
    margin: 18px 24px 0;
  }
  .strip span {
    flex-basis: 0;
    border-radius: 3px;
  }
  .apps {
    background: var(--color-ink);
  }
  .mail {
    background: var(--color-ok-dot);
  }
  .rest {
    background: var(--color-line-strong);
  }
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    margin: 10px 24px 0;
    padding: 0;
    list-style: none;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .legend li {
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .legend strong {
    font-weight: 500;
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 2px;
  }
  .parts {
    margin: 0;
    padding: 8px 24px 12px;
    list-style: none;
  }
  .parts li {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 44px;
    padding: 6px 0;
    border-top: 1px solid var(--color-hairline);
    font-size: 13px;
  }
  .parts li:first-child {
    border-top: 0;
  }
  .parts li.failed {
    flex-wrap: wrap;
  }
  .failed .pn {
    flex-basis: 0;
  }
  .failbox {
    flex: 1 0 100%;
  }
  .failbox :global(.failure) {
    margin: 0 0 4px;
  }
  .parts li.sub {
    padding-left: 34px;
  }
  .parts li.group {
    display: block;
    padding: 0;
  }
  .group summary {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 52px;
    padding: 6px 0;
    cursor: pointer;
    list-style: none;
  }
  .group summary::-webkit-details-marker {
    display: none;
  }
  .group .turn {
    display: flex;
    color: var(--color-muted);
    transition: transform 0.16s ease;
  }
  .group details[open] .turn {
    transform: rotate(90deg);
  }
  .logos {
    display: flex;
    gap: 4px;
  }
  .parts.inner {
    padding: 0 0 6px 20px;
  }
  .pi {
    flex: none;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 26px;
    height: 26px;
    border-radius: 8px;
    background: var(--color-tile);
    color: var(--color-text);
  }
  .pn {
    flex: 1;
    min-width: 0;
  }
  .pn strong,
  .pn small {
    display: block;
  }
  .pn strong {
    font-weight: 500;
  }
  .pn small {
    color: var(--color-muted);
    overflow-wrap: anywhere;
  }
  .pn small.msg {
    color: var(--color-warn-text);
  }
  .size {
    font-size: 12.5px;
    color: var(--color-text);
    font-variant-numeric: tabular-nums;
  }
  .ok {
    display: flex;
    color: var(--color-ok);
  }
  .left {
    margin: 0 24px 16px;
    border-radius: var(--radius-control);
    border: 1px solid var(--color-line);
    background: var(--color-surface-2);
  }
  .left summary {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 10px 14px;
    font-size: 13px;
    cursor: pointer;
    list-style: none;
  }
  .left summary::-webkit-details-marker {
    display: none;
  }
  .left[open] summary :global(svg) {
    transform: rotate(90deg);
  }
  .left .n {
    margin-left: auto;
    color: var(--color-muted);
  }
  .left ul {
    list-style: none;
    margin: 0;
    padding: 0 14px 12px 35px;
    display: grid;
    gap: 10px;
    font-size: 13px;
  }
  .left strong,
  .left small {
    display: block;
  }
  .left strong {
    font-weight: 500;
  }
  .left small {
    color: var(--color-text);
  }
  .act {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 14px 20px;
    padding: 16px 24px;
    border-top: 1px solid var(--color-hairline);
  }
  .every {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
  }
  .every small {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .plain {
    display: flex;
    align-items: center;
    gap: 8px;
    margin: 0;
    padding: 0 24px 18px;
    font-size: 13px;
    color: var(--color-text);
  }
  section > .plain {
    padding: 0;
  }
  .older {
    margin-top: 12px;
  }
  .unfinished {
    margin-top: 20px;
  }
  .lh {
    display: flex;
    gap: 8px;
    align-items: baseline;
    margin: 0 0 4px;
    color: var(--color-warn-text);
    font-size: 13px;
  }
  .lh strong {
    margin-right: 4px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 22px;
  }
  .found + .found,
  .older .row + .row {
    border-top: 1px solid var(--color-hairline);
  }
  .pw {
    padding: 4px 8px;
    border-radius: var(--radius-control);
    background: var(--color-surface-2);
    font-size: 12.5px;
  }
  .pv {
    display: grid;
    gap: 16px;
  }
  .pv .parts {
    padding: 0;
  }
  .pv .left {
    margin: 0;
  }
  .fail {
    margin: 12px 0 0;
  }
  .out .fail {
    margin: 0 24px 16px;
  }
  @media (max-width: 720px) {
    .where,
    .invite {
      flex-wrap: wrap;
      padding: 18px 16px;
    }
    .parts {
      padding: 6px 16px 10px;
    }
    .strip,
    .legend {
      margin-left: 16px;
      margin-right: 16px;
    }
    .left {
      margin: 0 16px 14px;
    }
    .act {
      padding: 14px 16px;
    }
    .plain {
      padding: 0 16px 16px;
    }
    .row {
      flex-wrap: wrap;
      padding: 12px 16px;
    }
    .parts li.sub {
      padding-left: 0;
    }
    .logos {
      display: none;
    }
    .parts.inner {
      padding-left: 0;
    }
  }
</style>
