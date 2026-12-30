<script lang="ts">
  // Take it along (E-507) and bring a cell here (E-508, E-522), for admins:
  // everything of the cell into a folder of the backup target in open
  // formats, with what did not move and what to do about it; another
  // cell's exports in the same target, or a lost cell's apps from their
  // backups, brought in with one click. Each app comes as connected steps
  // and ends with a receipt or a failure that says why and what to do.
  import { byWhom, personName } from "../../lib/who";
  import { api, ApiError, must } from "../../lib/api/client";
  import { upToDate } from "../../lib/visit.svelte";
  import type { components, paths } from "../../lib/api/schema";
  import { bytes as big } from "../../lib/change";
  import { logoKeys, mark } from "../../lib/logos";
  import { plainOf, plural, quoted, sentenceOf } from "../../lib/text";
  import { SAVING, saveExport } from "../../lib/save";
  import { ago } from "../../lib/time";
  import { takeSheet } from "../../lib/emergency";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Along from "./Along.svelte";

  type S = components["schemas"];
  type Export = S["Export"];
  type MoveApp = S["MoveApp"];
  type Invite = paths["/v0/move-in/invites"]["post"]["responses"]["200"]["content"]["application/json"][number];
  let { apps = [], bring: only = false }: { apps?: S["App"][]; /** Only the way in: the first setup of a new cell (E-652). */ bring?: boolean } = $props();

  let list = $state<S["Exports"] | null>(null);
  let move = $state<S["MoveIn"] | null>(null);
  let found = $state<S["FoundBackups"] | null>(null);
  let failed = $state<unknown>(null);
  async function load() {
    try {
      const [l, m, f] = await Promise.all([api.GET("/v0/exports"), api.GET("/v0/move-in"), api.GET("/v0/move-in/backups")]);
      list = must(l);
      move = must(m);
      found = must(f);
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  const live = (p?: string) => p === "Pending" || p === "Running";
  const writing = $derived(list?.exports.some((x) => live(x.phase)) ?? false);
  const moving = $derived(move?.run?.phase === "Running" || (move?.apps ?? []).some((a) => live(a.phase)));
  upToDate(load, { every: () => (writing || moving || found?.looking ? 3000 : 20000) });

  const bytes = (n = 0) => (n >= 1 << 20 ? big(n) : n >= 1024 ? `${Math.round(n / 1024)} KB` : `${n} bytes`);
  const upper = (t: string) => (t ? t[0]!.toUpperCase() + t.slice(1) : t);
  const logo = (name: string) => {
    const a = apps.find((x) => x.name === name);
    return mark(logoKeys(a ?? { name }));
  };

  // One error line per action, with its retry.
  let tried = $state<Record<string, { error: unknown; again?: () => void }>>({});
  let doing = $state("");
  async function act(key: string, run: () => Promise<void>) {
    doing = key;
    delete tried[key];
    try {
      await run();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      doing = "";
    }
  }

  // What the person holds names the server this cell came from.
  let sheetFile = $state("");
  const newSheet = () => act("sheet", async () => void (sheetFile = await takeSheet()));

  const latest = $derived(list?.exports[0]);
  const older = $derived(list?.exports.slice(1) ?? []);
  const partNames: Record<string, [string, IconName]> = {
    manifests: ["App settings", "apps"],
    people: ["People", "team"],
    groups: ["Groups and departments", "team"],
    settings: ["Cell settings", "set"],
    knowledge: ["Knowledge", "know"],
    mail: ["Mail", "mail"],
    apps: ["Apps", "apps"],
  };
  const appBytes = (a: Export["apps"][number]) => (a.bytes ?? 0) + (a.databaseBytes ?? 0) + (a.bucketBytes ?? 0);
  function partLine(p: Export["parts"][number]): string {
    if (p.phase === "Failed") return p.message ? sentenceOf(plainOf(p.message)) : "failed";
    if (p.message && !p.count) return p.message;
    const n = p.count ?? 0;
    switch (p.name) {
      case "mail":
        return `${plural(n, "mailbox", "mailboxes")}, ${(p.messages ?? 0).toLocaleString("en")} messages`;
      case "people":
        return `${plural(n, "person", "people")}, as a spreadsheet`;
      case "groups":
        return `${plural(n, "group")} with their members`;
      case "knowledge":
        return `${plural(n, "entry", "entries")}, one Markdown file each`;
      case "manifests":
        return `${plural(n, "app")}, as any cell installs them`;
    }
    return "backups, updates, sign-in rules";
  }
  function appLine(a: Export["apps"][number]): string {
    if (a.phase === "Failed") return a.message ? sentenceOf(plainOf(a.message)) : "failed";
    if (live(a.phase) || !a.phase) return a.message || "waiting";
    const bits = a.volumes?.length ? [plural(a.files ?? 0, "file")] : [];
    if (a.database) bits.push(`its ${a.database === "postgres" ? "PostgreSQL" : a.database === "mysql" ? "MySQL" : "MariaDB"} database as SQL`);
    if (a.bucket) bits.push(plural(a.bucketObjects ?? 0, "stored object"));
    if (a.keys) bits.push(plural(a.keys, "key"));
    if (a.seal) bits.push("encrypted");
    return upper(bits.length ? bits.join(", ") : (a.message ?? ""));
  }
  // The share of each part in the whole, for the bar on top.
  function strip(x: Export) {
    const appsB = x.apps.reduce((s, a) => s + appBytes(a), 0);
    const mailB = x.parts.find((p) => p.name === "mail")?.bytes ?? 0;
    const rest = x.parts.filter((p) => p.name !== "mail").reduce((s, p) => s + (p.bytes ?? 0), 0);
    return [
      { label: "Apps", size: appsB, tone: "a" },
      { label: "Mail", size: mailB, tone: "m" },
      { label: "People, knowledge, settings", size: rest, tone: "r" },
    ].filter((s) => s.size > 0);
  }
  function headline(x: Export): string {
    if (live(x.phase)) {
      const done = x.apps.filter((a) => a.phase === "Completed").length;
      return x.apps.length ? `Writing: ${done} of ${plural(x.apps.length, "app")}` : "Writing the export";
    }
    return x.phase === "Failed" ? "The export is not complete" : `Everything, ${bytes(x.bytes)}`;
  }
  const whenOf = (x: Export) => (x.completed ? `finished ${ago(x.completed)}` : x.started ? `started ${ago(x.started)}` : "starting");
  const byOf = (x: Export) => (x.scheduled ? ", on schedule" : x.by ? `, by ${byWhom(x.by)}` : "");

  const exportAll = () => act("export", async () => (must(await api.POST("/v0/exports")), await load()));
  type Every = "" | "month" | "quarter";
  const schedule = (every: Every) => act("every", async () => (must(await api.PUT("/v0/exports/schedule", { body: { every } })), await load()));
  // The export as one zip; copying from the backup target is faster for many gigabytes.
  let saving = $state<Record<string, boolean>>({});
  const download = (folder: string) => act(`dl:${folder}`, async () => ((saving[folder] = false), await saveExport(folder), void (saving[folder] = true)));
  let removing = $state("");
  const remove = (folder: string) => act(`rm:${folder}`, async () => (must(await api.DELETE("/v0/exports/{folder}", { params: { path: { folder } } })), (removing = ""), await load()));

  // An export no cell can bring in says what it is still good for, before anyone tries.
  type Left = S["Exports"]["leftovers"][number];
  const dayOf = (iso: string) => new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
  const leftTitle = (l: Left) => (l.completed ? `Export of ${dayOf(l.completed)}` : l.state === "unreadable" ? "A damaged export" : "An unfinished export");
  const leftNote = (l: Left) =>
    ({
      old: "From an early version of the platform. You can download it, but no cell can bring it in: its apps could not open their data. Export everything again for one that can.",
      newer: "From a newer version of the platform than this cell runs. Update this cell and it can come in.",
      unfinished: "It stopped halfway, or another cell is writing it right now. If none is, delete it.",
      unreadable: "The list of what it holds cannot be read. Delete it and export again.",
    })[l.state];

  // Bringing a cell here: look inside first, then everything at once. A
  // source is an export's folder, or "backups", a lost cell's.
  const BACKUPS = "backups";
  // The old cell's backup key opens people's assistants (E-1669).
  let key = $state("");
  const source = (folder: string) => (folder === BACKUPS ? { backups: true } : { folder, key: key.trim() || undefined });
  let preview = $state<S["MoveInPreview"] | null>(null);
  const locked = $derived(preview?.apps.filter((a) => a.sealed) ?? []);
  const unlock = (e: SubmitEvent) => (e.preventDefault(), act("unlock", async () => void (preview = must(await api.POST("/v0/move-in/check", { body: source(preview!.folder) })))));
  const look = (folder: string) => ((key = ""), act(`look:${folder}`, async () => void (preview = must(await api.POST("/v0/move-in/check", { body: source(folder) })))));
  const lookAgain = () => act("again", async () => void (found = must(await api.POST("/v0/move-in/backups"))));
  const bring = () =>
    act("bring", async () => {
      if (!preview) return;
      must(await api.POST("/v0/move-in", { body: source(preview.folder) }));
      preview = null;
      key = "";
      await load();
    });
  const bringAgain = (folder: string) => act("again:move", async () => (must(await api.POST("/v0/move-in", { body: source(folder) })), await load()));
  const appState = { bring: "comes with its data", here: "stays as it is", skip: "cannot come" } as const;
  // An app of a move as connected steps: install, keys, files, database, start, open.
  const trackWords: Record<string, string> = { install: "Install", keys: "Keys", files: "Files", database: "Database", start: "Start", open: "Opens" };
  const track = (a: MoveApp) => (a.data ? ["install", "keys", "files", "database", "start", "open"] : ["install", "start", "open"]);
  function stepState(a: MoveApp, s: string): "done" | "now" | "fail" | "" {
    const steps = track(a);
    const at = steps.indexOf(a.step ?? "install");
    const i = steps.indexOf(s);
    if (a.phase === "Succeeded" || i < at) return "done";
    if (i === at) return a.phase === "Failed" ? "fail" : a.phase === "Running" ? "now" : "";
    return "";
  }
  const receipt = (a: MoveApp) => [a.data ? `opens with its data, ${bytes(a.bytes)}` : "opens; it had no data of its own", a.keys && plural(a.keys, "key")].filter(Boolean).join(", ");
  // A failed app as every failure reads (E-519): what, why, what to do, and its change one click deeper.
  const appFailure = (a: MoveApp) =>
    new ApiError({
      error: `${a.title} did not come in`,
      code: "move-app-failed",
      detail: "Its install or the restore of its data stopped.",
      next: [
        { text: `Open ${a.title}'s change under Changes for every step and its cause` },
        { text: a.backup ? `Remove ${a.title} on its page, press Look again below, then bring it in again: it comes with its backup` : `Remove ${a.title} on its page, then bring the export in again: ${a.title} comes again with its data` },
      ],
      evidence: a.change ? `/v0/changes/${a.change}` : undefined,
      raw: [a.message, a.restore && `restore ${a.restore}`].filter(Boolean).join("\n") || undefined,
    });
  const brought = $derived((move?.apps ?? []).filter((a) => a.what === "bring"));
  const gapsIn = $derived((move?.apps ?? []).some((a) => a.phase === "Failed"));
  const runName = (r: S["MoveIn"]["run"]) => (r && r.folder === BACKUPS ? "your apps" : (r?.from ?? ""));
  let invites = $state<Invite[] | null>(null);
  const invite = () => act("invite", async () => ((invites = must(await api.POST("/v0/move-in/invites"))), await load()));
</script>

{#snippet appLead(name: string, title: string, size = 32)}<AppIcon {title} mark={logo(name)} {size} />{/snippet}
{#snippet failure(key: string, doingWhat = "")}{#if tried[key]}<div class="tf"><Failure error={tried[key].error} doing={doingWhat || undefined} onretry={tried[key].again} /></div>{/if}{/snippet}
{#snippet saved(folder: string)}{#if saving[folder]}<Notice>{SAVING}</Notice>{/if}{/snippet}
{#snippet tag(phase?: string)}
  {#if phase === "Completed" || phase === "Succeeded"}<Ok text="done" />{:else if phase === "Failed"}<span class="bad"><Icon name="warn" size={14} />failed</span>{:else if phase === "Running"}<span class="cflag warn"><i></i>Working</span>{:else}<span class="okm">waiting</span>{/if}
{/snippet}

{#if failed}<Failure error={failed} doing="loading the exports" onretry={load} />{/if}

{#if list}
  {#if !only}
  <section class="blk">
    <h3 class="cap2">Take everything out</h3>
    {#if !list.target.configured}
      <Row icon="warn" title="Set a backup target first" note="An export is written into the backup target, beside the backups." />
    {:else if latest}
      <Row icon="out" title={headline(latest)} note={`${upper(whenOf(latest))}${byOf(latest)}`}>
        {#snippet trail()}
          {#if latest.phase === "Completed"}<button class="b" disabled={doing === `dl:${latest.folder}`} onclick={() => download(latest.folder)}>{doing === `dl:${latest.folder}` ? "One moment …" : "Download"}</button>
          {:else}{@render tag(latest.phase)}{/if}
        {/snippet}
      </Row>
      {@render failure(`dl:${latest.folder}`, "downloading the export")}{@render saved(latest.folder)}
      {#if latest.phase === "Failed" && latest.message}<div class="tf"><Failure error={quoted("The last export is not complete.", [latest, ...latest.parts, ...latest.apps].filter((x) => x.phase === "Failed" && x.message).map((x) => x.message).join("\n"))} doing="the export" onretry={exportAll} /></div>{/if}
      {#if strip(latest).length && !live(latest.phase)}
        {@const parts = strip(latest)}
        {@const total = parts.reduce((s, p) => s + p.size, 0)}
        <div class="sbar" role="img" aria-label={parts.map((p) => `${p.label} ${bytes(p.size)}`).join(", ")}>
          {#each parts as p (p.tone)}{#each { length: Math.max(1, Math.round((p.size / total) * 32)) } as _, k (k)}<i class={p.tone}></i>{/each}{/each}
        </div>
        <div class="sleg">{#each parts as p (p.tone)}<span><b class={p.tone}></b>{p.label} {bytes(p.size)}</span>{/each}</div>
      {/if}
      {@const bad = latest.apps.filter((a) => a.phase === "Failed").length}
      {#if latest.apps.length}
        <details open={live(latest.phase) || bad > 0}>
          <summary class="prow">
            <span class="mt neu"><Icon name="apps" /></span>
            <span class="nm">{plural(latest.apps.length, "app")}<small>{bad ? `${bad} failed` : live(latest.phase) ? `${latest.apps.filter((a) => a.phase === "Completed").length} copied` : "each with its files, database and stored objects"}</small></span>
            <span class="tr"><span class="stack">{#each latest.apps.slice(0, 5) as a, i (i)}{@render appLead(a.name, a.title || a.name, 22)}{/each}</span><span class="chev"><Icon name="caret" size={14} /></span></span>
          </summary>
          {#each latest.apps as a, i (i)}
            <Row title={a.title || a.name} note={appLine(a)}>
              {#snippet lead()}{@render appLead(a.name, a.title || a.name)}{/snippet}
              {#snippet trail()}{#if a.phase === "Completed"}<span class="okm">{bytes(appBytes(a))}</span>{:else}{@render tag(a.phase)}{/if}{/snippet}
            </Row>
          {/each}
        </details>
      {/if}
      {#each latest.parts as p, i (i)}
        <Row icon={partNames[p.name]?.[1] ?? "files"} title={partNames[p.name]?.[0] ?? p.name} note={partLine(p)}>
          {#snippet trail()}{#if p.phase === "Completed"}<span class="okm">{p.bytes ? bytes(p.bytes) : ""}</span>{:else}{@render tag(p.phase)}{/if}{/snippet}
        </Row>
      {/each}
      {#if latest.left.length}
        <details>
          <summary class="prow">
            <span class="mt neu"><Icon name="info" /></span>
            <span class="nm">What does not move<small>{plural(latest.left.length, "thing")}, each with what to do</small></span>
            <span class="tr"><span class="chev"><Icon name="caret" size={14} /></span></span>
          </summary>
          {#each latest.left as l, i (i)}<Row title={l.what} note={`${upper(l.why)}. ${l.todo}.`} />{/each}
        </details>
      {/if}
    {:else}
      <Along apps={apps.map((a) => ({ title: a.title || a.name, mark: logo(a.name) }))} says="In open formats" note="" ready={false} />
    {/if}
    {#if list.target.configured}
      <div class="pline0 end">
        <span class="cap2">Starts by itself</span>
        <Seg bind:value={() => (list?.every ?? "") as Every, schedule} options={[["", "By hand"], ["month", "Monthly"], ["quarter", "Quarterly"]]} label="How often an export starts" />
        <button class="b p" disabled={doing === "export" || writing} onclick={exportAll}>{writing ? "Writing …" : "Export everything"}</button>
      </div>
      <p class="hint"><Icon name="lock" size={13} /> {list.every ? "The newest 4 stay. " : ""}Not encrypted, except people's assistants: whoever reads the backup target reads it.</p>
    {/if}
    {@render failure("export", "starting the export")}{@render failure("every", "setting how often an export starts")}
    {#each older as x, i (i)}
      <Row icon="files" title={`Export of ${x.completed ? new Date(x.completed).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" }) : x.folder}`} note={`${upper(whenOf(x))}${byOf(x)}${x.phase === "Completed" ? `, ${bytes(x.bytes)}` : ""}`}>
        {#snippet trail()}
          {#if x.phase !== "Completed"}{@render tag(x.phase)}{/if}
          {#if x.phase === "Completed"}<button class="b" disabled={doing === `dl:${x.folder}`} onclick={() => download(x.folder)}>Download</button>{/if}
          {#if !live(x.phase) && removing !== x.folder}<button class="b" onclick={() => (removing = x.folder)}>Delete</button>{/if}
        {/snippet}
      </Row>
      {#if removing === x.folder}
        <div class="pline0 ask"><span class="cap2">It goes from the backup target for good.</span><button class="b p" disabled={doing === `rm:${x.folder}`} onclick={() => remove(x.folder)}>Delete it</button><button class="b" onclick={() => (removing = "")}>Cancel</button></div>
      {/if}
      {@render failure(`dl:${x.folder}`, "downloading the export")}{@render saved(x.folder)}{@render failure(`rm:${x.folder}`, "deleting the export")}
    {/each}
    {#each list.leftovers as l, i (i)}
      <Row icon="files" title={leftTitle(l)} note={leftNote(l)}>
        {#snippet trail()}{#if l.state === "old" || l.state === "newer"}<button class="b" disabled={doing === `dl:${l.folder}`} onclick={() => download(l.folder)}>{doing === `dl:${l.folder}` ? "One moment …" : "Download"}</button>{/if}{#if removing !== l.folder}<button class="b" onclick={() => (removing = l.folder)}>Delete</button>{/if}{/snippet}
      </Row>
      {#if removing === l.folder}
        <div class="pline0 ask"><span class="cap2">It goes from the backup target for good.</span><button class="b p" disabled={doing === `rm:${l.folder}`} onclick={() => remove(l.folder)}>Delete it</button><button class="b" onclick={() => (removing = "")}>Cancel</button></div>
      {/if}
      {@render failure(`dl:${l.folder}`, "downloading the export")}{@render saved(l.folder)}{@render failure(`rm:${l.folder}`, "deleting the export")}
    {/each}
  </section>
  {/if}

  <section class="blk">
    {#if !only}<h3 class="cap2">Bring a cell here</h3>{/if}
    {#if move?.run}
      {@const run = move.run}
      <Row icon="out" title={moving ? `Bringing ${runName(run)} here` : run.phase === "Failed" || gapsIn ? `${upper(runName(run))} came in, with gaps` : `${upper(runName(run))} ${run.folder === BACKUPS ? "are" : "is"} here`} note={`Started ${ago(run.started)} by ${personName(run.by)}${run.folder === BACKUPS ? ", each app from its newest backup with its keys" : ""}${run.resumed ? ", went on by itself after a restart" : ""}`}>
        {#snippet trail()}{#if run.phase === "Failed" && !moving}<button class="b p" disabled={!!doing} onclick={() => bringAgain(run.folder)}>Start it again</button>{/if}{@render tag(moving ? "Running" : run.phase === "Failed" || gapsIn ? "Failed" : "Completed")}{/snippet}
      </Row>
      {@render failure("again:move", "starting the move again")}
      {#each run.steps.filter((s) => s.name !== "apps") as st, i (i)}
        <Row icon={partNames[st.name]?.[1] ?? "files"} title={partNames[st.name]?.[0] ?? st.name} note={st.message || (st.total ? `${st.done.toLocaleString("en")} of ${st.total.toLocaleString("en")}` : st.phase === "Completed" ? "nothing to bring" : "")}>
          {#snippet trail()}{@render tag(st.phase)}{/snippet}
        </Row>
      {/each}
      {#each brought as a, i (i)}
        <Row title={a.title} note={a.phase === "Succeeded" ? upper(a.why ?? receipt(a)) : a.phase === "Failed" ? (a.message ? sentenceOf(plainOf(a.message)) : "stopped; see below") : a.message ? upper(a.message) : "waiting for its turn"}>
          {#snippet lead()}{@render appLead(a.name, a.title)}{/snippet}
          {#snippet trail()}{#if a.phase === "Succeeded" && a.url}<a class="b" href={a.url} target="_blank" rel="noreferrer">Open</a>{:else}{@render tag(a.phase)}{/if}{/snippet}
        </Row>
        <ol class="track" aria-label="Steps of {a.title}">
          {#each track(a) as st (st)}
            {@const s = stepState(a, st)}
            <li data-state={s} aria-current={s === "now" ? "step" : undefined}><span class="dot">{#if s === "done"}<Icon name="check" size={10} />{:else if s === "fail"}<Icon name="x" size={10} />{/if}</span>{trackWords[st]}</li>
          {/each}
        </ol>
        {#if a.phase === "Failed"}<div class="tf"><Failure error={appFailure(a)} doing={`bringing ${a.title} into the cell`} /></div>{/if}
      {/each}
      {#each move.apps.filter((x) => x.what === "skip") as a, i (i)}
        <Row title={a.title} note={upper(a.why ?? "")} off>
          {#snippet lead()}{@render appLead(a.name, a.title)}{/snippet}
          {#snippet trail()}<span class="okm">{appState.skip}</span>{/snippet}
        </Row>
      {/each}
      {#if run.folder === BACKUPS && run.ended && !moving && run.phase !== "Failed" && !gapsIn && !move.apps.some((x) => x.what === "skip")}
        <Row icon="check" title="The old server can go" note={sheetFile ? `Keep ${sheetFile} where the old sheet was.` : "Once you have looked around here, cancel it at your provider. The emergency sheet you used names the old server: keep a new one."}>
          {#snippet trail()}<button class="b" disabled={doing === "sheet"} onclick={newSheet}>Download the new sheet</button>{/snippet}
        </Row>
        {@render failure("sheet", "making the emergency sheet")}
      {/if}
      {#if move.waiting.length || invites}
        <Row icon="team" title={move.waiting.length ? `${plural(move.waiting.length, "person has", "people have")} not signed in yet` : "Everyone has an invite"} note="Passwords never leave a cell: each person sets a new one from an invite.">
          {#snippet trail()}{#if move?.waiting.length}<button class="b p" disabled={doing === "invite"} onclick={invite}>Send the invites</button>{/if}{/snippet}
        </Row>
        {#each invites ?? [] as v, i (i)}
          <Row icon="user" title={v.username} note={v.error ? v.error : v.mailed ? "invite mailed, valid for 7 days" : "no mail: hand over this one-time password with the console's address"}>
            {#snippet trail()}{#if v.password}<code>{v.password}</code>{/if}{/snippet}
          </Row>
        {/each}
        {@render failure("invite", "sending the invites")}
      {/if}
    {/if}
    {#each list.found as f, i (i)}
      <Row icon="server" title={f.cell} note={`Exported ${ago(f.completed)}: ${plural(f.apps, "app")}, ${plural(f.people, "person", "people")}, ${bytes(f.bytes)}`}>
        {#snippet trail()}<button class="b" disabled={!!doing || moving} onclick={() => look(f.folder)}>{doing === `look:${f.folder}` ? "Loading …" : "Look inside"}</button>{/snippet}
      </Row>
    {/each}
    {#if found?.apps.length}
      <Row icon="backup" title={`Backups of ${plural(found.apps.length, "app")} that do not run here`} note={`${found.newest ? `Newest ${ago(found.newest)}, ` : ""}${bytes(found.bytes)}, the apps alone`}>
        {#snippet trail()}<button class="b" disabled={!!doing || moving} onclick={() => look(BACKUPS)}>{doing === `look:${BACKUPS}` ? "Loading …" : "Look inside"}</button>{/snippet}
      </Row>
      <details>
        <summary class="prow">
          <span class="mt neu"><Icon name="backup" /></span>
          <span class="nm">Every backup, by app<small>{plural(found.apps.reduce((n, a) => n + a.backups.length, 0), "backup")}</small></span>
          <span class="tr"><span class="chev"><Icon name="caret" size={14} /></span></span>
        </summary>
        {#each found.apps as a, i (i)}
          <Row title={a.title} note={a.error ? upper(a.error) : `${a.backups.slice(0, 3).map((b) => `${new Date(b.at).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" })}, ${bytes(b.bytes)}${b.keys ? "" : ", without its keys"}`).join(" · ")}${a.backups.length > 3 ? ` · ${a.backups.length - 3} older` : ""}`}>
            {#snippet lead()}{@render appLead(a.name, a.title)}{/snippet}
          </Row>
        {/each}
      </details>
    {/if}
    {#if !list.found.length && !found?.apps.length && !move?.run}
      <p class="hint">{list.target.configured ? "No other cell's export is in this backup target. Export the other cell into this same target; it shows up here." : "Set the backup target the other cell used: its exports show up here."}</p>
    {/if}
    {#if list.target.configured && found}
      <p class="hint">
        {#if found.looking}Looking into the backup target for apps that do not run here …
        {:else}{found.checked ? `Looked ${ago(found.checked)}.` : "Not looked yet."} <button class="lk" onclick={lookAgain}>Look again</button>{/if}
      </p>
      {#if found.error}<Failure error={quoted("I could not look for a lost cell's backups.", found.error)} doing="looking for a lost cell's backups" onretry={lookAgain} />{/if}
    {/if}
    {#if list.foundError}<Failure error={`The exports in the backup target could not be read. Details: ${list.foundError}`} doing="loading the exports in the backup target" onretry={load} />{/if}
    {@render failure("again", "asking the cell to look for a lost cell's backups")}
    {#each Object.keys(tried).filter((k) => k.startsWith("look:")) as k (k)}{@render failure(k, "reading what a move would bring")}{/each}
  </section>

  {#if preview}
    {@const p = preview}
    {@const lost = p.folder === BACKUPS}
    <section class="blk pv">
      <h3 class="cap2">{lost ? "Restore the lost cell's apps" : `Bring ${p.from} here`}</h3>
      <p class="hint">{lost ? `Each from its newest backup with its keys, the newest from ${ago(p.completed)}.` : `Exported ${ago(p.completed)}.`} Nothing changes until you bring it in.</p>
      {#if locked.length}
        <form class="key" onsubmit={unlock}>
          <span class="mt neu"><Icon name="lock" /></span>
          <label for="oldkey"><b>{plural(locked.length, "assistant")} locked</b><small>The backup key is on the old cell's emergency sheet.</small></label>
          <span class="in"><input id="oldkey" type="password" autocomplete="off" placeholder="Backup key" bind:value={key} /><button class="b p" disabled={!key.trim() || doing === "unlock"}>{doing === "unlock" ? "One moment …" : "Unlock"}</button></span>
        </form>
        {@render failure("unlock", "unlocking the assistants")}
      {/if}
      {#each p.apps.filter((a) => !a.sealed) as a, i (i)}
        <Row title={a.title} note={a.why ? upper(a.why) : `${bytes(a.bytes)}${a.keys ? `, ${plural(a.keys, "key")}` : a.backup ? ", with its keys" : ""}`} off={a.what === "skip"}>
          {#snippet lead()}{@render appLead(a.name, a.title)}{/snippet}
          {#snippet trail()}{#if a.what === "bring"}<Ok text={appState.bring} />{:else}<span class="okm">{appState[a.what]}</span>{/if}{/snippet}
        </Row>
      {/each}
      {#if !lost}
        <Row icon="team" title="People" note={`${p.people.new} new${p.people.admins.length ? `, admins among them: ${p.people.admins.join(", ")}` : ""}${p.people.here.length ? `; ${p.people.here.join(", ")} ${p.people.here.length === 1 ? "is" : "are"} here already and keep${p.people.here.length === 1 ? "s" : ""} the account here` : ""}. Each sets a new password from an invite.`} />
        <Row icon="team" title="Groups and departments" note={`${p.groups} with their members`} />
        <Row icon="mail" title="Mail" note={p.mail.why || `${plural(p.mail.mailboxes, "mailbox", "mailboxes")}, ${p.mail.messages.toLocaleString("en")} messages, ${bytes(p.mail.bytes)}`} />
        <Row icon="know" title="Knowledge" note={`${plural(p.knowledge, "entry", "entries")}, with their owners and readers`} />
        <Row icon="set" title="Cell settings" note={p.settings ? "how long backups stay, the update window, the sign-in rules" : "not in the export"} />
      {/if}
      {#each p.left as l, i (i)}<Row icon="info" title={`Does not come: ${l.what}`} note={`${l.todo}.`} />{/each}
      <div class="pact">
        <button class="b p" disabled={doing === "bring" || (!p.apps.some((a) => a.what === "bring") && !p.people.new)} onclick={bring}>{doing === "bring" ? "Starting …" : "Bring it all in"}</button>
        <button class="b" onclick={() => (preview = null)}>Cancel</button>
      </div>
      {@render failure("bring", "bringing the cell in")}
    </section>
  {/if}
{:else if !failed}
  <p class="hint">Reading the exports …</p>
{/if}

<style>
  .blk {
    container: sec/inline-size;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .blk + .blk {
    margin-top: 8px;
  }
  .pv {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  h3.cap2 {
    margin: 0;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--ink);
  }
  .hint {
    display: flex;
    align-items: baseline;
    flex-wrap: wrap;
    gap: 4px;
    margin: 2px 0 6px;
    font-size: var(--t-cap);
    line-height: 1.45;
    color: var(--mute);
  }
  .tf {
    padding: 0 0 8px 44px;
  }
  .key {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 12px;
    padding: 8px 0;
  }
  .key label {
    flex: 1 1 180px;
    font-size: var(--t-sm);
  }
  .key small {
    display: block;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .key .in {
    display: flex;
    flex: 1 1 240px;
    gap: 8px;
  }
  .key input {
    flex: 1;
    min-width: 0;
    padding: 8px 12px;
    border: 1px solid var(--edge);
    border-radius: var(--r-md);
    background: var(--fill);
    color: var(--ink);
    font: inherit;
  }
  .ask {
    padding-left: 44px;
  }
  .ask .cap2 {
    flex: 1 1 200px;
  }
  .bad {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
    color: var(--warn-ink);
    white-space: nowrap;
  }
  /* A light for each part of it, as many as it weighs. */
  .sbar {
    display: flex;
    gap: 4px;
    margin: 12px 0 10px;
  }
  .sbar i {
    width: 5px;
    height: 5px;
    border-radius: 50%;
  }
  .sleg {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 14px;
    margin-bottom: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .sleg span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .sleg b {
    width: 7px;
    height: 7px;
    border-radius: 50%;
  }
  .a {
    background: var(--accent);
  }
  .m {
    background: var(--accent-hi);
  }
  .r {
    background: var(--mute);
  }
  details summary {
    list-style: none;
    cursor: pointer;
    border-top: 1px solid var(--hl);
  }
  details summary::-webkit-details-marker {
    display: none;
  }
  .stack {
    display: inline-flex;
  }
  .stack > :global(*) {
    margin-left: -6px;
  }
  .chev {
    display: inline-grid;
    color: var(--mute);
    transition: rotate var(--d1) var(--ease);
  }
  details[open] .chev {
    rotate: 180deg;
  }
  .track {
    display: flex;
    flex-wrap: wrap;
    gap: 0;
    margin: 0 0 8px 44px;
    padding: 0;
    list-style: none;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .track li {
    display: inline-flex;
    align-items: center;
    gap: 4px;
  }
  .track li + li::before {
    content: "";
    width: 14px;
    height: 1px;
    margin: 0 4px;
    background: var(--hl3);
  }
  .dot {
    width: 14px;
    height: 14px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  [data-state="done"] {
    color: var(--ink);
  }
  [data-state="done"] .dot {
    background: var(--ok);
    box-shadow: none;
    color: var(--surface);
  }
  [data-state="now"] .dot {
    box-shadow: inset 0 0 0 1.5px var(--warn);
  }
  [data-state="fail"] {
    color: var(--warn-ink);
  }
  [data-state="fail"] .dot {
    background: var(--warn);
    box-shadow: none;
    color: var(--surface);
  }
  code {
    font-family: var(--mono);
    font-size: var(--t-cap);
  }
  @media (max-width: 720px) {
    .tf,
    .ask,
    .track {
      padding-left: 0;
      margin-left: 0;
    }
  }
</style>
