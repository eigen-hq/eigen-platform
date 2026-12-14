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
  import Tech from "../../ds/page/Tech.svelte";
  import BackupCopies from "../../ds/viz/BackupCopies.svelte";
  import BackupNights from "../../ds/viz/BackupNights.svelte";
  import RestoreTests from "../../ds/viz/RestoreTests.svelte";
  import Stations from "../../ds/viz/Stations.svelte";
  import OldBackups from "../../views/Backups.svelte";
  import MoveOut from "../../views/MoveOut.svelte";
  import type { PageProps } from "../page";
  import { backedUp, copiesLine, copyable, gapLine, head, keptOn, nightLine, nightsOf, onDay, placeTag, placeTitle, plainOf, restorable, running, stripLines, tests, when, type Kept } from "./backups";
  import PlaceSheet from "./PlaceSheet.svelte";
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
        d.target?.check?.state === "checking"),
  );
  $effect(() => {
    const reload = coalesce(load);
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
    const t = setInterval(load, busy ? 5000 : 20000);
    return () => clearInterval(t);
  });

  const title = (app: string) => d?.apps.find((a) => a.name === app)?.title || app;
  const logo = (a: App) => mark(logoKeys(a));
  const h = $derived(d ? head(d) : null);
  $effect(() => dots.set("/backups", h?.dot === "bad" ? "bad" : h?.acting ? "warn" : undefined));

  // The nights, and the one picked: by default the newest that backed something up.
  const nights = $derived(d ? nightsOf(d.backups) : []);
  let picked = $state(-1);
  const newestKept = $derived(nights.map((n) => n.state !== "miss").lastIndexOf(true));
  const pick = $derived(picked >= 0 && picked < nights.length ? picked : newestKept >= 0 ? newestKept : nights.length - 1);
  const night = $derived(nights[pick]);
  const kept = $derived(night && d ? keptOn(night, d.apps) : []);
  const lines = $derived(stripLines(nights));
  const full = (t: number) => new Date(t).toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" });
  const clock = (iso: string) => new Date(iso).toLocaleTimeString("en-GB", { hour: "numeric", minute: "2-digit" });

  // What waits: no target, a target that fails, apps not backed up.
  const target = $derived(d?.target);
  const failing = $derived(target?.recheck?.state === "failed" && target.recheck.target === target.where);
  const gaps = $derived((d?.gaps ?? []).filter((g) => (g.state === "failed" || g.state === "none") && !g.running));

  // Restoring: an app, one file through a copy, or everything.
  let scope = $state<"app" | "file" | "all">("app");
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

  let sheet = $state<"" | "all" | "move" | "place">("");
  // A place for a copy (E-565): its name, or "" to add one.
  let placeOpen = $state("");
  const openPlace = (name: string) => ((placeOpen = name), (sheet = "place"));
  const cop = $derived(copiesLine(d?.target));
  // A place's check that waits or failed, shown under the picture until the next.
  const placeCheck = $derived(target?.check?.place && target.check.state !== "passed" ? target.check : undefined);

  const lastHere = $derived.by(() => {
    if (!d) return "";
    const r = (d.changes ?? []).filter((c) => c.action === "restore").sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0];
    const b = lastBackup(d.backups);
    if (r && (!b || r.createdAt > b.at)) return `Last here: ${title(r.app)} brought back from a backup, ${ago(r.createdAt)}`;
    return b ? `Last here: ${b.ok ? "backed up" : "a backup failed"}, ${ago(b.at)}` : "Nothing backed up yet";
  });
</script>

{#snippet appLead(a: App)}<AppIcon title={a.title || a.name} mark={logo(a)} size={32} />{/snippet}
{#snippet failure(key: string)}{#if tried[key]}<div class="tf"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}{/snippet}
{#snippet done(key: string)}
  {#if did[key]}<p class="did"><Ok text="Done" /><span>{did[key].text}</span>{#if did[key].href}<a class="lk" href={did[key].href}>{did[key].go} ›</a>{/if}</p>{/if}
{/snippet}

{#if failed}
  <div class="head"><Failure error={failed} doing="reading the backups" onretry={load} /></div>
{:else if !d || !h}
  <Head title="Looking at your backups …" />
{:else}
  <Head title={h.title} sub={h.sub} dot={h.dot} acting={h.acting} about="Backups">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={load}>Try again</button></p>{/if}
  </Head>

  {#if target && (!target.configured || failing || gaps.length)}
    <Need>
      {#if !target.configured}
        <div class="ds-b first"><b>Choose where the backups go</b><span>A place outside the cell: a bucket, a Storage Box, a WebDAV folder or a share in your office. Until there is one, a lost machine takes the data with it.</span></div>
        <div class="pact">{#if admin}<button class="b p" onclick={() => (sheet = "all")}>Set a target</button>{:else}<span class="cap2">An admin sets it here.</span>{/if}{#if ask.can}<button class="b" onclick={() => ask.open("Where should our backups go? Help me pick a place.", "Backups")}>Help me choose</button>{/if}</div>
      {:else if failing}
        <div class="ds-b first"><b>{target.where} does not answer</b><span>{target.recheck?.message || "The last check of the backup target failed."} New backups wait until it answers again.</span></div>
        <div class="pact">{#if admin}<button class="b p" onclick={() => (sheet = "all")}>Check the target</button>{/if}{#if ask.can}<button class="b" onclick={() => ask.open(`The backup target ${target.where} does not answer: ${target.recheck?.message ?? ""}`, "Backups")}>Ask the agent</button>{/if}</div>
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
        {#if night}<div class="nsi"><b>{full(night.at)}{pick === nights.length - 1 ? ", today" : ""}</b><span>{nightLine(night, d.apps)}</span></div>{/if}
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
          <span>{scope === "app" ? `An app goes back to how it was ${night ? onDay(new Date(night.at).toISOString()) : "that night"}. What it holds now stays in a safety backup, so it can be undone.` : scope === "file" ? "A file comes back through a copy: the app as it was that night opens next to the original, which stays untouched." : "If the cell is lost, burns or is stolen."}</span>
        </div>
        <Seg bind:value={scope} options={[["app", "An app"], ["file", "A file"], ["all", "Everything"]]} label="What should come back" />
      </div>
      <div class="nsr">
        {#if scope === "all"}
          <Stations
            label="How everything comes back"
            steps={[
              { icon: "server", title: "A new cell", note: `installed with your backup key and this backup target${target?.places?.length ? ` or ${target.places.length === 1 ? placeTitle(target.places[0]!) : "one of its places"}` : ""}` },
              { icon: "backup", title: "Everything comes back", note: target?.configured ? `from ${target.where}; at most what changed since ${lastBackup(d.backups)?.ok ? when(lastBackup(d.backups)!.at) : "the last backup"} is lost` : "from the backup target, once there is one", key: true },
              { icon: "team", title: "Work goes on", note: "each app runs with its data and keys; people sign in to the new cell" },
            ]}
          />
          {#if admin}
            <Row icon="out" title="Move or bring a cell here" note="Move everything to another cell, or bring a lost cell's apps back from its backups">
              {#snippet trail()}<button class="b" onclick={() => (sheet = "move")}>Open</button>{/snippet}
            </Row>
          {/if}
          <Row icon="book" title="How it works, step by step" note="The guide: bring the apps back on a new cell" href="/guide/restore" />
        {:else if !kept.length}
          <p class="small">No app here keeps backups yet.</p>
        {:else}
          {#each kept as k (k.app.name)}
            {@const b = k.ok}
            {@const key = `${scope}:${b?.name ?? k.app.name}`}
            {@const can = admin && (scope === "app" ? restorable(b) : copyable(b))}
            <Row
              title={k.app.title || k.app.name}
              note={b ? `backed up at ${clock(b.completedAt ?? b.createdAt)}${incomplete(b) ? ", without its keys" : ""}${b.formerTarget ? ", on the former target" : ""}${k.failed ? ", after a failed try" : ""}` : k.failed ? `failed${k.failed.message ? `: ${plainOf(k.failed.message)}` : ""}` : "no backup this night"}
              off={!b}
            >
              {#snippet lead()}{@render appLead(k.app)}{/snippet}
              {#snippet trail()}
                {#if did[key]}<Ok text={scope === "app" ? "asked for" : "copy asked for"} />
                {:else if can && asking !== key}<button class="b" onclick={() => (asking = key)}>{scope === "app" ? "Bring back" : "Open a copy"}</button>
                {:else if scope === "file" && b && !copyable(b) && admin}<span class="cap2">no copy without its keys</span>{/if}
              {/snippet}
            </Row>
            {#if asking === key && b}
              <div class="pline0 ask">
                <span class="cap2">{scope === "app" ? `${k.app.title || k.app.name} stops for a few minutes and comes back as it was ${when(b.completedAt ?? b.createdAt)}. Whatever changed since then is set aside in a safety backup.` : `A copy as it was ${when(b.completedAt ?? b.createdAt)} opens at its own address. It costs a little room while it lives.`}</span>
                <button class="b p" disabled={doing === key} onclick={() => (scope === "app" ? restore(k, b) : copy(k, b))}>{scope === "app" ? "Bring it back" : "Open the copy"}</button>
                <button class="b" onclick={() => (asking = "")}>Cancel</button>
              </div>
            {/if}
            {@render failure(key)}{@render done(key)}
          {/each}
        {/if}
      </div>
    </section>
  </div>

  <div class="dgrid">
    <AskBand title="Lost something?" sub="Say what is missing or broken. I find the backup from before and bring it back." placeholder="What should come back?" about="Backups" suggest={["Someone deleted something yesterday", "An app shows old data since today", "What happens if the cell is lost?"]} />

    <Section icon="server" title="Copies" statement={cop.statement} caption={cop.caption} need={cop.need}>
      {#snippet link()}<button class="lk" onclick={() => (sheet = "all")}>Every backup and setting ›</button>{/snippet}
      {@const second = d.apps.filter((a) => a.data?.secondCopy === "On").length}
      <BackupCopies
        here={{ icon: "server", title: "Your cell", note: `${plural(d.apps.filter(backedUp).length, "app")} with their data${second ? `; ${plural(second, "app")} ${second === 1 ? "keeps" : "keep"} a second copy on another machine` : ""}`, tag: "original" }}
        away={target?.configured
          ? [
              { icon: "cloud", title: kindTitle(target), note: `${target.where ?? ""}; each backup goes here first`, tag: target.recheck ? (target.recheck.state === "failed" ? "check failed" : `checked ${ago(target.recheck.at)}`) : "set", bad: failing },
              ...(target.places ?? []).map((p) => {
                const t = placeTag(p);
                return { icon: p.local ? ("lan" as const) : ("cloud" as const), title: placeTitle(p), note: p.local ? `on your network, ${p.where}` : p.where, tag: t.tag, bad: t.bad, warn: !t.bad && !!p.copy && t.behind && p.copy.state !== "copying", onpick: () => openPlace(p.name) };
              }),
            ]
          : []}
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

{#if sheet === "all"}
  <Sheet title="Every backup and setting" icon="backup" page="/guide/backups" wide onclose={() => ((sheet = ""), load())}><OldBackups {admin} /></Sheet>
{:else if sheet === "move"}
  <Sheet title="Take it along, or bring a cell here" icon="out" page="/guide/move-out" wide onclose={() => ((sheet = ""), load())}><MoveOut /></Sheet>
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
