<script lang="ts">
  // Bring something back (E-552, E-570, E-577), the main act of Backups, in
  // three steps: what is missing and where, the moment before it went
  // wrong on a line of time, and what comes back, with what became of it.
  // A file comes back beside the original, a folder only where something is
  // missing, and an app keeps its state from before: nothing gets lost.
  import { untrack } from "svelte";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { incomplete, KEEP } from "../../lib/backup";
  import { obj, type Change } from "../../lib/change";
  import { takeSheet } from "../../lib/emergency";
  import { waitsForRoom } from "../../lib/fits";
  import { lastBackup } from "../../lib/home";
  import { logoKeys, mark } from "../../lib/logos";
  import { personName } from "../../lib/who";
  import Failure from "../../lib/ui/Failure.svelte";
  import { moment } from "../../shell/moment.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Step from "../../ds/page/Step.svelte";
  import ChangedFiles from "../../ds/viz/ChangedFiles.svelte";
  import TimeLine from "../../ds/viz/TimeLine.svelte";
  import { backedUp, broughtAs, copyable, quoted, restorable, when } from "./backups";
  import CopyRoom from "./CopyRoom.svelte";
  import { waits } from "./shared";
  import Fence from "../../ds/page/Fence.svelte";

  type S = components["schemas"];
  type App = S["App"];
  type Backup = S["Backup"];
  type Changes = S["BackupChanges"];
  type Changed = Changes["files"][number];
  type Kind = "file" | "app" | "all";
  let {
    apps,
    backups,
    changes = [],
    day,
    configured,
    sheet,
    kind = $bindable(""),
    chosen = $bindable(""),
    onload,
    onmove,
  }: { apps: App[]; backups: Backup[]; changes?: Change[]; /** A night picked in the picture: the line starts there. */ day?: number; configured: boolean; /** The emergency sheet, while the company needs one. */ sheet?: S["BackupTarget"]["sheet"]; /** What is missing and from which app, when the page knows already. */ kind?: Kind | ""; chosen?: string; onload: () => Promise<void>; onmove: () => void } = $props();

  const KINDS: { id: Kind; icon: IconName; title: string; note: string }[] = [
    { id: "file", icon: "files", title: "A file or folder", note: "deleted or overwritten" },
    { id: "app", icon: "apps", title: "An app", note: "entries are gone, or it shows wrong data" },
    { id: "all", icon: "server", title: "Everything", note: "the whole cell is gone" },
  ];
  const at = (b: Backup) => Date.parse(b.completedAt ?? b.createdAt);
  const called = (a: App) => a.title || a.name;
  const logo = (a: App) => mark(logoKeys(a));

  // The backups each app may come back from, newest first.
  const of = (name: string) => backups.filter((b) => b.app === name && restorable(b) && (kind !== "file" || b.holds?.includes("files"))).sort((x, y) => at(y) - at(x));
  const offered = $derived(kind === "file" || kind === "app" ? apps.filter((a) => backedUp(a) && of(a.name).length) : []);
  const app = $derived(offered.find((a) => a.name === chosen));
  const list = $derived(app ? of(app.name) : []);
  let picked = $state(0);
  // The app's last time back from a backup, while it runs and for an hour after: who comes back to the page still reads how it went.
  const lately = $derived.by(() => {
    if (kind !== "app" || !app) return undefined;
    const c = changes.filter((c) => c.action === "restore" && c.app === app.name && c.restores && !c.path && !c.at).sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0];
    return c && (!c.finishedAt || Date.now() - Date.parse(c.finishedAt) < 36e5) ? c : undefined;
  });
  // The backup taken right before the app went back to another one: nobody means that one by "the newest".
  const safetyOf = (x: Backup) => changes.find((c) => c.action === "restore" && !c.path && c.backup === x.name);
  // For a file the backup before the newest: what changed since then is what one usually misses.
  const b = $derived(list.find((x) => at(x) === picked) ?? list.find((x) => x.name === lately?.restores) ?? (kind === "file" ? list[1] : list.find((x) => !safetyOf(x))) ?? list[0]);
  // The moment stays where it is when a newer backup comes in, such as the one a restore takes first.
  $effect(() => {
    if (b && at(b) !== picked) picked = at(b);
  });
  const from = $derived(Math.min(Date.now() - 7 * 864e5, (list.length ? at(list.at(-1)!) : Date.now()) - 6 * 36e5));
  const then = $derived(b ? when(b.completedAt ?? b.createdAt) : "");

  function start(k: Kind) {
    kind = k;
    asking = "";
  }
  function from_(name: string) {
    chosen = name;
    asking = "";
    // The night picked above, else the app's own start.
    const on = day === undefined ? undefined : of(name).find((x) => new Date(at(x)).toDateString() === new Date(day).toDateString());
    picked = on ? at(on) : 0;
  }
  $effect(() => {
    if (day === undefined) return;
    const d = new Date(day).toDateString();
    untrack(() => {
      const on = list.find((x) => new Date(at(x)).toDateString() === d);
      if (on) picked = at(on);
    });
  });

  // What was asked for here: the change it made, followed to its end.
  type Run = { key: string; what: "app" | "copy" | "file"; app: App; text: string; change: string; file?: Changed };
  let runs = $state<Run[]>([]);
  let asking = $state("");
  let doing = $state("");
  // The emergency sheet (E-905), saved a moment ago.
  let saved = $state(false);
  const getSheet = () => act("sheet", async () => (await takeSheet(), void (saved = true)));
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  async function act(key: string, run: () => Promise<void>) {
    doing = key;
    delete tried[key];
    try {
      await run();
      asking = "";
      await onload();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      doing = "";
    }
  }
  const asked = (r: Omit<Run, "change">, c: Change) => (runs = [{ ...r, change: c.name }, ...runs.filter((x) => x.key !== r.key)]);
  const restore = (a: App, x: Backup) =>
    act(`app:${x.name}`, async () => {
      const w = when(x.completedAt ?? x.createdAt);
      const c = must(await api.POST("/v0/apps/{name}/restore", { params: { path: { name: a.name } }, body: { backup: x.name, reason: `brought back to the backup of ${w}, asked on the Backups page` } }));
      asked({ key: `app:${x.name}`, what: "app", app: a, text: w }, c);
    });
  const copy = (a: App, x: Backup, whenRoom = false) =>
    act(`copy:${x.name}`, async () => {
      const w = when(x.completedAt ?? x.createdAt);
      const c = must(await api.POST("/v0/apps/{name}/copy", { params: { path: { name: a.name } }, body: { backup: x.name, reason: `a look into the backup of ${w}, asked on the Backups page`, ...(whenRoom ? { whenRoom } : {}) } }));
      asked({ key: `copy:${x.name}`, what: "copy", app: a, text: w }, c);
    });
  const bringFile = (a: App, x: Backup, f: Changed) =>
    act(`file:${x.name}:${f.path}`, async () => {
      const w = when(x.completedAt ?? x.createdAt);
      const c = must(await api.POST("/v0/apps/{name}/restore", { params: { path: { name: a.name } }, body: { backup: x.name, path: f.path, reason: `bring back one ${f.path.endsWith("/") ? "folder" : "file"} as it was ${w}, asked on the Backups page` } }));
      asked({ key: `file:${x.name}:${f.path}`, what: "file", app: a, text: w, file: f }, c);
    });
  const undo = (r: Run) =>
    act(`undo:${r.change}`, async () => {
      const c = must(await api.POST("/v0/changes/{name}/undo", { params: { path: { name: r.change } } }));
      runs = runs.filter((x) => x.key !== r.key);
      // Followed like the way there: to the backup from right before it.
      const to = backups.find((x) => x.name === c.restores);
      if (to) {
        asked({ key: `app:${to.name}`, what: "app", app: r.app, text: when(to.completedAt ?? to.createdAt) }, c);
        picked = at(to);
      }
      moment.show("happy", `${called(r.app)} goes back to how it was before.`);
    });
  // A copy that waits for room, taken back.
  const drop = (r: Run) =>
    act(`undo:${r.change}`, async () => {
      must(await api.POST("/v0/changes/{name}/reject", { params: { path: { name: r.change } } }));
      runs = runs.filter((x) => x !== r);
    });
  const backUp = (a: App) =>
    act(`again:${a.name}`, async () => {
      must(await api.POST("/v0/backups", { body: { apps: [a.name] } }));
      moment.show("happy", `${called(a)} is being backed up.`);
    });
  // A folder's path ends with a slash (E-1032).
  const base = (p: string) => p.replace(/\/$/, "").split("/").pop() ?? p;
  // What brings a file of the list back: its own run, or that of a folder it lay in.
  const bringing = (x: Backup, f: Changed) =>
    runs.find((r) => r.file && r.key.startsWith(`file:${x.name}:`) && (r.file.path === f.path || (f.change === "deleted" && r.file.path.endsWith("/") && f.path.startsWith(r.file.path))));
  const FAILED = ["Failed", "Rejected", "RolledBack"];
  // What did not happen, by its name: a copy that failed says nothing about the app itself, which nobody touched.
  const missed = (r: Run) => (r.what === "copy" ? `The copy of ${called(r.app)} did not come up.` : `${r.file ? base(r.file.shown) : called(r.app)} did not come back.`);
  const changeOf = (r?: Run) => changes.find((c) => c.name === r?.change);
  // A copy on its way or waiting for room is the app's only one, whichever backup stands picked.
  const copying = $derived(app && changes.find((c) => c.action === "install" && c.app === `${app.name}-copy` && (waitsForRoom(c) || c.phase === "Running")));
  const runOf = (key: string): Run | undefined =>
    runs.find((r) => r.key === key) ??
    (app && lately && key === `app:${lately.restores}` ? { key, what: "app", app, text: then, change: lately.name } : undefined) ??
    (app && copying && key.startsWith("copy:") ? (runs.find((r) => r.change === copying.name) ?? { key, what: "copy", app, text: then, change: copying.name }) : undefined);
  // Said once when it comes to its end: the person may be somewhere else by then.
  let told: string[] = [];
  $effect(() => {
    for (const r of runs) {
      const c = changeOf(r);
      if (!c || told.includes(r.change) || !(c.phase === "Succeeded" || FAILED.includes(c.phase))) continue;
      told.push(r.change);
      moment.show(c.phase === "Succeeded" ? "happy" : "sorry", c.phase === "Succeeded" ? `${r.file ? base(r.file.shown) : called(r.app)} ${r.what === "copy" ? "is there as a copy." : "is back."}` : missed(r), `/changes/${encodeURIComponent(r.change)}`);
    }
  });

  // What changed in the app's files since the moment (E-570).
  let fc = $state<Record<string, Changes>>({});
  let fcFailed = $state<Record<string, unknown>>({});
  async function readChanges(name: string, again = false) {
    try {
      let v = must(await api.GET("/v0/backups/{name}/changes", { params: { path: { name } } }));
      if (v.state === "none" || (again && v.state === "failed")) v = must(await api.POST("/v0/backups/{name}/changes", { params: { path: { name } } }));
      fc[name] = v;
      delete fcFailed[name];
    } catch (e) {
      fcFailed[name] = e;
    }
  }
  const newest = $derived(list[0]?.name);
  // What went after the newest backup lies in no backup yet, so the comparison cannot know it: said, with the way to see it.
  const until = $derived.by(() => {
    const to = b && fc[b.name]?.until;
    return to && Date.now() - Date.parse(to) > 6e5 ? when(to) : "";
  });
  const saving = $derived(!!app && backups.some((x) => x.app === app.name && ["", "Pending", "Running"].includes(x.phase)));
  $effect(() => {
    const name = kind === "file" ? b?.name : undefined;
    void newest; // a newer backup of the app: compare again
    if (!name) return;
    // A moment passed over while dragging is not read.
    const soon = setTimeout(() => untrack(() => readChanges(name)), 250);
    const t = setInterval(() => untrack(() => fc[name]?.state === "looking" && readChanges(name)), 3000);
    return () => (clearTimeout(soon), clearInterval(t));
  });

  const hasDb = $derived(!!app && !!obj(obj(app.spec).needs).database);
  const last = $derived(lastBackup(backups));
</script>

{#snippet failure(key: string)}{#if tried[key]}<div class="tf"><Failure error={tried[key]!.error} onretry={tried[key]!.again} /></div>{/if}{/snippet}

{#snippet again(a: App, main: boolean)}
  <div class="pact"><button class="b" class:p={main} disabled={saving || doing === `again:${a.name}`} onclick={() => backUp(a)}>{saving ? "Backing up …" : "Back up now"}</button></div>
  {@render failure(`again:${a.name}`)}
{/snippet}

{#snippet result(r: Run)}
  {@const c = changeOf(r)}
  {@const href = `/changes/${encodeURIComponent(r.change)}`}
  {@const got = r.file && broughtAs(r.file.path, c?.output)}
  {#if c && FAILED.includes(c.phase)}
    <div class="tf">
      <Failure error={c.phase === "Rejected" ? `${missed(r)} An admin said no to it.` : quoted(`${missed(r)}${r.what === "copy" ? ` ${called(r.app)} itself is as it was.` : ""}`, c.message)} doing={r.what === "copy" ? `opening a copy of ${called(r.app)}` : `bringing ${called(r.app)} back`} />
      <p class="ways">{#if r.what === "copy" && c.phase !== "Rejected"}<a class="lk" href={`/apps/${encodeURIComponent(`${r.app.name}-copy`)}`}>See or remove the copy ›</a>{/if}<a class="lk" {href}>Open the change ›</a></p>
    </div>
  {:else}<div class="res" role="status">
    {#if c && waits(c)}
      <Mascot mood="ask" size={32} /><span><b>Asked for. It waits for a yes.</b>{" "}<small>{called(r.app)} is not yours to decide alone: it stands under Changes.</small></span><a class="b" {href}>Open the change</a>
    {:else if c && waitsForRoom(c)}
      <Mascot mood="listen" size={32} /><span><b>The copy of {called(r.app)} waits for room.</b>{" "}<small>It opens by itself as soon as there is some. {called(r.app)} itself runs on as it is.</small></span><a class="b" href="/storage">See what uses the room</a><button class="b" disabled={doing === `undo:${r.change}`} onclick={() => drop(r)}>Go without it</button>
    {:else if c?.phase === "Succeeded"}
      <Mascot mood="happy" size={32} />
      {#if r.file}
        <span><b>{base(r.file.shown)} is back.</b>{" "}<small>{got?.beside ? `It lies next to the one there is now, as ${got.name}.` : r.file.path.endsWith("/") ? "What was missing lies where it was, and what is there now stayed as it is." : "It lies where it was."} If the app does not show it yet, it does after its next look through its files. Nothing is left for you to do.</small></span>
      {:else if r.what === "copy"}
        <span><b>A copy of {called(r.app)} as it was {r.text} runs beside it.</b>{" "}<small>Take what you need, then remove the copy on its page.</small></span><a class="b p" href={`/apps/${encodeURIComponent(`${r.app.name}-copy`)}`}>Open the copy</a>
      {:else}
        <span><b>{called(r.app)} is back as it was {r.text}.</b>{" "}<small>What it held before lies in a safety backup.</small></span><a class="b p" href={`/apps/${encodeURIComponent(r.app.name)}`}>Open {called(r.app)}</a><button class="b" disabled={doing === `undo:${r.change}`} onclick={() => undo(r)}><Icon name="undo" />Undo</button>
      {/if}
    {:else}
      <Mascot mood="think" size={32} ring /><span><b class="agentv">{r.file ? `${base(r.file.shown)} is coming back …` : r.what === "copy" ? `The copy of ${called(r.app)} is coming up …` : `${called(r.app)} is coming back to ${r.text} …`}</b>{" "}<small>You can leave this page; I tell you when it is done.</small></span><a class="lk" {href}>Follow it ›</a>
    {/if}
  </div>{/if}
  {@render failure(`undo:${r.change}`)}
{/snippet}

<section class="dsec wide" id="back"><Fence>
  <div class="ch"><span class="ct"><Icon name="undo" /><h2>Bring something back</h2></span>{#if kind}<button class="lk" onclick={() => ((kind = ""), (chosen = ""))}>Start over</button>{/if}</div>
  <ol>
    <Step n={1} state={kind && (kind === "all" || app) ? "done" : "now"} title={kind === "all" ? "Everything" : app ? `${kind === "file" ? "Files from" : "The app"} ${called(app)}` : "What is missing?"}>
      {#if !kind || (kind !== "all" && !app)}
        <div class="kinds" role="group" aria-label="What is missing">
          {#each KINDS as k, i (k.id)}<button type="button" class="kind" class:on={kind === k.id} aria-pressed={kind === k.id} style:--i={i} onclick={() => start(k.id)}><i aria-hidden="true"><em><Icon name={k.icon} size={20} /></em><Icon name="arrow" size={15} /><em class="back"><Icon name={k.icon} size={20} /></em></i><b>{k.title}</b><small>{k.note}</small></button>{/each}
        </div>
      {/if}
      {#if (kind === "file" || kind === "app") && !app}
        {#if offered.length}
          <p class="q">{kind === "file" ? "Which app held it?" : "Which app?"}</p>
          <div class="apps">{#each offered as a, k (a.name)}<button type="button" style:--k={k} onclick={() => from_(a.name)}><AppIcon title={called(a)} mark={logo(a)} size={44} /><span>{called(a)}</span></button>{/each}</div>
        {:else}<p class="q">{kind === "file" ? "No app kept files in a backup yet." : "No app has a backup yet."}</p>{/if}
      {:else if app}
        <div class="sum"><AppIcon title={called(app)} mark={logo(app)} size={44} /><button class="b" onclick={() => (chosen = "")}>Another app</button></div>
      {/if}
    </Step>

    {#if kind === "all"}
      {#if !configured}
        <Step n={2} state="now" title="First a place for the backups" note="Without copies outside the cell nothing can come back" />
      {:else if sheet}
        <Step n={2} state={sheet.current ? "done" : "now"} title="Your emergency sheet" note={sheet.current ? `${sheet.by ? `${personName(sheet.by)} downloaded it` : "Downloaded"} ${when(sheet.at!)}. It has to lie outside the cell` : "One page with everything it takes. Keep it outside the cell"}>
          <div class="pact"><button class="b" class:p={!sheet.current} disabled={doing === "sheet"} onclick={getSheet}>{sheet.current ? "Download it again" : "Download it"}</button></div>
          {#if saved}<p class="q" role="status">{KEEP}</p>{/if}
          {@render failure("sheet")}
        </Step>
        <Step n={3} state="later" title="If the cell is ever gone, open the sheet" note={`It says what to do, step by step, and brings back everyone, every app and all data. You lose at most what changed since ${last?.ok ? when(last.at) : "the last backup"}`} />
      {:else}
        <Step n={2} state="now" title="Your host brings it back" note="They keep the backups and what it takes. If the cell is ever gone, write to them" />
      {/if}
    {:else}
      <Step n={2} state={app && b ? "done" : "later"} title={app && b ? `As it was ${then}` : "From which moment?"} note={app && b ? "Drag to before it went wrong" : ""}>
        {#if app && b}
          <TimeLine bind:value={() => at(b), (v) => ((picked = v), (asking = ""))} {from} to={Date.now()} points={list.map((x) => ({ at: at(x), label: when(x.completedAt ?? x.createdAt), tone: incomplete(x) ? "dim" : "plain" }))} format={(t) => when(new Date(t).toISOString()).replace(/^./, (x) => x.toUpperCase())} label="The moment to go back to" />
        {/if}
      </Step>

      <Step n={3} state={app && b ? "now" : "later"} title={!app || !b ? "What comes back" : kind === "file" ? "Pick what is missing" : `${called(app)} goes back`} note={!app || !b ? "" : kind === "file" ? "Nothing that is there gets overwritten" : ""}>
        {#if app && b && kind === "file"}
          {@const v = fc[b.name]}
          {#if fcFailed[b.name]}
            <Failure error={fcFailed[b.name]} doing="reading what changed" onretry={() => readChanges(b.name)} />
          {:else if !v || v.state === "looking" || v.state === "none"}
            <div class="res" role="status"><Mascot mood="think" size={32} ring /><span><b class="agentv">I compare the files of {called(app)} …</b></span></div>
          {:else if v.state === "newest"}
            <p class="q">This is the newest backup. Back {called(app)} up now, then I show what changed.</p>
            {@render again(app, true)}
          {:else if v.state === "failed"}
            <Failure error={quoted("The backups could not be compared.", v.message)} doing={`comparing the backups of ${called(app)}`} onretry={() => readChanges(b.name, true)} />
          {:else if !v.files.length}
            {#if until}
              <p class="q">No file of {called(app)} was deleted or changed between then and the newest backup, {until}. Did it happen after that? Back {called(app)} up now, then I look again. Was it earlier? Go back further on the line.</p>
              {@render again(app, true)}
            {:else}
              <p class="q">No file of {called(app)} was deleted or changed since then. Was it earlier? Go back further on the line.</p>
            {/if}
            {#if hasDb && copyable(b) && !runOf(`copy:${b.name}`) && asking !== `copy:${b.name}`}
              <Row icon="db" title="Was it an entry, not a file?" note={`What people write in ${called(app)} is no file. Open it as it was ${then}, and take what you miss from there.`}>{#snippet trail()}<button class="b p" onclick={() => (asking = `copy:${b.name}`)}>Open a copy</button>{/snippet}</Row>
            {/if}
          {:else}
            <ChangedFiles files={v.files}>
              {#snippet trail(f)}
                {@const key = `file:${b.name}:${f.path}`}
                {@const c = changeOf(bringing(b, f))}
                {#if c?.phase === "Succeeded"}<Ok text="back" />
                {:else if c && waits(c)}<span class="cap2">waits for a yes</span>
                {:else if c && !FAILED.includes(c.phase)}<span class="cap2">coming back …</span>
                {:else}<button class="b" disabled={doing === key} aria-label="Bring back {base(f.shown)}" onclick={() => bringFile(app, b, f)}>Bring back</button>{/if}
              {/snippet}
            </ChangedFiles>
            {#if v.cut}<p class="q">More changed than shown. Not there? Ask me, or open a copy of the whole app.</p>{/if}
            {#if until}
              <p class="q">This is what changed up to the newest backup, {until}. Did it happen after that? Back {called(app)} up now, then it stands here too.</p>
              {@render again(app, false)}
            {/if}
            {#each Object.keys(tried).filter((k) => k.startsWith(`file:${b.name}:`)) as k (k)}{@render failure(k)}{/each}
          {/if}
          {#each runs.filter((r) => r.file && r.key.startsWith(`file:${b.name}:`)) as r (r.key)}{@render result(r)}{/each}
        {:else if app && b}
          {@const key = `app:${b.name}`}
          {@const r = runOf(key)}
          {#if r}{@render result(r)}
          {:else}
            {#if incomplete(b)}<Row icon="warn" title="This backup lacks the app's keys" note="On this cell that does not matter; on a new one the app may not open its data." />{/if}
            {#if safetyOf(b)}<Row icon="undo" title="From right before you went back" note={`${called(app)} as it was before an earlier backup came back. Pick it to take that back.`} />{/if}
            {#if b.formerTarget}<Row icon="warn" title="It lies in the former place" note="It can only come back once that place is in use again." />{/if}
            <div class="pact">
              {#if asking === key}<span class="sure">Away for a few minutes. What changed since {then} stays in a safety backup, so you can undo it.</span><button class="b p" disabled={doing === key} onclick={() => restore(app, b)}>Yes, bring it back</button><button class="b" onclick={() => (asking = "")}>Cancel</button>
              {:else}<button class="b p" onclick={() => (asking = key)}>Bring {called(app)} back</button>{/if}
              {#if hasDb && asking !== key}<a class="b" href="/databases">To the exact minute</a>{/if}
            </div>
          {/if}
          {@render failure(key)}
        {/if}
        {#if app && b && copyable(b)}
          {@const key = `copy:${b.name}`}
          {@const r = runOf(key)}
          {#if r}{@render result(r)}
          {:else if asking === key}
            <CopyRoom app={app.name} title={called(app)} busy={doing === key} onwait={() => copy(app, b, true)}><div class="or"><span>A copy as it was {then} opens at its own address and takes a little room.</span><button class="b p" disabled={doing === key} onclick={() => copy(app, b)}>Open the copy</button><button class="b" onclick={() => (asking = "")}>Cancel</button></div></CopyRoom>
          {:else if !(kind === "file" && hasDb && fc[b.name]?.state === "listed" && !fc[b.name]?.files.length)}
            <div class="or"><span>{kind === "file" ? "Not in the list, or was it an entry and no file?" : "Only one thing is missing? Take it from a copy, and everything else stays."}</span><button class="b" onclick={() => (asking = key)}>Open a copy</button></div>
          {/if}
          {@render failure(key)}
        {/if}
      </Step>
    {/if}
  </ol>
  {#if kind === "all"}<p class="q new">Is another cell to come here, or was one lost? <button class="lk" onclick={onmove}>Move or bring a cell here</button></p>{/if}
</Fence></section>

<style>
  ol {
    margin: var(--s5) 0 0;
    padding: 0;
  }
  .kinds {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 200px), 1fr));
    gap: var(--s3);
  }
  .kind {
    display: grid;
    justify-items: start;
    gap: 2px;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    text-align: left;
    transition: box-shadow var(--d1) var(--ease), transform var(--d2) var(--ease);
  }
  .kind:hover {
    transform: translateY(-2px);
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  .kind.on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  /* What is gone, and the same thing back. */
  .kind i {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 14px;
    color: var(--mute);
  }
  .kind em {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: var(--r-md);
    background: var(--tint-ink);
    opacity: 0.5;
  }
  .kind em.back {
    background: var(--surface);
    box-shadow: 0 0 22px -4px color-mix(in oklch, var(--g2) 60%, transparent);
    color: var(--ink);
    opacity: 1;
  }
  :global(:root:not([data-lv])) .kind em.back {
    box-shadow: none;
  }
  .sure {
    flex-basis: 100%;
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  .kind small {
    font-size: var(--t-sm);
    line-height: 1.4;
    color: var(--t2);
  }
  .kind b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .q {
    margin: var(--s4) 0 var(--s3);
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .q:first-child {
    margin-top: 0;
  }
  .apps {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(5.25rem, 1fr));
    gap: var(--s4) var(--s2);
  }
  .apps button {
    display: grid;
    justify-items: center;
    gap: 8px;
    min-width: 0;
    padding: 4px 0;
    background: none;
    font-size: var(--t-cap);
    border-radius: var(--r-md);
    transition: transform var(--d2) var(--ease);
  }
  .apps button:hover {
    transform: translateY(-3px);
  }
  .apps span {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sum {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  .res {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 12px;
    padding: 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .pact + .res,
  .res + .res {
    margin-top: 8px;
  }
  .res > span {
    flex: 1 1 220px;
    min-width: 0;
  }
  .res b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .res small {
    display: block;
    margin-top: 2px;
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  .res .b:not(.p) {
    background: var(--surface);
  }
  .or {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
    margin-top: var(--s4);
    padding-top: var(--s3);
    border-top: 1px solid var(--hl);
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .or span {
    flex: 1 1 260px;
  }
  .pact {
    flex-wrap: wrap;
    margin-top: 0;
  }
  .pact .b,
  .or .b {
    gap: 6px;
  }
  .tf {
    margin-top: 8px;
  }
  .ways {
    display: flex;
    flex-wrap: wrap;
    gap: 8px var(--s4);
    margin: 0;
  }
  a.b {
    color: inherit;
  }
  a.b.p {
    color: var(--on-primary);
  }
  @media (prefers-reduced-motion: no-preference) {
    .apps button {
      animation: pop 0.35s calc(var(--k) * 25ms) var(--ease) backwards;
    }
    .kind {
      animation: popin 0.4s calc(var(--i) * 70ms) var(--ease) backwards;
    }
  }
  @media (max-width: 720px) {
    .kind {
      grid-template-columns: auto minmax(0, 1fr);
      align-items: center;
      column-gap: 16px;
    }
    .kind i {
      grid-row: 1 / 3;
      margin: 0;
    }
    .kind b {
      align-self: end;
    }
    .kind small {
      align-self: start;
    }
  }
  /* The narrowest phones: what comes back says it alone. */
  @container sec (max-width: 290px) {
    .kind i > em:first-child,
    .kind i > :global(svg) {
      display: none;
    }
  }
</style>
