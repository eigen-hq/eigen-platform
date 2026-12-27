<script module lang="ts">
  import { Code } from "../../shell/code.svelte";
  // One click deeper: its code comes once the page stands.
  const ALL = new Code(() => import("./AllSheet.svelte"));
  const OUT = new Code(() => import("./OutSheet.svelte"));
  const END = new Code(() => import("./EndSheet.svelte"));
  const MOVE = new Code(() => import("./MoveSheet.svelte"));
  const TARGET = new Code(() => import("./TargetSheet.svelte"));
  const PLACE = new Code(() => import("./PlaceSheet.svelte"));
</script>

<script lang="ts">
  // Backups (E-552, E-577): the answer to "is everything safe?", a picture
  // of where everything lies and the last nights, bringing something back
  // in three steps, the proof that it works, how long copies stay, and the
  // company's data to take along. Every role reads; restoring, places and
  // exports are the admins'.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { KEEP, kindTitle, sheetGap } from "../../lib/backup";
  import { bytes as big, type Change } from "../../lib/change";
  import { takeSheet } from "../../lib/emergency";
  import { lastBackup } from "../../lib/home";
  import { follow } from "../../lib/live";
  import { logoKeys, mark } from "../../lib/logos";
  import { visit } from "../../lib/visit";
  import { planned } from "../../lib/planned";
  import { SAVING, saveExport } from "../../lib/save";
  import { plainOf, plural, quoted, sentenceOf } from "../../lib/text";
  import { ago, dayIn, onDay } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { areas } from "../../lib/weeklog";
  import { ask } from "../../shell/ask.svelte";
  import { soon } from "../../shell/code.svelte";
  import { dots } from "../../shell/dots.svelte";
  import Part from "../../shell/Part.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import BackupNights from "../../ds/viz/BackupNights.svelte";
  import MoonMonth from "../../ds/viz/MoonMonth.svelte";
  import RestoreTests from "../../ds/viz/RestoreTests.svelte";
  import { itemPath } from "../../lib/route";
  import type { PageProps } from "../page";
  import Along from "./Along.svelte";
  import { backedUp, causeOf, checkFailed, copiesLine, gapLine, head, lateOf, nightSays, nightsOf, oneFewer, placeTag, placeTitle, restorable, running, stamp, stripLines, tests, when } from "./backups";
  import BringBack from "./BringBack.svelte";
  import CopiesPicture, { type Spot } from "./CopiesPicture.svelte";
  import { parts } from "./shared";
  import Notice from "../../lib/ui/Notice.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  type S = components["schemas"];
  type App = S["App"];
  type Backup = S["Backup"];
  type Data = { apps: App[]; backups: Backup[]; target?: S["BackupTarget"]; settings?: S["BackupSettings"]; gaps?: S["BackupGap"][]; changes?: Change[]; exports?: S["Exports"] };

  let { admin, open, onnavigate }: PageProps = $props();

  let d = $state<Data | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);
  // What did not load, as the line at the end says it.
  const PART: Record<string, string> = { target: "where they go", settings: "your settings", gaps: "the gaps", changes: "what changed", exports: "your exports" };

  async function load(from = api) {
    try {
      // All reads start at once; the statement needs the gaps and the target too.
      const asked = parts({
        target: from.GET("/v0/backup-target").then(must),
        settings: from.GET("/v0/backup-settings").then(must),
        gaps: from.GET("/v0/backup-gaps").then(must),
        changes: from.GET("/v0/changes").then(must),
        exports: admin ? from.GET("/v0/exports").then(must) : undefined,
      });
      const [apps, backups] = await Promise.all([from.GET("/v0/apps").then(must), from.GET("/v0/backups").then(must)]);
      const p = await asked;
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
  const reload = visit(load);
  soon(() => d, ALL, OUT, END, MOVE, TARGET, PLACE);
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
  const h = $derived.by(() => {
    if (!d) return null;
    const x = head(d);
    return !admin && d.target && !d.target.configured ? { ...x, sub: "As soon as an admin chooses a place outside the cell, I back up everything every night." } : x;
  });
  $effect(() => dots.set("/backups", h?.dot === "bad" ? "bad" : h?.acting ? "warn" : undefined));

  // The nights, and the one picked: by default the newest.
  const nights = $derived(d ? nightsOf(d.backups, undefined, undefined, d.apps) : []);
  let picked = $state(-1);
  const pick = $derived(picked >= 0 && picked < nights.length ? picked : nights.length - 1);
  const night = $derived(nights[pick]);
  const lines = $derived(stripLines(nights));
  const told = $derived(night && d ? nightSays(night, d) : { said: "", out: [] });
  const full = (t: number) => new Date(t).toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" });

  // What waits: no target, a target that fails, apps not backed up, places behind (E-570).
  const target = $derived(d?.target);
  const failing = $derived(target?.recheck?.state === "failed" && target.recheck.target === target.where);
  const gaps = $derived((d?.gaps ?? []).filter((g) => (g.state === "failed" || g.state === "none") && !g.running));
  const late = $derived(lateOf(target));

  let did = $state<Record<string, string>>({});
  let tried = $state<Record<string, { error: unknown; again: () => void }>>({});
  let doing = $state("");
  async function act(key: string, run: () => Promise<string>) {
    doing = key;
    delete tried[key];
    try {
      did[key] = await run();
      await load();
    } catch (e) {
      tried[key] = { error: e, again: () => act(key, run) };
    } finally {
      doing = "";
    }
  }
  const backUp = async (apps: string[]) => {
    must(await api.POST("/v0/backups", { body: { apps } }));
    await load();
  };

  // What comes back, shared with the picture: an app pressed there starts it.
  let kind = $state<"" | "file" | "app" | "all">("");
  let chosen = $state("");
  // The app the address names is open over the page.
  const oneApp = $derived(d?.apps.find((a) => a.name === open));
  function bring(app: string, what: "file" | "app") {
    onnavigate("/backups");
    kind = what;
    chosen = app;
    document.getElementById("back")?.scrollIntoView({ block: "start", behavior: "smooth" });
  }

  // The restore tests (E-275), and when the next one is due.
  const tested = $derived(d ? tests(d.apps) : []);
  const held = $derived((d?.apps ?? []).filter((a) => backedUp(a) && a.restoreTestHeld));
  const flops = $derived(tested.filter((t) => !t.passed));
  const next = $derived(d ? planned({ apps: d.apps, changes: [], nodes: [] }).find((p) => p.kind === "test")?.at : undefined);
  const proof = $derived(tested.find((t) => t.passed));
  // What an app or an outside server answered never goes into a question: the agent reads it itself.
  const flopAsk = (a: App) => `The last restore test of the app ${a.name} failed. Look up why, and say what we do.`;

  // The copies there are, for each day of the retention.
  const stock = $derived.by(() => {
    const n = Math.min(60, d?.settings?.retentionDays ?? 30);
    const today = new Date().setHours(0, 0, 0, 0);
    const days = Array.from({ length: n }, () => ({ n: 0, kept: false }));
    for (const b of d?.backups ?? []) {
      if (b.phase !== "Completed") continue;
      const x = days[n - 1 - Math.round((today - new Date(b.completedAt ?? b.createdAt).setHours(0, 0, 0, 0)) / 864e5)];
      if (x) (x.n++, (x.kept ||= !!b.keep));
    }
    return days;
  });
  const pinned = $derived((d?.backups ?? []).filter((b) => b.keep).length);

  // The company's data to take along (E-507).
  const exp = $derived(d?.exports);
  const live = (p?: string) => p === "Pending" || p === "Running";
  const writing = $derived(exp?.exports.find((x) => live(x.phase)));
  const ready = $derived(exp?.exports.find((x) => x.phase === "Completed"));
  const download = (folder: string) => act(`dl:${folder}`, async () => (await saveExport(folder), SAVING));
  const startExport = () =>
    act("export", async () => {
      must(await api.POST("/v0/exports"));
      return "The export is being written.";
    });
  type Every = "" | "month" | "quarter";
  const setEvery = (every: Every) =>
    act("every", async () => {
      must(await api.PUT("/v0/exports/schedule", { body: { every } }));
      return every ? `An export now starts by itself every ${every}.` : "Exports start only when you ask.";
    });

  let sheet = $state<"" | "all" | "end" | "move" | "out" | "place" | "target">("");
  let outFor = $state<"move" | "leave">("move");
  let endStays = $state<"data" | "backups">("data");
  // A place for a copy (E-565): its name, or "" to add one.
  let placeOpen = $state("");
  const openPlace = (name: string) => ((placeOpen = name), (sheet = "place"));
  const cop = $derived(copiesLine(d?.target));
  // A place's check that waits or failed, shown under the picture until the next.
  const placeCheck = $derived(target?.placeCheck?.state !== "passed" ? target?.placeCheck : undefined);

  const spots = $derived.by((): Spot[] => {
    if (!d || !target?.configured) return [];
    const last = lastBackup(d.backups);
    const running_ = d.backups.some(running);
    return [
      { key: "target", icon: "cloud", title: kindTitle(target), note: "the first copy, encrypted", tag: failing ? "no answer" : running_ ? "copying" : last?.ok ? stamp(last.at) : "ready", state: failing ? "failed" : running_ ? "copying" : "ok", onpick: () => (sheet = "target") },
      ...(target.places ?? []).map((p): Spot => {
        const t = placeTag(p);
        const c = p.copy;
        return { key: p.name, icon: p.local ? "lan" : "cloud", title: placeTitle(p), note: p.local ? "one more, in your own network" : "one more, in another place", tag: t.bad ? "copy failed" : c?.state === "copying" ? "copying" : t.behind ? "behind" : stamp(c?.copied ?? c?.ended ?? p.added), state: t.bad ? "failed" : c?.state === "copying" ? "copying" : t.behind ? "behind" : "ok", onpick: () => openPlace(p.name) };
      }),
    ];
  });

  const offers = $derived.by((): (Offer | null | undefined | false)[] => {
    if (!d || !admin || !target) return [];
    const p = late[0], gap = sheetGap(target.sheet);
    return [
      !target.configured && { key: "target", say: "Nothing leaves the cell yet.", why: "Until then a lost machine takes the data with it.", yes: "Choose a place", open: () => (sheet = "target") },
      failing && { key: `target/${target.recheck?.at.slice(0, 10)}`, say: `No backup gets to ${kindTitle(target)}.`, why: `${causeOf(target, target.recheck?.message)} New backups wait until then.`, yes: "Open the target", open: () => (sheet = "target") },
      !!p && { key: `late/${p.name}/${p.late}`, say: `The copy to ${placeTitle(p)} is behind since ${when(p.late ?? p.added)}.`, why: `${p.copy?.state === "failed" && p.copy.message ? `${sentenceOf(plainOf(p.copy.message))} ` : ""}${oneFewer}`, yes: "Fix it with me", open: () => ask.open(`The copy of our backups to ${placeTitle(p)} is behind since ${when(p.late ?? p.added)}. Look up why, and fix it with me.`, "Backups", true) },
      !failing && !!gap && { key: `sheet/${target.sheet?.at ?? ""}`, ...gap, run: async () => (await takeSheet(), { said: KEEP }) },
    ];
  });

  const lastHere = $derived.by(() => {
    if (!d) return "";
    const r = (d.changes ?? []).filter((c) => c.action === "restore").sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0];
    const b = lastBackup(d.backups);
    if (r && (!b || r.createdAt > b.at)) return `${r.path ? `A file of ${title(r.app)}` : title(r.app)} was brought back from a backup, ${ago(r.createdAt)}.`;
    return !b ? "Nothing backed up yet." : b.ok ? `Backed up, ${ago(b.at)}.` : `A backup failed, ${ago(b.at)}.`;
  });
</script>

{#snippet appLead(a: App)}<AppIcon title={a.title || a.name} mark={logo(a)} size={32} />{/snippet}
{#snippet failure(key: string)}{#if tried[key]}<div class="tf"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}{/snippet}
{#snippet done(key: string)}{#if did[key]}<Notice>{did[key]}</Notice>{/if}{/snippet}

{#if failed && !d}
  <Unread what="your backups" error={failed} onretry={() => load()} />
{:else if !d || !h}
  <Waiting title="Looking at your backups" />
{:else}
  <Head title={h.title} sub={h.sub} dot={h.dot} acting={h.acting} about="Backups">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.map((k) => PART[k] ?? k).join(", ")}). <button class="lk" onclick={() => load()}>Try again</button></p>{/if}
  </Head>
  {#if failed}<Unread what="your backups" error={failed} stale onretry={() => load()} />{/if}

  <div class="dgrid top">
    <Offers {offers} about="Backups" />

    <section class="dsec wide"><Fence>
      <div class="ch"><span class="ct"><Icon name="server" /><h2>Copies</h2></span><button class="lk" onclick={() => (sheet = "all")}>Every backup and setting ›</button></div>
      <div class="ds-b"><b>{cop.statement}</b>{#if cop.caption}<span>{cop.caption}</span>{/if}</div>
      <CopiesPicture
        apps={d.apps.filter(backedUp).map((a) => ({ name: a.name, title: a.title || a.name, mark: logo(a), need: gaps.some((g) => g.app === a.name), twice: a.data?.secondCopy === "On" })).sort((x, y) => Number(y.need) - Number(x.need))}
        places={spots}
        onadd={admin ? () => (target?.configured ? openPlace("") : (sheet = "target")) : undefined}
        onapp={(n) => onnavigate(itemPath("/backups", n))}
      />
      {#if placeCheck?.state === "checking"}<p class="small pchk" role="status">Checking {placeCheck.target} before it holds a copy …</p>
      {:else if placeCheck}<div class="pchk"><Failure error={checkFailed(placeCheck.target, admin ? placeCheck.message : undefined)} doing="adding a place for the backups" /></div>{/if}

      {#if nights.length}
        <div class="nh"><b>{lines.title}</b></div>
        <BackupNights {nights} bind:pick={() => pick, (v) => (picked = v)} />
        {#if night}<div class="nsi"><b>{full(night.at)}{new Date(night.at).toDateString() === new Date().toDateString() ? ", today" : ""}</b><span>{told.said}</span>{#if told.out.length}<span class="out" role="img" aria-label="Not backed up that night: {told.out.map((a) => a.title || a.name).join(', ')}">{#each told.out.slice(0, 6) as a (a.name)}<span title="{a.title || a.name}: not backed up that night"><AppIcon title={a.title || a.name} mark={logo(a)} size={20} /></span>{/each}</span>{/if}</div>{/if}
      {:else}<p class="small pchk">{target && !target.configured ? "Each night shows here once the backups have a place." : d.backups.some(running) ? "The first backup is being made right now." : "The first backup comes as soon as an app runs."}</p>{/if}
    </Fence></section>

    <AskBand title="Lost something?" placeholder="What should come back?" about="Backups" suggest={["Someone deleted something yesterday", "An app shows old data since today", "What happens if the cell is lost?"]} />

    {#if admin && !d.backups.length}
      <Section icon="undo" title="Bring something back" statement="From the first backup on" caption="A file, an app or everything: you say what is missing, I bring it back." wide />
    {:else if admin}
      <BringBack apps={d.apps} backups={d.backups} changes={d.changes} day={picked < 0 ? undefined : night?.at} configured={!!target?.configured} sheet={target?.sheet} bind:kind bind:chosen onload={() => load()} onmove={() => (sheet = "move")} />
    {:else}
      <Section icon="undo" title="Bring something back" statement="An admin does it for you" wide />
    {/if}

    <Section icon="sec" title="Restore test" statement={!tested.length ? next ? `The first try is ${onDay(next)}` : "Every backup gets a trial run" : flops.length ? `${flops.length === 1 ? (flops[0]!.app.title || flops[0]!.app.name) : plural(flops.length, "app")} did not come back` : "Bringing back works"} caption={tested.length ? "" : "Once a week I bring a copy of each app back in secret and see whether it starts."} need={flops.length > 0}>
      {#if tested.length}<RestoreTests tests={tested.map((t) => ({ title: t.app.title || t.app.name, at: t.at, passed: t.passed, mark: logo(t.app) }))} {next} />{/if}
      {#each flops.slice(0, 3) as t (t.app.name)}
        <Row title={t.app.title || t.app.name} note={plainOf(t.message) || "The copy did not come up."}>
          {#snippet lead()}{@render appLead(t.app)}{/snippet}
          {#snippet trail()}{#if ask.can}<button class="b" onclick={() => ask.open(flopAsk(t.app), `the app ${t.app.name}`)}>Ask</button>{:else}<time>{ago(t.at)}</time>{/if}{/snippet}
        </Row>
      {/each}
      {#each held.slice(0, 2) as a (a.name)}
        <Row title={a.title || a.name} note={`Not tested: ${plainOf(a.restoreTestHeld!.message)}. I try again in a day.`}>
          {#snippet lead()}{@render appLead(a)}{/snippet}
          {#snippet trail()}<time>{ago(a.restoreTestHeld!.at)}</time>{/snippet}
        </Row>
      {/each}
    </Section>

    <Section icon="backup" title="How long they stay" statement={d.settings ? `Back up to ${plural(d.settings.retentionDays, "day")}` : "Every night one more"} caption={d.settings ? "" : "I could not read how long they stay just now."}>
      {#snippet link()}<button class="lk" onclick={() => (sheet = "all")}>{admin ? "Change" : "See all"} ›</button>{/snippet}
      <MoonMonth days={stock} label="{stock.filter((x) => x.n).length} of the last {stock.length} days have copies{pinned ? `, ${pinned} kept for good` : ''}" />
      {#if pinned}<div class="ends"><button class="lk" onclick={() => (sheet = "all")}><Icon name="lock" size={11} />{pinned} kept for good</button></div>{/if}
      <Tech
        cells={[
          ["Backups go to", target?.configured ? `${kindTitle(target)}: ${target.where ?? ""}` : "nowhere yet"],
          ["Kept", d.settings ? `${d.settings.retentionDays} days; each app's newest ${d.settings.keepCopies} longer` : "unknown"],
          ["Last check of the target", target?.recheck ? `${target.recheck.state}, ${ago(target.recheck.at)}` : "none yet"],
          ["Backed up", `${plural(d.apps.filter((a) => backedUp(a) && a.lastBackup).length, "app")}; personal apps and copies keep none`],
        ]}
      />
    </Section>

    {#if exp}
      <Section icon="out" title="Take it along" statement={writing ? "I am writing an export" : ready ? `Everything you have, ${big(ready.bytes)}, ready to take` : "You can leave at any time"} wide>
        {#snippet link()}<button class="lk" onclick={() => (sheet = "move")}>Details ›</button>{/snippet}
        <Along
          apps={d.apps.filter(backedUp).map((a) => ({ title: a.title || a.name, mark: logo(a) }))}
          done={writing ? writing.apps.filter((a) => a.phase === "Completed").length / Math.max(1, writing.apps.length) : undefined}
          says={writing ? `${writing.apps.filter((a) => a.phase === "Completed").length} of ${plural(writing.apps.length, "app")}` : "In open formats"}
          note={ready ? `from ${dayIn(ready.completed ?? ready.started ?? "")}${ready.left.length ? `; ${plural(ready.left.length, "thing")} cannot move` : ""}` : ""}
          ready={!!ready}
        />
        {#if exp.exports[0]?.phase === "Failed"}<div class="pchk"><Failure error={quoted("The last export is not complete.", exp.exports[0].message)} doing="the export" onretry={startExport} /></div>{/if}
        <div class="pline0 end">
          <span class="cap2">Starts by itself</span>
          <Seg bind:value={() => (exp.every ?? "") as Every, setEvery} options={[["", "By hand"], ["month", "Monthly"], ["quarter", "Quarterly"]]} label="How often an export starts" />
          {#if ready}<button class="b" disabled={doing === `dl:${ready.folder}`} onclick={() => download(ready.folder)}>{doing === `dl:${ready.folder}` ? "One moment …" : "Download"}</button>{/if}
          {#if !writing}<button class="b p" disabled={doing === "export"} onclick={startExport}>Export now</button>{/if}
        </div>
        <div class="pline0 end go"><span class="cap2">The whole cell</span><button class="b" onclick={() => ((outFor = "move"), (sheet = "out"))}>Move to a new server</button><button class="b" onclick={() => ((outFor = "leave"), (sheet = "out"))}>Leave for good</button>{#if admin}<button class="b" onclick={() => ((endStays = "data"), (sheet = "end"))}>Stop or delete it</button>{/if}</div>
        {#if ready}{@render failure(`dl:${ready.folder}`)}{@render done(`dl:${ready.folder}`)}{/if}{@render failure("export")}{@render failure("every")}{@render done("export")}
      </Section>
    {/if}

    <Last text={lastHere} label="backups" did={(d.changes ?? []).filter((c) => areas(c).includes("backup"))} />
  </div>
{/if}

{#if oneApp && d}
  {@const g = d.gaps?.find((x) => x.app === oneApp.name)}
  {@const own = d.backups.filter((b) => b.app === oneApp.name)}
  {@const newest = own.find(restorable)}
  {@const rt = oneApp.restoreTest}
  <Sheet title={oneApp.title || oneApp.name} icon="backup" page={`/apps/${encodeURIComponent(oneApp.name)}`} onclose={() => onnavigate("/backups")}>
    {#snippet lead()}{@render appLead(oneApp)}{/snippet}
    {#if own.some(running)}<p class="says">It is being backed up right now.</p>
    {:else if g && g.state !== "incomplete" && g.state !== "new"}<div class="pchk"><Failure error={quoted(gapLine(g), g.message)} doing={`the backup of ${oneApp.title || oneApp.name}`} /></div>
    {:else}<p class="says">{newest ? `Last backed up ${when(newest.completedAt ?? newest.createdAt)}, ${plural(own.filter(restorable).length, "backup")} to go back to.` : g?.state === "new" ? "" : "There is no backup of it yet."}{g ? ` ${gapLine(g)}` : ""}</p>{/if}
    {#if rt}<Row icon={rt.passed ? "check" : "warn"} title={rt.passed ? "A copy of it came up" : "Its copy did not come up"} note={`I tried it ${ago(rt.at)}${rt.passed ? "" : `: ${plainOf(rt.message)}`}`} />{/if}
    {#if admin}
      <div class="pact wrap">
        {#if newest}<button class="b p" onclick={() => bring(oneApp.name, "app")}>Bring it back</button>{#if newest.holds?.includes("files")}<button class="b" onclick={() => bring(oneApp.name, "file")}>Bring a file back</button>{/if}{/if}
        {#if target?.configured && !own.some(running)}<button class="b" class:p={!newest} disabled={doing === `now:${oneApp.name}`} onclick={() => act(`now:${oneApp.name}`, async () => (await backUp([oneApp.name]), ""))}>Back up now</button>{/if}
      </div>
      {@render failure(`now:${oneApp.name}`)}
    {/if}
  </Sheet>
{/if}

{#if sheet === "all" && d}
  {@const all = d}
  <Sheet title="Every backup and setting" icon="backup" page="/guide/backups" wide onclose={() => (sheet = "")}>
    <Part of={ALL} height={220}>{#snippet children(P)}<P apps={all.apps} backups={all.backups} gaps={all.gaps} settings={all.settings} configured={!!target?.configured} {admin} onchanged={() => load()} />{/snippet}</Part>
  </Sheet>
{:else if sheet === "out"}
  <Sheet title="Move the cell, or leave" icon="out" page="/guide/move-or-leave" about="moving the whole cell to a new server, or leaving for good" wide onclose={() => ((sheet = ""), load())}><Part of={OUT} height={220}>{#snippet children(P)}<P apps={d?.apps} bind:what={outFor} ontarget={() => (sheet = "target")} onend={() => ((endStays = "backups"), (sheet = "end"))} />{/snippet}</Part></Sheet>
{:else if sheet === "end"}
  <Sheet title="Stop or delete the cell" icon="out" page="/guide/end-the-cell" about="stopping the whole cell or deleting it, and what stays" wide onclose={() => ((sheet = ""), load())}><Part of={END} height={220}>{#snippet children(P)}<P apps={d?.apps} stays={endStays} sheet={target?.sheet} onmove={() => ((outFor = "move"), (sheet = "out"))} />{/snippet}</Part></Sheet>
{:else if sheet === "move"}
  <Sheet title="Take it along, or bring a cell here" icon="out" page="/guide/move-out" wide onclose={() => ((sheet = ""), load())}><Part of={MOVE} height={220}>{#snippet children(P)}<P apps={d?.apps} />{/snippet}</Part></Sheet>
{:else if sheet === "target" && target}
  <Sheet title={target.configured ? kindTitle(target) : "Where the backups go"} icon="cloud" page="/guide/backups" onclose={() => (sheet = "")}>
    <Part of={TARGET} height={220}>{#snippet children(P)}<P {target} {admin} onchanged={() => load()} />{/snippet}</Part>
  </Sheet>
{:else if sheet === "place" && target}
  {@const p = (target.places ?? []).find((x) => x.name === placeOpen)}
  <Sheet title={p ? placeTitle(p) : "Add a place for a copy"} icon={p?.local ? "lan" : "cloud"} page="/guide/backups" onclose={() => (sheet = "")}>
    <Part of={PLACE} height={220}>{#snippet children(P)}<P place={p} {target} {admin} onchanged={() => load()} onclose={() => (sheet = "")} />{/snippet}</Part>
  </Sheet>
{/if}

<style>
  /* On a phone the label stands over its two ways. */
  @container sec (max-width: 420px) {
    .go .cap2 {
      flex-basis: 100%;
    }
  }
  .top {
    margin-top: var(--s8);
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
  .pchk {
    margin-top: var(--s4) !important;
  }
  .nh {
    margin-top: var(--s6);
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
  }
  .nh b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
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
  .out {
    display: inline-flex;
    gap: 4px;
    opacity: 0.45;
    align-self: center;
  }
  .ends .lk {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font-size: inherit;
    color: var(--t2);
  }
  .ends {
    margin: 0 0 var(--s3);
    font-size: var(--t-micro);
  }
  .says {
    margin: 0 0 var(--s3);
    line-height: 1.45;
    color: var(--t2);
  }
  .pact.wrap {
    flex-wrap: wrap;
  }
  .tf {
    padding: 8px 0;
  }
</style>
