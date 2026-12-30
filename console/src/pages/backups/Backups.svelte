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
  import { logoKeys, mark } from "../../lib/logos";
  import { upToDate } from "../../lib/visit.svelte";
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
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import More from "../../ds/page/More.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import { phone } from "../../ds/phone.svelte";
    import BackupMonth from "../../ds/viz/BackupMonth.svelte";
  import RestoreTests from "../../ds/viz/RestoreTests.svelte";
  import type { PageProps } from "../page";
  import Along from "./Along.svelte";
  import { backedUp, causeOf, checkFailed, copiesLine, gapLine, head, lateOf, nightSays, nightsOf, oneFewer, placeTag, placeTitle, restorable, running, stamp, stripLines, tests, when } from "./backups";
  import BringBack from "./BringBack.svelte";
  import Nights from "./Nights.svelte";
  import Places, { type Spot } from "./Places.svelte";
  import { parts } from "../../lib/api/parts";
  import Notice from "../../lib/ui/Notice.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  type S = components["schemas"];
  type App = S["App"];
  type Backup = S["Backup"];
  type Data = { apps: App[]; backups: Backup[]; target?: S["BackupTarget"]; settings?: S["BackupSettings"]; gaps?: S["BackupGap"][]; changes?: Change[]; exports?: S["Exports"]; moved?: S["MoveIn"] };

  let { admin, open, onnavigate }: PageProps = $props();

  let d = $state<Data | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);
  // What did not load, as the line at the end says it.
  const PART: Record<string, string> = { target: "where they go", settings: "your settings", gaps: "the gaps", changes: "what changed", exports: "your exports", moved: "what came from the old server" };

  async function load(from = api) {
    try {
      // All reads start at once; the statement needs the gaps and the target too.
      const asked = parts({
        target: from.GET("/v0/backup-target").then(must),
        settings: from.GET("/v0/backup-settings").then(must),
        gaps: from.GET("/v0/backup-gaps").then(must),
        changes: from.GET("/v0/changes").then(must),
        exports: admin ? from.GET("/v0/exports").then(must) : undefined,
        moved: admin ? from.GET("/v0/move-in").then(must) : undefined,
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

  // What comes back from the server before this one (E-1862), and for a week that it did.
  const arriving = $derived.by(() => {
    const run = d?.moved?.run;
    if (run?.folder !== "backups" || (run.ended && Date.now() - Date.parse(run.ended) > 7 * 864e5)) return undefined;
    const apps = (d?.moved?.apps ?? []).filter((a) => a.what === "bring"), here = apps.filter((a) => a.phase === "Succeeded").length, stuck = apps.filter((a) => a.phase === "Failed").length;
    return { all: apps.length, here, stuck, left: apps.length - here - stuck || (run.ended ? 0 : 1), skipped: (d?.moved?.apps ?? []).some((a) => a.what === "skip") };
  });
  // Quick while a backup, a restore or an export runs; every event reloads.
  const busy = $derived(
    !!d &&
      (d.backups.some(running) ||
        !!d.changes?.some((c) => c.action === "restore" && c.phase === "Running") ||
        !!d.exports?.exports.some((x) => x.phase === "Pending" || x.phase === "Running") ||
        d.target?.placeCheck?.state === "checking" ||
        !!arriving?.left),
  );
  upToDate(load, { every: () => (busy ? 5000 : 20000), on: true });
  soon(() => d, ALL, OUT, END, MOVE, TARGET, PLACE);

  const title = (app: string) => d?.apps.find((a) => a.name === app)?.title || app;
  const logo = (a: App) => mark(logoKeys(a));
  const h = $derived.by(() => {
    if (!d) return null;
    const x = head(d);
    return !admin && d.target && !d.target.configured ? { ...x, sub: "As soon as an admin chooses a place outside the cell, I back up everything every night." } : x;
  });
  $effect(() => dots.set("/backups", h?.dot === "wait" ? "wait" : h?.acting ? "warn" : undefined));

  // The nights, and the one picked: by default the newest.
  const nights = $derived(d ? nightsOf(d.backups, undefined, undefined, d.apps) : []);
  let picked = $state(-1);
  const pick = $derived(picked >= 0 && picked < nights.length ? picked : nights.length - 1);
  const night = $derived(nights[pick]);
  const lines = $derived(stripLines(nights));
  // Which apps the picked night's copy holds, as tiles.
  const tile = (a: App) => ({ name: a.name, title: a.title || a.name, mark: logo(a) });
  const inCopy = $derived(night && d ? d.apps.filter((a) => backedUp(a) && !told.out.includes(a) && night.backups.some((b) => b.app === a.name && b.phase === "Completed")).map(tile) : []);
  const told = $derived(night && d ? nightSays(night, d) : { said: "", out: [], soon: [] });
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
  let bringing = $state(false);
  function bring(app: string, what: "" | "file" | "app") {
    if (open) onnavigate("/backups");
    kind = what;
    chosen = app;
    bringing = true;
  }

  // The restore tests (E-275), and when the next one is due.
  const tested = $derived(d ? tests(d.apps) : []);
  const held = $derived((d?.apps ?? []).filter((a) => backedUp(a) && a.restoreTestHeld));
  const flops = $derived(tested.filter((t) => !t.passed));
  const next = $derived(d ? planned({ apps: d.apps, changes: [], nodes: [] }).find((p) => p.kind === "test")?.at : undefined);
  const proof = $derived(tested.find((t) => t.passed));
  // What an app or an outside server answered never goes into a question: the agent reads it itself.
  const flopAsk = (a: App) => `The last restore test of the app ${a.name} failed. Find out why and put it right.`;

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

  let sheet = $state<"" | "all" | "arrive" | "end" | "move" | "out" | "place" | "target">("");
  let outFor = $state<"move" | "leave">("move");
  let endStays = $state<"data" | "backups">("data");
  // A place for a copy (E-565): its name, or "" to add one.
  let placeOpen = $state("");
  const openPlace = (name: string) => ((placeOpen = name), (sheet = "place"));
  const cop = $derived(copiesLine(d?.target));
  // A place's check that waits or failed, shown under the picture until the next.
  const placeCheck = $derived(target?.placeCheck?.state !== "passed" ? target?.placeCheck : undefined);

  const twice = $derived((d?.apps ?? []).filter((a) => backedUp(a) && a.data?.secondCopy === "On"));
  const spots = $derived.by((): Spot[] => {
    if (!d || !target?.configured) return [];
    const last = lastBackup(d.backups);
    const running_ = d.backups.some(running);
    return [
      { key: "target", icon: "cloud", title: kindTitle(target), note: "the first copy, encrypted", tag: failing ? "no answer" : running_ ? "copying" : last?.ok ? stamp(last.at) : "ready", state: failing ? "failed" : running_ ? "copying" : "ok", onpick: () => (sheet = "target") },
      ...(target.places ?? []).map((p): Spot => {
        const t = placeTag(p);
        const c = p.copy;
        return { key: p.name, icon: p.local ? "lan" : "cloud", title: placeTitle(p), note: p.local ? "one more, in your own network" : "one more, in another place", tag: t.bad ? "copy failed" : c?.state === "copying" ? "copying" : t.behind ? "behind" : stamp(c?.copied ?? c?.ended ?? p.added), state: t.bad ? "failed" : c?.state === "copying" ? "copying" : t.behind ? "behind" : "ok", until: c?.current ? undefined : c?.holds ? Date.parse(c.holds) : 0, onpick: () => openPlace(p.name) };
      }),
    ];
  });

  const adds = $derived(admin ? () => (target?.configured ? openPlace("") : (sheet = "target")) : undefined);

  const offers = $derived.by((): (Offer | null | undefined | false)[] => {
    if (!d || !admin || !target) return [];
    const p = late[0], gap = sheetGap(target.sheet);
    return [
      !target.configured && { key: "target", say: "Nothing leaves the cell yet.", why: "Until then a lost machine takes the data with it.", yes: "Choose a place", open: () => (sheet = "target") },
      failing && { key: `target/${target.recheck?.at.slice(0, 10)}`, say: `No backup gets to ${kindTitle(target)}.`, why: `${causeOf(target, target.recheck?.message)} New backups wait until then.`, yes: "Open the target", open: () => (sheet = "target") },
      flops.length > 0 && ask.can && { key: `test/${flops[0]!.app.name}/${flops[0]!.at}`, say: `${title(flops[0]!.app.name)} did not come back in its restore test.`, why: "Its backup may be no use when you need it.", yes: "Repair it", open: () => ask.open(flopAsk(flops[0]!.app), `the app ${flops[0]!.app.name}`, true) },
      !!p && { key: `late/${p.name}/${p.late}`, say: `The copy to ${placeTitle(p)} is behind since ${when(p.late ?? p.added)}.`, why: `${p.copy?.state === "failed" && p.copy.message ? `${sentenceOf(plainOf(p.copy.message))} ` : ""}${oneFewer}`, yes: "Fix with agent", open: () => ask.open(`The copy of our backups to ${placeTitle(p)} is behind since ${when(p.late ?? p.added)}. Look up why, and fix it with me.`, "Backups", true) },
      !failing && !!gap && { key: `sheet/${target.sheet?.at ?? ""}`, ...gap, run: async () => (await takeSheet(), { said: KEEP }) },
    ];
  });

  const lastHere = $derived.by(() => {
    if (!d) return "";
    const r = (d.changes ?? []).filter((c) => c.action === "restore").sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0];
    const b = lastBackup(d.backups);
    if (r && (!b || r.createdAt > b.at)) return `${r.path ? `A file of ${title(r.app)}` : title(r.app)} was restored from a backup, ${ago(r.createdAt)}.`;
    return !b ? "Nothing backed up yet." : b.ok ? `Backed up, ${ago(b.at)}.` : `A backup failed, ${ago(b.at)}.`;
  });
</script>

{#snippet appLead(a: App)}<AppIcon title={a.title || a.name} mark={logo(a)} size={32} />{/snippet}
{#snippet failure(key: string)}{#if tried[key]}<div class="tf"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}{/snippet}
{#snippet done(key: string)}{#if did[key]}<Notice>{did[key]}</Notice>{/if}{/snippet}

{#snippet trials()}
  {#if d}
  <Section icon="sec" title="Restore test" statement={!tested.length ? next ? `The first try is ${onDay(next)}` : "Every backup gets a trial run" : flops.length ? `${flops.length === 1 ? (flops[0]!.app.title || flops[0]!.app.name) : plural(flops.length, "app")} did not come back` : "Restoring works"} caption={tested.length ? "" : "Once a week I restore a copy of each app and check that it starts."} need={flops.length > 0}>
    {#if tested.length}<RestoreTests tests={tested.map((t) => ({ title: t.app.title || t.app.name, at: t.at, passed: t.passed, mark: logo(t.app) }))} {next} />{/if}
    {#each flops.slice(0, 3) as t (t.app.name)}
      <Row title={t.app.title || t.app.name} note={plainOf(t.message) || "The copy did not come up."}>
        {#snippet lead()}{@render appLead(t.app)}{/snippet}
        {#snippet trail()}{#if ask.can}<button class="b" onclick={() => ask.open(flopAsk(t.app), `the app ${t.app.name}`)}>Ask</button>{:else}<time>{ago(t.at)}</time>{/if}{/snippet}
      </Row>
    {/each}
    {#each held.slice(0, 2) as a (a.name)}
      <Row title={a.title || a.name} note={`Not tested: ${sentenceOf(plainOf(a.restoreTestHeld!.message))} I try again in a day.`}>
        {#snippet lead()}{@render appLead(a)}{/snippet}
        {#snippet trail()}<time>{ago(a.restoreTestHeld!.at)}</time>{/snippet}
      </Row>
    {/each}
  </Section>
  {/if}
{/snippet}

{#snippet stay()}
  {#if d}
  <Section icon="backup" title="How long they stay" statement={d.settings ? `Back up to ${plural(d.settings.retentionDays, "day")}` : "Every night one more"} caption={d.settings ? "" : "I could not read how long they stay just now."}>
    {#snippet link()}<button class="lk" onclick={() => (sheet = "all")}>{admin ? "Change" : "See all"} ›</button>{/snippet}
    <BackupMonth days={stock} label="{stock.filter((x) => x.n).length} of the last {stock.length} days have copies{pinned ? `, ${pinned} kept for good` : ''}" />
    {#if pinned}<div class="ends"><button class="lk" onclick={() => (sheet = "all")}><Icon name="lock" size={11} />{pinned} kept for good</button></div>{/if}
    <Tech
      cells={[
        ["Backups go to", target?.configured ? `${kindTitle(target)}: ${target.where ?? ""}` : "nowhere yet"],
        ["Kept", d.settings ? `${d.settings.retentionDays} days; each app's newest ${d.settings.keepCopies} longer` : "unknown"],
        ["Last check of the target", target?.recheck ? `${target.recheck.state}, ${ago(target.recheck.at)}` : "none yet"],
        ["Backed up", `${plural(d.apps.filter((a) => backedUp(a) && a.lastBackup).length, "app")}; apps someone tries alone and copies keep none`],
      ]}
    />
  </Section>
  {/if}
{/snippet}

{#snippet along()}
  {#if d && exp}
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
    {#if ready}{@render failure(`dl:${ready.folder}`)}{@render done(`dl:${ready.folder}`)}{/if}{@render failure("export")}{@render failure("every")}{@render done("export")}
  </Section>
  {/if}
{/snippet}

{#snippet leave()}
  <Row icon="out" title="Leave for good" note="Everything you have, in open formats, before the server goes.">{#snippet trail()}<button class="b" onclick={() => ((outFor = "leave"), (sheet = "out"))}>Leave for good</button>{/snippet}</Row>
  <Row icon="stop" title="Stop or delete" note="Your data or your backups can stay.">{#snippet trail()}<button class="b" onclick={() => ((endStays = "data"), (sheet = "end"))}>Stop or delete it</button>{/snippet}</Row>
{/snippet}

{#if failed && !d}
  <Unread what="your backups" error={failed} onretry={() => load()} />
{:else if !d || !h}
  <Waiting title="Looking at your backups" />
{:else}
  <Head title={h.title} sub={h.sub} dot={h.dot} acting={h.acting} about="Backups">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.map((k) => PART[k] ?? k).join(", ")}). <button class="lk" onclick={() => load()}>Try again</button></p>{/if}
    {#if arriving}<Notice kind={arriving.left ? "wait" : arriving.stuck || arriving.skipped ? "care" : "done"}>{arriving.left ? `${arriving.here} of ${plural(arriving.all, "app")} are back from the old server.` : arriving.stuck ? `${plural(arriving.stuck, "app")} did not come back from the old server.` : arriving.skipped ? "Not every app came back from the old server." : "Everything from the old server is here."} <button class="lk" onclick={() => (sheet = "arrive")}>Details</button></Notice>{/if}
  </Head>
  {#if failed}<Unread what="your backups" error={failed} stale onretry={() => load()} />{/if}

  <Front>
    {#snippet side()}{#if d}
      <Offers {offers} about="Backups" />
      {#if tried.now || did.now}<div class="now">{@render failure("now")}{@render done("now")}</div>{/if}
    {/if}{/snippet}
    {#snippet asks()}{#if d}
      <AskBand
        title="Lost something?"
        placeholder="What should come back?"
        about="Backups"
        deeds={admin ? [
          d.backups.length > 0 && { icon: "files", label: "Restore a file", go: () => bring("", "file") },
          d.backups.length > 0 && { icon: "apps", label: "Restore an app", go: () => bring("", "app") },
          !!target?.configured && !d.backups.some(running) && { icon: "backup", label: "Back up now", go: () => act("now", async () => (await backUp(d!.apps.filter(backedUp).map((a) => a.name)), "Every app is being backed up.")) },
          !!target?.configured && { icon: "plus", label: "One more copy elsewhere", go: () => openPlace("") },
        ] : []}
        suggest={["An app shows old data since today", "What happens if the server is lost?"]}
      />
    {/if}{/snippet}
    <section class="dsec wide"><Fence>
      <div class="ch"><span class="ct"><Icon name="backup" /><h2>Copies</h2></span><button class="lk" onclick={() => (sheet = "all")}>Every backup and setting ›</button></div>
      {#if nights.length}
        <div class="ds-b"><b>{lines.title}</b></div>
        {#if night}
          <Nights {nights} bind:pick={() => pick, (v) => (picked = v)} title="{full(night.at)}{new Date(night.at).toDateString() === new Date().toDateString() ? ', today' : ''}" said={told.said} kept={inCopy} out={told.out.map(tile)} soon={told.soon.map(tile)} places={spots} onadd={adds} onapp={admin ? (a) => ((picked = pick), bring(a, "app")) : undefined}>
            {#snippet trail()}{#if admin && inCopy.length}<button class="b" onclick={() => ((picked = pick), bring("", "app"))}><Icon name="undo" size={14} />{phone.current ? "Restore" : "Restore from this night"}</button>{/if}{/snippet}
          </Nights>
        {/if}
      {:else}<div class="ds-b"><b>{cop.statement}</b><span>{target && !target.configured ? "Each night shows here once the backups have a place." : d.backups.some(running) ? "The first backup is being made right now." : "The first backup comes as soon as an app runs."}</span></div>{/if}
      {#if !night || phone.current}<Places places={spots} onadd={adds} />{/if}
      {#if placeCheck?.state === "checking"}<p class="small pchk" role="status">Checking {placeCheck.target} before it holds a copy …</p>
      {:else if placeCheck}<div class="pchk"><Failure error={checkFailed(placeCheck.target, admin ? placeCheck.message : undefined)} doing="adding a place for the backups" /></div>{/if}
      {#if twice.length}<p class="tw" title={twice.map((a) => a.title || a.name).join(", ")}><Icon name="copy" size={14} />{twice.length === 1 ? `${twice[0]!.title || twice[0]!.name} is also kept on a second machine, so it runs on when one fails.` : twice.length === d.apps.filter(backedUp).length ? "Everything is kept on two machines, so it runs on when one fails." : `${twice.length} of ${d.apps.filter(backedUp).length} apps are also kept on a second machine, so they run on when one fails.`}</p>{/if}
    </Fence></section>
  </Front>
  <div class="dgrid">

    <More
      title="More"
      wide
      lines={[
        admin && d.backups.length > 0 && { key: "back", icon: "undo", name: "Restore something", is: "a file, an app or everything", go: () => bring("", "") },
        { key: "tests", icon: "sec", name: "Restore test", is: flops.length ? `${flops.length === 1 ? flops[0]!.app.title || flops[0]!.app.name : plural(flops.length, "app")} did not come back` : proof ? `passed ${ago(proof.at)}` : next ? `the first ${onDay(next)}` : "none yet", tone: flops.length ? "warn" : undefined, body: trials },
        { key: "stay", icon: "clock", name: "How long they stay", is: d.settings ? plural(d.settings.retentionDays, "day") : "not known", body: stay },
        !!exp && { key: "along", icon: "out", name: "Export everything", is: writing ? "being written" : exp.exports[0]?.phase === "Failed" ? "the last one is not complete" : ready ? `${big(ready.bytes)}, ${ago(ready.completed ?? ready.started ?? "")}` : "none yet", tone: exp.exports[0]?.phase === "Failed" ? "warn" : undefined, body: along, wide: true },
        !!exp && { key: "move", icon: "server", name: "Move to a new server", is: "with everything on it", go: () => ((outFor = "move"), (sheet = "out")) },
        !!exp && { key: "end", icon: "stop", name: "Leave, stop or delete", is: "", body: leave },
      ]}
    />

    <Last text={lastHere} label="backups" changes={(d.changes ?? []).filter((c) => areas(c).includes("backup"))} {title} {admin} onundone={() => load()} />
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
        {#if newest}<button class="b p" onclick={() => bring(oneApp.name, "app")}>Restore</button>{#if newest.holds?.includes("files")}<button class="b" onclick={() => bring(oneApp.name, "file")}>Restore a file</button>{/if}{/if}
        {#if target?.configured && !own.some(running)}<button class="b" class:p={!newest} disabled={doing === `now:${oneApp.name}`} onclick={() => act(`now:${oneApp.name}`, async () => (await backUp([oneApp.name]), ""))}>Back up now</button>{/if}
      </div>
      {@render failure(`now:${oneApp.name}`)}
    {/if}
  </Sheet>
{/if}

{#if bringing && d}
  <Sheet title="Restore something" icon="undo" page="/guide/restore" wide onclose={() => ((bringing = false), (kind = ""), (chosen = ""))}>
    <div class="bare"><BringBack apps={d.apps} backups={d.backups} changes={d.changes} day={picked < 0 ? undefined : night?.at} configured={!!target?.configured} sheet={target?.sheet} bind:kind bind:chosen onload={() => load()} onmove={() => (sheet = "move")} /></div>
  </Sheet>
{/if}

{#if sheet === "all" && d}
  {@const all = d}
  <Sheet title="Every backup and setting" icon="backup" page="/guide/backups" wide onclose={() => (sheet = "")}>
    <Part of={ALL} height={220}>{#snippet children(P)}<P apps={all.apps} backups={all.backups} gaps={all.gaps} settings={all.settings} configured={!!target?.configured} {admin} onchanged={() => load()} />{/snippet}</Part>
  </Sheet>
{:else if sheet === "out"}
  <Sheet title={outFor === "leave" ? "Leave for good" : "Move to a new server"} icon="out" page="/guide/move-or-leave" about={outFor === "leave" ? "leaving the platform for good" : "moving the whole cell to a new server"} wide onclose={() => ((sheet = ""), load())}><Part of={OUT} height={220}>{#snippet children(P)}<P apps={d?.apps} what={outFor} ontarget={() => (sheet = "target")} onend={() => ((endStays = "backups"), (sheet = "end"))} />{/snippet}</Part></Sheet>
{:else if sheet === "end"}
  <Sheet title="Stop or delete the cell" icon="out" page="/guide/end-the-cell" about="stopping the whole cell or deleting it, and what stays" wide onclose={() => ((sheet = ""), load())}><Part of={END} height={220}>{#snippet children(P)}<P apps={d?.apps} stays={endStays} onmove={() => ((outFor = "move"), (sheet = "out"))} />{/snippet}</Part></Sheet>
{:else if sheet === "arrive"}
  <Sheet title="From the old server" icon="server" page="/guide/move-or-leave" wide onclose={() => ((sheet = ""), load())}><Part of={MOVE} height={220}>{#snippet children(P)}<P bring apps={d?.apps} />{/snippet}</Part></Sheet>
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
  .tw {
    display: flex;
    gap: 8px;
    margin: var(--s4) 0 0;
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
  }
  .tw :global(svg) {
    flex: none;
    margin-top: 1px;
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
  .now {
    grid-column: 1 / -1;
  }
  .tf {
    padding: 8px 0;
  }
</style>
