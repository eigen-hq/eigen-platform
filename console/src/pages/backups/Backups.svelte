<script lang="ts">
  // Backups (E-552): the answer to "is everything safe?", the last nights
  // as the things to pick, what a night brings back per app, where the
  // copies are, whether restoring works, and the company's data to take
  // along. Every role reads; restoring, copies and exports are the admins'.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { incomplete, kindTitle } from "../../lib/backup";
  import { bytes as big, type Change } from "../../lib/change";
  import { lastBackup } from "../../lib/home";
  import { follow } from "../../lib/live";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { plural } from "../../lib/text";
  import { ago, day } from "../../lib/time";
  import { untrack } from "svelte";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Stepper from "../../ds/page/Stepper.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import BackupCopies from "../../ds/viz/BackupCopies.svelte";
  import BackupNights from "../../ds/viz/BackupNights.svelte";
  import ChangedFiles from "../../ds/viz/ChangedFiles.svelte";
  import RestoreTests from "../../ds/viz/RestoreTests.svelte";
  import Stations from "../../ds/viz/Stations.svelte";
  import type { PageProps } from "../page";
  import AllSheet from "./AllSheet.svelte";
  import { backedUp, broughtAs, copiesLine, copyable, gapLine, head, keptOn, lateOf, nightLine, nightsOf, onDay, placeTag, placeTitle, plainOf, restorable, running, stamp, stripLines, tests, when, type Kept } from "./backups";
  import MoveSheet from "./MoveSheet.svelte";
  import PlaceSheet from "./PlaceSheet.svelte";
  import TargetSheet from "./TargetSheet.svelte";
  import { decided, parts, waits } from "./shared";

  type S = components["schemas"];
  type App = S["App"];
  type Backup = S["Backup"];
  type Data = { apps: App[]; backups: Backup[]; target?: S["BackupTarget"]; settings?: S["BackupSettings"]; gaps?: S["BackupGap"][]; changes?: Change[]; exports?: S["Exports"] };

  let { admin }: PageProps = $props();

  let d = $state<Data | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);

  async function load() {
    try {
      const [apps, backups] = await Promise.all([api.GET("/v0/apps").then(must), api.GET("/v0/backups").then(must)]);
      const p = await parts({
        target: api.GET("/v0/backup-target").then(must),
        settings: api.GET("/v0/backup-settings").then(must),
        gaps: api.GET("/v0/backup-gaps").then(must),
        changes: api.GET("/v0/changes").then(must),
        exports: admin ? api.GET("/v0/exports").then(must) : undefined,
      });
      d = { apps, backups: backups.sort((x, y) => y.createdAt.localeCompare(x.createdAt)), ...p.got };
      missed = p.missed;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }

  // Quick while a backup, a restore or an export runs; every event reloads.
  const busy = $derived(
    !!d &&
      (d.backups.some(running) ||
        !!d.changes?.some((c) => c.action === "restore" && c.phase === "Running") ||
        !!d.exports?.exports.some((x) => x.phase === "Pending" || x.phase === "Running") ||
        d.target?.placeCheck?.state === "checking"),
  );
  // One loader for events and the timer, so an older answer never lands
  // after a newer one.
  const reload = coalesce(load);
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
    );
    return () => (clearTimeout(soon), reload.stop(), stop());
  });
  $effect(() => {
    const t = setInterval(reload.run, busy ? 5000 : 20000);
    return () => clearInterval(t);
  });

  const title = (app: string) => d?.apps.find((a) => a.name === app)?.title || app;
  const logo = (a: App) => mark(logoKeys(a));
  const h = $derived(d ? head(d) : null);
  $effect(() => dots.set("/backups", h?.dot === "bad" ? "bad" : h?.acting ? "warn" : undefined));

  // The nights, and the one picked: by default the newest that backed something up.
  const nights = $derived(d ? nightsOf(d.backups) : []);
  let picked = $state(-1);
  // By default the night before the newest that backed something up: what
  // changed since then is what one usually wants back.
  const keptNights = $derived(nights.flatMap((n, i) => (n.state !== "miss" ? [i] : [])));
  const pick = $derived(picked >= 0 && picked < nights.length ? picked : (keptNights.at(-2) ?? keptNights.at(-1) ?? nights.length - 1));
  const night = $derived(nights[pick]);
  const kept = $derived(night && d ? keptOn(night, d.apps) : []);
  const lines = $derived(stripLines(nights));
  const full = (t: number) => new Date(t).toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" });
  const clock = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "numeric", minute: "2-digit" });

  // What waits: no target, a target that fails, apps not backed up.
  const target = $derived(d?.target);
  const failing = $derived(target?.recheck?.state === "failed" && target.recheck.target === target.where);
  const gaps = $derived((d?.gaps ?? []).filter((g) => (g.state === "failed" || g.state === "none") && !g.running));
  // Places that lacked a backup for more than a day (E-570).
  const late = $derived(lateOf(target));

  // Restoring: an app, one file through a copy, or everything.
  let scope = $state<"file" | "app" | "all">("file");
  let asking = $state("");
  let did = $state<Record<string, { text: string; href: string; go: string }>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let doing = $state("");
  async function act(key: string, run: () => Promise<{ text: string; href: string; go: string }>) {
    doing = key;
    delete tried[key];
    try {
      did[key] = await run();
      asking = "";
      await load();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      doing = "";
    }
  }
  const restore = (k: Kept, b: Backup) =>
    act(`app:${b.name}`, async () => {
      const at = when(b.completedAt ?? b.createdAt);
      const c = await decided(must(await api.POST("/v0/apps/{name}/restore", { params: { path: { name: k.app.name } }, body: { backup: b.name, reason: `brought back to the backup of ${at}, asked on the Backups page` } })));
      return {
        text: waits(c) ? `Asked for. It waits for a yes under Changes, since ${k.app.title || k.app.name} is not yours to decide alone.` : `On its way: ${k.app.title || k.app.name} comes back to ${at}. What it holds now stays in a safety backup, so this can be undone.`,
        href: `/changes/${encodeURIComponent(c.name)}`,
        go: waits(c) ? "Open the change" : "Follow it",
      };
    });
  const copy = (k: Kept, b: Backup) =>
    act(`file:${b.name}`, async () => {
      const at = when(b.completedAt ?? b.createdAt);
      const c = await decided(must(await api.POST("/v0/apps/{name}/copy", { params: { path: { name: k.app.name } }, body: { backup: b.name, reason: `a look into the backup of ${at}, asked on the Backups page` } })));
      return {
        text: waits(c) ? "Asked for. The copy waits for a yes under Changes." : `A copy of ${k.app.title || k.app.name} as it was ${at} comes up next to it in a few minutes. Take what you need, then remove the copy on its page.`,
        href: waits(c) ? `/changes/${encodeURIComponent(c.name)}` : `/apps/${encodeURIComponent(`${k.app.name}-copy`)}`,
        go: waits(c) ? "Open the change" : "Open the copy",
      };
    });
  const again = (app: string) =>
    act(`again:${app}`, async () => {
      must(await api.POST("/v0/backups", { body: { apps: [app] } }));
      return { text: `${title(app)} is being backed up again.`, href: "", go: "" };
    });

  // One file back (E-570): the apps that kept files that night, each with
  // its first backup of the day, so a backup made later that day (Back up
  // now) is the newer one to compare with.
  type Changes = S["BackupChanges"];
  type Changed = Changes["files"][number];
  const withFiles = $derived(
    night && d
      ? d.apps.filter(backedUp).flatMap((a) => {
          const b = night.backups.filter((x) => x.app === a.name && restorable(x) && x.holds?.includes("files")).at(-1);
          return b ? [{ app: a, b }] : [];
        })
      : [],
  );
  let chosen = $state("");
  const fileApp = $derived(withFiles.find((x) => x.app.name === chosen) ?? withFiles[0]);
  // One app back: the app picked, else the first one that night kept.
  const keptApp = $derived(kept.find((k) => k.app.name === chosen) ?? kept.find((k) => k.ok) ?? kept[0]);
  const newestOf = $derived(fileApp && d ? d.backups.find((b) => b.app === fileApp.app.name && restorable(b))?.name : undefined);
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
  $effect(() => {
    const name = admin && scope === "file" ? fileApp?.b.name : undefined;
    void newestOf; // a newer backup of the app: compare again
    if (!name) return;
    untrack(() => readChanges(name));
    const t = setInterval(() => untrack(() => fc[name]?.state === "looking" && readChanges(name)), 3000);
    return () => clearInterval(t);
  });
  // The files asked back here, by backup and path, with their change.
  let fileAsk = $state("");
  let fileTry = $state("");
  let fileRuns = $state<{ key: string; file: Changed; change: string }[]>([]);
  const bringFile = (app: App, b: Backup, f: Changed) =>
    act(`file:${b.name}:${f.path}`, async () => {
      const c = await decided(must(await api.POST("/v0/apps/{name}/restore", { params: { path: { name: app.name } }, body: { backup: b.name, path: f.path, reason: `bring back one file as it was ${when(b.completedAt ?? b.createdAt)}, asked on the Backups page` } })));
      fileRuns = [{ key: `${b.name}:${f.path}`, file: f, change: c.name }, ...fileRuns.filter((r) => r.key !== `${b.name}:${f.path}`)];
      return { text: "", href: "", go: "" };
    });
  const runOf = (key: string) => {
    const r = fileRuns.find((x) => x.key === key);
    return r && { ...r, c: d?.changes?.find((c) => c.name === r.change) };
  };
  const base = (p: string) => p.split("/").pop() ?? p;
  const shortDay = (iso: string) => day(iso).replace(/^(Today|Yesterday)$/, (x) => x.toLowerCase());

  // The restore tests (E-275).
  const tested = $derived(d ? tests(d.apps) : []);
  const held = $derived((d?.apps ?? []).filter((a) => backedUp(a) && a.restoreTestHeld));
  const flops = $derived(tested.filter((t) => !t.passed));

  // The company's data to take along (E-507).
  const exp = $derived(d?.exports);
  const live = (p?: string) => p === "Pending" || p === "Running";
  const writing = $derived(exp?.exports.find((x) => live(x.phase)));
  const ready = $derived(exp?.exports.find((x) => x.phase === "Completed"));
  let fetching = $state("");
  async function download(folder: string) {
    fetching = folder;
    delete tried[`dl:${folder}`];
    try {
      const blob = must(await api.GET("/v0/exports/{folder}/download", { params: { path: { folder } }, parseAs: "blob" })) as unknown as Blob;
      const a = document.createElement("a");
      a.href = URL.createObjectURL(blob);
      a.download = `${folder}.zip`;
      a.click();
      URL.revokeObjectURL(a.href);
    } catch (e) {
      tried[`dl:${folder}`] = { error: e, again: () => download(folder) };
    } finally {
      fetching = "";
    }
  }
  const startExport = () =>
    act("export", async () => {
      must(await api.POST("/v0/exports"));
      return { text: "The export is being written. It takes a while for large files; this page shows how far it got.", href: "", go: "" };
    });
  type Every = "" | "month" | "quarter";
  const setEvery = (every: Every) =>
    act("every", async () => {
      must(await api.PUT("/v0/exports/schedule", { body: { every } }));
      return { text: every ? `An export now starts by itself every ${every}.` : "Exports start only when you ask.", href: "", go: "" };
    });

  let sheet = $state<"" | "all" | "move" | "place" | "target">("");
  // A place for a copy (E-565): its name, or "" to add one.
  let placeOpen = $state("");
  const openPlace = (name: string) => ((placeOpen = name), (sheet = "place"));
  const cop = $derived(copiesLine(d?.target));
  // A place's check that waits or failed, shown under the picture until the next.
  const placeCheck = $derived(target?.placeCheck?.state !== "passed" ? target?.placeCheck : undefined);

  const lastHere = $derived.by(() => {
    if (!d) return "";
    const r = (d.changes ?? []).filter((c) => c.action === "restore").sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0];
    const b = lastBackup(d.backups);
    if (r && (!b || r.createdAt > b.at)) return `Last here: ${r.path ? `a file of ${title(r.app)}` : title(r.app)} brought back from a backup, ${ago(r.createdAt)}`;
    return b ? `Last here: ${b.ok ? "backed up" : "a backup failed"}, ${ago(b.at)}` : "Nothing backed up yet";
  });
</script>

{#snippet appLead(a: App)}<AppIcon title={a.title || a.name} mark={logo(a)} size={32} />{/snippet}
{#snippet failure(key: string)}{#if tried[key]}<div class="tf"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}{/snippet}
{#snippet done(key: string)}
  {#if did[key]}<p class="did"><Ok text="Done" /><span>{did[key].text}</span>{#if did[key].href}<a class="lk" href={did[key].href}>{did[key].go} ›</a>{/if}</p>{/if}
{/snippet}

{#snippet files()}
  <div class="pline0">
    <span class="cap2">As of</span>
    <Stepper value={night ? shortDay(new Date(night.at).toISOString()).replace(/^./, (x) => x.toUpperCase()) : "No night yet"} label="Which night" down={() => (picked = Math.max(0, pick - 1))} up={() => (picked = Math.min(nights.length - 1, pick + 1))} min={pick <= 0} max={pick >= nights.length - 1} />
  </div>
  {#if !admin}
    <p class="small">An admin brings files back here: the names of the files are what the apps hold.</p>
  {:else if !fileApp}
    <p class="small">No app kept files in a backup this night. An app that keeps its data in a database comes back to the minute under An app.</p>
  {:else}
    {@const b = fileApp.b}
    {@const v = fc[b.name]}
    <div class="chips" class:icons={withFiles.length > 6} role="group" aria-label="Which app">
      {#each withFiles as x, i (i)}
        <button type="button" class:on={x.app.name === fileApp.app.name} aria-pressed={x.app.name === fileApp.app.name} title={x.app.title || x.app.name} onclick={() => (chosen = x.app.name)}><AppIcon title={x.app.title || x.app.name} mark={logo(x.app)} size={withFiles.length > 6 ? 28 : 20} /><span>{x.app.title || x.app.name}</span></button>
      {/each}
    </div>
    {#if fcFailed[b.name]}
      <Failure error={fcFailed[b.name]} doing="reading what changed" onretry={() => readChanges(b.name)} />
    {:else if !v || v.state === "looking" || v.state === "none"}
      <p class="small looking" role="status">Looking what changed in {fileApp.app.title || fileApp.app.name} since then …</p>
    {:else if v.state === "newest"}
      <p class="small">This is {fileApp.app.title || fileApp.app.name}'s newest backup. Back it up now, then I show what changed since.</p>
      <div class="pact"><button class="b p" disabled={doing === `again:${fileApp.app.name}`} onclick={() => again(fileApp.app.name)}>Back up now</button></div>
      {@render failure(`again:${fileApp.app.name}`)}{@render done(`again:${fileApp.app.name}`)}
    {:else if v.state === "failed"}
      <p class="small bad">{v.message || "The backups could not be compared."}</p>
      <div class="pact"><button class="b" onclick={() => readChanges(b.name, true)}>Try again</button>{#if ask.can}<button class="b" onclick={() => ask.open(`I want a file of ${fileApp.app.title || fileApp.app.name} back as it was ${when(b.completedAt ?? b.createdAt)}, but the backups could not be compared: ${v.message ?? ""}`, "Backups")}>Ask the agent</button>{/if}</div>
    {:else if !v.files.length}
      <p class="small">Nothing in {fileApp.app.title || fileApp.app.name}'s files changed since then.</p>
    {:else}
      <ChangedFiles files={v.files}>
        {#snippet trail(f)}
          {@const run = runOf(`${b.name}:${f.path}`)}
          {#if run?.c?.phase === "Succeeded"}<Ok text="back" />
          {:else if run?.c?.phase === "WaitingForApproval"}<span class="cap2">waits for a yes</span>
          {:else if run?.c && run.c.phase !== "Failed" && run.c.phase !== "Rejected" && run.c.phase !== "RolledBack"}<span class="cap2">coming back …</span>
          {:else}<button class="b" onclick={() => (fileAsk = `${b.name}:${f.path}`)}>Bring back</button>{/if}
        {/snippet}
      </ChangedFiles>
      {#each v.files as f, i (i)}
        {#if fileAsk === `${b.name}:${f.path}`}
          <div class="pline0 ask">
            <span class="cap2">{base(f.shown)} comes back as it was {when(b.completedAt ?? b.createdAt)}, next to the original. Nothing is overwritten.</span>
            <button class="b p" disabled={doing === `file:${b.name}:${f.path}`} onclick={() => ((fileTry = `file:${b.name}:${f.path}`), bringFile(fileApp.app, b, f), (fileAsk = ""))}>Bring it back</button>
            <button class="b" onclick={() => (fileAsk = "")}>Cancel</button>
          </div>
        {/if}
      {/each}
      {#if v.cut}<p class="small">More changed than shown. Not there? Ask me, or open a copy below.</p>{/if}
    {/if}
    {#each fileRuns.filter((r) => r.key.startsWith(`${b.name}:`)) as r, i (i)}
      {@const c = d?.changes?.find((x) => x.name === r.change)}
      {@const got = broughtAs(r.file.path, c?.output)}
      {#if c?.phase === "Succeeded" && got}
        <p class="did"><Ok text="Back" /><span>{got.beside ? `The file is back next to the old one, as ${got.name}.` : `The file is back where it was, as ${got.name}.`} Some apps keep their own list of files and show it only after they next look through them.</span></p>
      {:else if c?.phase === "Failed" || c?.phase === "Rejected" || c?.phase === "RolledBack"}
        <p class="did bad"><span>{base(r.file.shown)} did not come back{c.phase === "Rejected" ? ": the change was turned down" : `: ${plainOf(c.message) || "the change failed"}`}.</span><a class="lk" href={`/changes/${encodeURIComponent(c.name)}`}>Open the change ›</a></p>
      {:else if c?.phase === "WaitingForApproval"}
        <p class="did"><span>Asked for: {base(r.file.shown)} waits for an admin's yes under Changes.</span><a class="lk" href={`/changes/${encodeURIComponent(c.name)}`}>Open the change ›</a></p>
      {:else}
        <p class="did" role="status"><span>{base(r.file.shown)} is coming back as it was {when(b.completedAt ?? b.createdAt)} …</span></p>
      {/if}
    {/each}
    {@render failure(fileTry)}
    {#if copyable(b)}
      <Row icon="copy" title={`Or open ${fileApp.app.title || fileApp.app.name} as it was then`} note="a whole copy at its own address, for a file this list does not show">
        {#snippet trail()}{#if did[`file:${b.name}`]}<Ok text="copy asked for" />{:else if asking !== `file:${b.name}`}<button class="b" onclick={() => (asking = `file:${b.name}`)}>Open a copy</button>{/if}{/snippet}
      </Row>
      {#if asking === `file:${b.name}`}
        <div class="pline0 ask">
          <span class="cap2">A copy as it was {when(b.completedAt ?? b.createdAt)} opens at its own address. It costs a little room while it lives.</span>
          <button class="b p" disabled={doing === `file:${b.name}`} onclick={() => copy({ app: fileApp.app, ok: b }, b)}>Open the copy</button>
          <button class="b" onclick={() => (asking = "")}>Cancel</button>
        </div>
      {/if}
      {@render failure(`file:${b.name}`)}{@render done(`file:${b.name}`)}
    {/if}
  {/if}
{/snippet}

{#if failed}
  <div class="head"><Failure error={failed} doing="reading the backups" onretry={load} /></div>
{:else if !d || !h}
  <Head title="Looking at your backups …" />
{:else}
  <Head title={h.title} sub={h.sub} dot={h.dot} acting={h.acting} about="Backups">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={load}>Try again</button></p>{/if}
  </Head>

  {#if target && (!target.configured || failing || gaps.length || late.length)}
    <Need>
      {#if !target.configured}
        <div class="ds-b first"><b>Choose where the backups go</b><span>A place outside the cell: a bucket, a Storage Box, a WebDAV folder or a share in your office. Until there is one, a lost machine takes the data with it.</span></div>
        <div class="pact">{#if admin}<button class="b p" onclick={() => (sheet = "target")}>Set a target</button>{:else}<span class="cap2">An admin sets it here.</span>{/if}{#if ask.can}<button class="b" onclick={() => ask.open("Where should our backups go? Help me pick a place.", "Backups")}>Help me choose</button>{/if}</div>
      {:else if failing}
        <div class="ds-b first"><b>The backup target does not answer</b><span>{plainOf(target.recheck?.message) || "The last check failed."} New backups wait until it answers again.</span></div>
        <div class="pact"><button class="b p" onclick={() => (sheet = "target")}>Open the target</button>{#if ask.can}<button class="b" onclick={() => ask.open(`The backup target ${target.where} does not answer: ${target.recheck?.message ?? ""}`, "Backups")}>Ask the agent</button>{/if}</div>
      {:else}
        {#each gaps as g (g.app)}
          {@const a = d.apps.find((x) => x.name === g.app)}
          <Row title={title(g.app)} note={gapLine(g) + (g.message ? ` ${plainOf(g.message).split(/(?<=[.!?]) /)[0]}` : "")}>
            {#snippet lead()}{#if a}{@render appLead(a)}{:else}<span class="mt neu"><Icon name="backup" /></span>{/if}{/snippet}
          </Row>
          {#if admin || ask.can}
            <div class="pact">
              {#if admin}<button class="b p" disabled={doing === `again:${g.app}`} onclick={() => again(g.app)}>Try again</button>{/if}
              {#if ask.can}<button class="b" onclick={() => ask.open(`Why is ${title(g.app)} not backed up? ${gapLine(g)}`, title(g.app))}>Ask</button>{/if}
            </div>
          {/if}
          {@render failure(`again:${g.app}`)}{@render done(`again:${g.app}`)}
        {/each}
        {#each late as p, i (i)}
          <Row icon={p.local ? "lan" : "cloud"} title={placeTitle(p)} note={`${p.copy?.state === "failed" && p.copy.message ? `${plainOf(p.copy.message)}; ` : ""}behind since ${when(p.late ?? p.added)}`}>
            {#snippet trail()}<button class="b" onclick={() => openPlace(p.name)}>Open</button>{/snippet}
          </Row>
          {#if ask.can}<div class="pact"><button class="b p" onclick={() => ask.open(`The copy of our backups to ${placeTitle(p)} is behind since ${when(p.late ?? p.added)}${p.copy?.message ? `: ${p.copy.message}` : ""}. Fix this with me.`, "Backups")}>Fix it with me</button></div>{/if}
        {/each}
      {/if}
    </Need>
  {/if}

  <div class="dh">
    <span class="ct"><Icon name="backup" /><span>The last {plural(nights.length, "night")}</span></span>
    <span class="nleg"><span><i></i>backed up</span><span><i class="re"></i>caught up</span><span><i class="ms"></i>none</span></span>
  </div>
  <div class="dwrap col">
    <section class="dsec">
      <div class="ds-b first"><b>{lines.title}</b><span>{lines.caption}</span></div>
      {#if nights.length}
        <BackupNights {nights} bind:pick={() => pick, (v) => (picked = v)} />
        {#if night}<div class="nsi"><b>{full(night.at)}{new Date(night.at).toDateString() === new Date().toDateString() ? ", today" : ""}</b><span>{nightLine(night, d.apps)}</span></div>{/if}
      {/if}
      <Tech
        cells={[
          ["Backups go to", target?.configured ? `${kindTitle(target)}: ${target.where ?? ""}` : "nowhere yet"],
          ["Kept", d.settings ? `${d.settings.retentionDays} days; each app's newest ${d.settings.keepCopies} longer` : "unknown"],
          ["Last check of the target", target?.recheck ? `${target.recheck.state}, ${ago(target.recheck.at)}` : "none yet"],
          ["Backed up", `${plural(d.apps.filter(backedUp).length, "app")}; personal apps and copies keep none`],
        ]}
      />
    </section>

    <section class="dsec">
      <div class="rs-h">
        <div class="ds-b first">
          <b>Bring something back</b>
          <span>{scope === "app" ? `An app goes back to ${night ? onDay(new Date(night.at).toISOString()) : "that night"}. I keep today's state as a copy.` : scope === "file" ? "Files come back as a copy next to the original. Nothing is overwritten." : "If the cell is lost, stolen or burns."}</span>
        </div>
        <Seg bind:value={scope} options={[["file", "A file"], ["app", "An app"], ["all", "Everything"]]} label="What should come back" />
      </div>
      <div class="nsr">
        {#if scope === "all"}
          <Stations
            label="How everything comes back"
            steps={[
              { icon: "server", title: "A new cell", note: "installed with your backup key" },
              { icon: "backup", title: "Everything comes back", note: target?.configured ? `from the copies outside. You lose at most what changed since ${lastBackup(d.backups)?.ok ? when(lastBackup(d.backups)!.at) : "the last backup"}.` : "from the copies outside, once there are some", key: true },
              { icon: "team", title: "Work goes on", note: "every app with its data; people sign in as before" },
            ]}
          />
          {#if admin}
            <Row icon="out" title="Move or bring a cell here" note="everything to another cell, or a lost cell's apps back here">
              {#snippet trail()}<button class="b" onclick={() => (sheet = "move")}>Open</button>{/snippet}
            </Row>
          {/if}
          <Row icon="book" title="How it works, step by step" note="the guide to bring everything back on a new cell" href="/guide/restore" />
        {:else if scope === "file"}
          {@render files()}
        {:else if !keptApp}
          <p class="small">No app here keeps backups yet.</p>
        {:else}
          {@const k = keptApp}
          {@const b = k.ok}
          {@const key = `app:${b?.name ?? k.app.name}`}
          <div class="chips" class:icons={kept.length > 6} role="radiogroup" aria-label="Which app">
            {#each kept as x, i (i)}
              <button type="button" role="radio" class:on={x.app.name === k.app.name} aria-checked={x.app.name === k.app.name} class:none={!x.ok} title={x.app.title || x.app.name} onclick={() => ((chosen = x.app.name), (asking = ""))}><AppIcon title={x.app.title || x.app.name} mark={logo(x.app)} size={kept.length > 6 ? 28 : 20} /><span>{x.app.title || x.app.name}</span></button>
            {/each}
          </div>
          <Row
            title={k.app.title || k.app.name}
            note={b ? `backed up at ${clock(b.completedAt ?? b.createdAt)}${incomplete(b) ? ", without its keys" : ""}${b.formerTarget ? ", on the former target" : ""}${k.failed ? ", after a failed try" : ""}` : k.failed ? `failed${k.failed.message ? `: ${plainOf(k.failed.message)}` : ""}` : "no backup this night"}
            off={!b}
          >
            {#snippet lead()}{@render appLead(k.app)}{/snippet}
            {#snippet trail()}
              {#if did[key]}<Ok text="asked for" />
              {:else if admin && restorable(b) && asking !== key}<button class="b p" onclick={() => (asking = key)}>Bring back</button>
              {:else if !admin && b}<span class="cap2">an admin brings it back</span>{/if}
            {/snippet}
          </Row>
          {#if asking === key && b}
            <div class="pline0 ask">
              <span class="cap2">{k.app.title || k.app.name} stops for a few minutes and comes back as it was {when(b.completedAt ?? b.createdAt)}. What changed since stays in a safety backup.</span>
              <button class="b p" disabled={doing === key} onclick={() => restore(k, b)}>Bring it back</button>
              <button class="b" onclick={() => (asking = "")}>Cancel</button>
            </div>
          {/if}
          {@render failure(key)}{@render done(key)}
        {/if}
      </div>
    </section>
  </div>

  <div class="dgrid">
    <AskBand title="Lost something?" sub="Say what is missing or broken. I find the backup from before and bring it back." placeholder="What should come back?" about="Backups" suggest={["Someone deleted something yesterday", "An app shows old data since today", "What happens if the cell is lost?"]} />

    <Section icon="server" title="Copies" statement={cop.statement} caption={cop.caption} need={cop.need}>
      {#snippet link()}<button class="lk" onclick={() => (sheet = "all")}>Every backup and setting ›</button>{/snippet}
      {@const second = d.apps.filter((a) => a.data?.secondCopy === "On").length}
      {@const last = lastBackup(d.backups)}
      {@const places = (target?.places ?? []).map((p) => {
        const t = placeTag(p);
        const c = p.copy;
        const tag = t.bad ? "copy failed" : c?.state === "copying" ? "copying" : t.behind ? "behind" : stamp(c?.copied ?? c?.ended ?? p.added);
        return { local: !!p.local, icon: p.local ? ("lan" as const) : ("cloud" as const), title: placeTitle(p), note: p.local ? "a copy on your network" : "another place", tag, bad: t.bad, warn: !t.bad && !!c && t.behind && c.state !== "copying", onpick: () => openPlace(p.name) };
      })}
      <BackupCopies
        here={[{ icon: "server", title: "Your cell", note: second ? `original, ${plural(second, "app")} twice` : "the original", tag: last?.ok ? stamp(last.at) : "" }, ...places.filter((p) => p.local)]}
        away={target?.configured ? [{ icon: "cloud", title: kindTitle(target), note: "first copy", tag: failing ? "no answer" : last?.ok ? stamp(last.at) : "set", bad: failing, onpick: () => (sheet = "target") }, ...places.filter((p) => !p.local)] : []}
      />
      {#if placeCheck}
        <p class="pchk" class:bad={placeCheck.state === "failed"} role="status">
          {placeCheck.state === "checking" ? `Checking ${placeCheck.target} before it holds a copy …` : `${placeCheck.target} did not pass its check${admin && placeCheck.message ? `: ${placeCheck.message}` : ""}. Nothing was added.`}
        </p>
      {/if}
      {#if target?.configured && (admin || ask.can)}
        <div class="pact">
          {#if admin}<button class="b" onclick={() => openPlace("")}><Icon name="plus" size={14} />Add a place</button>{/if}
          {#if ask.can && !(target.places ?? []).length}<button class="b" onclick={() => ask.open("Where should a second copy of our backups go? Help me pick a place.", "Backups")}>Help me choose</button>{/if}
        </div>
      {/if}
    </Section>

    <Section icon="sec" title="Restore test" statement={!tested.length ? "Not tried yet" : flops.length ? `${flops.length === 1 ? (flops[0]!.app.title || flops[0]!.app.name) : plural(flops.length, "app")} did not come back` : "Restoring works"} caption={`Once a week I bring each app's newest backup back as a hidden copy, check that it starts, and remove it.${tested.length ? ` The newest test ran ${ago(tested[0]!.at)}.` : ""}`} need={flops.length > 0}>
      {#if tested.length}<RestoreTests tests={tested.map((t) => ({ title: t.app.title || t.app.name, at: t.at, passed: t.passed }))} />{/if}
      {#each flops as t (t.app.name)}
        <Row title={t.app.title || t.app.name} note={plainOf(t.message) || "The copy did not come up."}>
          {#snippet lead()}{@render appLead(t.app)}{/snippet}
          {#snippet trail()}{#if ask.can}<button class="b" onclick={() => ask.open(`The restore test of ${t.app.title || t.app.name} failed: ${t.message ?? ""}. Why, and what do we do?`, t.app.title || t.app.name)}>Ask</button>{:else}<time>{ago(t.at)}</time>{/if}{/snippet}
        </Row>
      {/each}
      {#each held as a (a.name)}
        <Row title={a.title || a.name} note={`Not tested: ${a.restoreTestHeld!.message}. I try again in a day.`}>
          {#snippet lead()}{@render appLead(a)}{/snippet}
          {#snippet trail()}<time>{ago(a.restoreTestHeld!.at)}</time>{/snippet}
        </Row>
      {/each}
      {#if tested.length && !flops.length && !held.length}<p class="small">{plural(tested.length, "app")} came up from their newest backup.</p>{/if}
    </Section>

    {#if exp}
      <Section icon="out" title="Take it along" statement={writing ? "Writing an export" : ready ? `Everything, ${big(ready.bytes)}, ready to take` : "No export yet"} caption="An export holds every app's data, the people and the settings in open formats, in the backup target. Another cell takes it in; so can any other tool.">
        {#snippet link()}<button class="lk" onclick={() => (sheet = "move")}>Details ›</button>{/snippet}
        {#if writing}
          <Row icon="out" title="Writing now" note={`${writing.apps.filter((a) => a.phase === "Completed").length} of ${plural(writing.apps.length, "app")} done`}>
            {#snippet trail()}<span class="cflag warn"><i></i>Working</span>{/snippet}
          </Row>
        {/if}
        {#if ready}
          <Row icon="files" title={`Export of ${day(ready.completed ?? ready.started ?? "")}`} note={`${plural(ready.apps.length, "app")}, ${big(ready.bytes)}${ready.left.length ? `; ${plural(ready.left.length, "thing")} cannot move, see Details` : ""}`}>
            {#snippet trail()}<button class="b" disabled={fetching === ready.folder} onclick={() => download(ready.folder)}>{fetching === ready.folder ? "Downloading …" : "Download"}</button>{/snippet}
          </Row>
          {@render failure(`dl:${ready.folder}`)}
        {/if}
        {#if exp.exports[0]?.phase === "Failed"}
          <Row icon="warn" title="The last export is not complete" note={plainOf(exp.exports[0].message) || "It stopped."} />
        {/if}
        <div class="pline0 end">
          <span class="cap2">Starts by itself</span>
          <Seg bind:value={() => (exp.every ?? "") as Every, setEvery} options={[["", "By hand"], ["month", "Monthly"], ["quarter", "Quarterly"]]} label="How often an export starts" />
          {#if !writing}<button class="b p" disabled={doing === "export"} onclick={startExport}>Export now</button>{/if}
        </div>
        {@render failure("export")}{@render failure("every")}{@render done("export")}
      </Section>
    {/if}

    <Last text={lastHere} label="backups" />
  </div>
{/if}

{#if sheet === "all" && d}
  <Sheet title="Every backup and setting" icon="backup" page="/guide/backups" wide onclose={() => (sheet = "")}>
    <AllSheet apps={d.apps} backups={d.backups} gaps={d.gaps} settings={d.settings} configured={!!target?.configured} {admin} onchanged={load} />
  </Sheet>
{:else if sheet === "move"}
  <Sheet title="Take it along, or bring a cell here" icon="out" page="/guide/move-out" wide onclose={() => ((sheet = ""), load())}><MoveSheet apps={d?.apps} /></Sheet>
{:else if sheet === "target" && target}
  <Sheet title={target.configured ? kindTitle(target) : "Where the backups go"} icon="cloud" page="/guide/backups" onclose={() => (sheet = "")}>
    <TargetSheet {target} {admin} onchanged={load} />
  </Sheet>
{:else if sheet === "place" && target}
  {@const p = (target.places ?? []).find((x) => x.name === placeOpen)}
  <Sheet title={p ? placeTitle(p) : "Add a place for a copy"} icon={p?.local ? "lan" : "cloud"} page="/guide/backups" onclose={() => (sheet = "")}>
    <PlaceSheet place={p} {target} {admin} onchanged={load} onclose={() => (sheet = "")} />
  </Sheet>
{/if}

<style>
  .head {
    padding: calc(var(--s8) + var(--s4)) var(--pad) 0;
  }
  .missed {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  .nleg {
    display: flex;
    gap: 16px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .nleg span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .nleg i {
    width: 5px;
    height: 12px;
    border-radius: var(--r-xs);
    background: var(--viz);
  }
  .nleg i.re {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--viz);
  }
  .nleg i.ms {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .nsi {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 12px;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
    line-height: 1.35;
    color: var(--mute);
  }
  .nsi b {
    color: var(--ink);
  }
  .rs-h {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--s3) var(--s4);
    flex-wrap: wrap;
    margin-bottom: var(--s3);
  }
  .rs-h .ds-b {
    margin-bottom: 0;
  }
  .nsr {
    border-top: 1px solid var(--hl);
    padding-top: var(--s3);
  }
  .pline0.ask {
    padding: 4px 0 12px 44px;
  }
  .pline0.ask .cap2 {
    flex: 1 1 260px;
  }
  .tf {
    padding: 0 0 8px 44px;
  }
  .did {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 8px;
    margin: 0;
    padding: 0 0 10px 44px;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .did .lk {
    font-size: var(--t-sm);
  }
  .pact .cap2 {
    align-self: center;
    font-size: var(--t-sm);
  }
  .chips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0 0 var(--s3);
  }
  .chips button {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 36px;
    padding: 0 12px 0 6px;
    border: 1px solid var(--line);
    border-radius: var(--r-pill);
    background: var(--surface);
    font: inherit;
    font-size: var(--t-sm);
    color: var(--t2);
    cursor: pointer;
  }
  /* Many apps: their logos only, the name on hover and for screen readers. */
  .chips.icons {
    gap: 4px;
  }
  .chips.icons button {
    width: 40px;
    height: 40px;
    padding: 0;
    justify-content: center;
    border-color: transparent;
    background: none;
  }
  .chips.icons button span {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  .chips.icons button.on {
    border: 1.5px solid var(--ink);
  }
  .chips button.none {
    opacity: 0.55;
  }
  .chips button.on {
    border-color: var(--ink);
    color: var(--ink);
    font-weight: 600;
  }
  .chips button:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
  }
  .small.bad,
  .did.bad {
    color: var(--bad);
  }
  .small.looking {
    padding: var(--s2) 0;
  }
  .pchk {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .pchk.bad {
    color: var(--bad);
  }
  @media (max-width: 720px) {
    .head {
      padding: var(--s6) var(--s4) 0;
    }
    .pline0.ask,
    .tf,
    .did {
      padding-left: 0;
    }
    .nleg {
      display: none;
    }
  }
</style>
