<script lang="ts">
  // Backups (E-552, E-577): the answer to "is everything safe?", a picture
  // of where everything lies and the last nights, bringing something back
  // in three steps, the proof that it works, how long copies stay, and the
  // company's data to take along. Every role reads; restoring, places and
  // exports are the admins'.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { kindTitle } from "../../lib/backup";
  import { bytes as big, type Change } from "../../lib/change";
  import { lastBackup } from "../../lib/home";
  import { follow } from "../../lib/live";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { planned } from "../../lib/planned";
  import { word } from "../../lib/soul";
  import { plural } from "../../lib/text";
  import { ago, day } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { areas } from "../../lib/weeklog";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Ok from "../../ds/page/Ok.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import BackupNights from "../../ds/viz/BackupNights.svelte";
  import RestoreTests from "../../ds/viz/RestoreTests.svelte";
  import Stations from "../../ds/viz/Stations.svelte";
  import type { PageProps } from "../page";
  import AllSheet from "./AllSheet.svelte";
  import { backedUp, checkFailed, copiesLine, gapLine, head, lateLine, lateOf, nightLine, nightsOf, onDay, placeTag, placeTitle, plainOf, quoted, restorable, running, sentenceOf, stamp, stripLines, tests, when } from "./backups";
  import BringBack from "./BringBack.svelte";
  import CopiesPicture, { type Spot } from "./CopiesPicture.svelte";
  import MoveSheet from "./MoveSheet.svelte";
  import PlaceSheet from "./PlaceSheet.svelte";
  import TargetSheet from "./TargetSheet.svelte";
  import { parts } from "./shared";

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

  // The nights, and the one picked: by default the newest.
  const nights = $derived(d ? nightsOf(d.backups) : []);
  let picked = $state(-1);
  const pick = $derived(picked >= 0 && picked < nights.length ? picked : nights.length - 1);
  const night = $derived(nights[pick]);
  const lines = $derived(stripLines(nights));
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
  let one = $state("");
  const oneApp = $derived(d?.apps.find((a) => a.name === one));
  function bring(app: string, what: "file" | "app") {
    one = "";
    kind = what;
    chosen = app;
    document.getElementById("back")?.scrollIntoView({ block: "start", behavior: "smooth" });
  }

  // The restore tests (E-275), and when the next one is due.
  const tested = $derived(d ? tests(d.apps) : []);
  const held = $derived((d?.apps ?? []).filter((a) => backedUp(a) && a.restoreTestHeld));
  const flops = $derived(tested.filter((t) => !t.passed));
  const next = $derived(d ? planned({ apps: d.apps, catalog: [], changes: [], nodes: [] }).find((p) => p.kind === "test")?.at : undefined);
  const proof = $derived(tested.find((t) => t.passed));
  // What an app or an outside server answered never goes into a question: the agent reads it itself.
  const flopAsk = (a: App) => `The last restore test of ${a.title || a.name} failed. Look up why, and say what we do.`;

  // The copies there are, a bar per day of the retention.
  const stock = $derived.by(() => {
    const n = Math.min(60, d?.settings?.retentionDays ?? 30);
    const today = new Date().setHours(0, 0, 0, 0);
    const bars = Array.from({ length: n }, () => 0);
    for (const b of d?.backups ?? []) {
      if (b.phase !== "Completed") continue;
      const back = Math.round((today - new Date(b.completedAt ?? b.createdAt).setHours(0, 0, 0, 0)) / 864e5);
      if (back >= 0 && back < n) bars[n - 1 - back]!++;
    }
    return { bars, max: Math.max(1, ...bars), n };
  });
  const pinned = $derived((d?.backups ?? []).filter((b) => b.keep).length);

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
      return "The export is being written. It takes a while for large files; this page shows how far it got.";
    });
  type Every = "" | "month" | "quarter";
  const setEvery = (every: Every) =>
    act("every", async () => {
      must(await api.PUT("/v0/exports/schedule", { body: { every } }));
      return every ? `An export now starts by itself every ${every}.` : "Exports start only when you ask.";
    });

  let sheet = $state<"" | "all" | "move" | "place" | "target">("");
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
        return { key: p.name, icon: p.local ? "lan" : "cloud", title: placeTitle(p), note: p.local ? "one more, in your own network" : "one more, in another place", tag: t.bad ? "copy failed" : c?.state === "copying" ? "copying" : t.behind ? "behind" : stamp(c?.copied ?? c?.ended ?? p.added), state: t.bad ? "failed" : c?.state === "copying" ? "copying" : t.behind ? "behind" : "ok", local: !!p.local, onpick: () => openPlace(p.name) };
      }),
    ];
  });

  const offers = $derived.by((): (Offer | null | undefined | false)[] => {
    if (!d || !admin || !target) return [];
    const g = gaps[0], p = late[0], t = flops[0];
    const names = gaps.map((x) => title(x.app));
    return [
      !target.configured && { key: "target", say: "Nothing leaves the cell yet.", why: "Choose a place outside: a bucket, a Storage Box or a share in your office. Until then a lost machine takes the data with it.", yes: "Choose a place", open: () => (sheet = "target") },
      failing && { key: `target/${target.recheck?.at.slice(0, 10)}`, say: `${kindTitle(target)} does not answer.`, why: `${sentenceOf(plainOf(target.recheck?.message))} New backups wait until it does.`, yes: "Open the target", open: () => (sheet = "target") },
      !!g && target.configured && !failing && {
        key: `gap/${gaps.map((x) => x.app + (x.failedAt ?? "")).join()}`,
        say: gaps.length === 1 ? `${title(g.app)} was not backed up.` : `${word(gaps.length).replace(/^./, (x) => x.toUpperCase())} apps were not backed up.`,
        why: gaps.length === 1 ? `${gapLine(g)}${g.message ? ` ${plainOf(g.message).split(/(?<=[.!?]) /)[0]}` : ""}` : `${names.slice(0, 4).join(", ")}${names.length > 4 ? " and more" : ""}: I can try all of them again now.`,
        yes: "Try again",
        run: async () => {
          await backUp(gaps.map((x) => x.app));
          return { said: `${gaps.length === 1 ? title(g.app) : "They"} ${gaps.length === 1 ? "is" : "are"} being backed up again.` };
        },
      },
      !!p && { key: `late/${p.name}/${p.late}`, say: `The copy to ${placeTitle(p)} is behind since ${when(p.late ?? p.added)}.`, why: `${p.copy?.state === "failed" && p.copy.message ? `${sentenceOf(plainOf(p.copy.message))} ` : ""}${lateLine(p).split(/(?<=\.) /).at(-1)}`, yes: "Fix it with me", open: () => ask.open(`The copy of our backups to ${placeTitle(p)} is behind since ${when(p.late ?? p.added)}. Look up why, and fix it with me.`, "Backups", true) },
      !!t && { key: `flop/${t.app.name}/${t.at}`, say: `${t.app.title || t.app.name} did not come up from its backup.`, why: `I tried it ${ago(t.at)}: ${plainOf(t.message) || "the copy did not start"}.`, yes: "Find out why", open: () => ask.open(flopAsk(t.app), t.app.title || t.app.name, true) },
      target.configured && !failing && !(target.places ?? []).length && { key: "second", say: "All copies lie in one place.", why: "If that provider fails or locks you out, every copy is gone with it. A second place closes that gap: another provider, or a machine in your office.", yes: "Add a place", open: () => openPlace("") },
    ];
  });

  const lastHere = $derived.by(() => {
    if (!d) return "";
    const r = (d.changes ?? []).filter((c) => c.action === "restore").sort((x, y) => y.createdAt.localeCompare(x.createdAt))[0];
    const b = lastBackup(d.backups);
    if (r && (!b || r.createdAt > b.at)) return `${r.path ? `A file of ${title(r.app)}` : title(r.app)} was brought back from a backup, ${ago(r.createdAt)}.`;
    return b ? `${b.ok ? "Backed up" : "A backup failed"}, ${ago(b.at)}.` : "Nothing backed up yet.";
  });
</script>

{#snippet appLead(a: App)}<AppIcon title={a.title || a.name} mark={logo(a)} size={32} />{/snippet}
{#snippet failure(key: string)}{#if tried[key]}<div class="tf"><Failure error={tried[key].error} onretry={tried[key].again} /></div>{/if}{/snippet}
{#snippet done(key: string)}{#if did[key]}<p class="did" role="status"><Ok text="Done" /><span>{did[key]}</span></p>{/if}{/snippet}

{#if failed}
  <div class="head"><Failure error={failed} doing="reading the backups" onretry={load} /></div>
{:else if !d || !h}
  <Head title="Looking at your backups …" />
{:else}
  <Head title={h.title} sub={h.sub} dot={h.dot} acting={h.acting} about="Backups">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={load}>Try again</button></p>{/if}
  </Head>

  <div class="dgrid top">
    <Offers {offers} about="Backups" />

    <section class="dsec wide">
      <div class="ch"><span class="ct"><Icon name="server" /><span>Copies</span></span><button class="lk" onclick={() => (sheet = "all")}>Every backup and setting ›</button></div>
      <div class="ds-b"><b>{cop.statement}</b><span>{cop.caption}</span></div>
      <CopiesPicture
        apps={d.apps.filter(backedUp).map((a) => ({ name: a.name, title: a.title || a.name, mark: logo(a), need: gaps.some((g) => g.app === a.name) })).sort((x, y) => Number(y.need) - Number(x.need))}
        note={d.apps.some((a) => a.data?.secondCopy === "On") ? `the original; ${plural(d.apps.filter((a) => a.data?.secondCopy === "On").length, "app")} kept twice, on two machines` : "the original"}
        places={spots}
        onadd={admin ? () => (target?.configured ? openPlace("") : (sheet = "target")) : undefined}
        onapp={(n) => (one = n)}
      />
      {#if placeCheck?.state === "checking"}<p class="small pchk" role="status">Checking {placeCheck.target} before it holds a copy …</p>
      {:else if placeCheck}<div class="pchk"><Failure error={checkFailed(placeCheck.target, admin ? placeCheck.message : undefined)} doing="adding a place for the backups" />{#if admin && placeCheck.message}<p class="small why">{sentenceOf(plainOf(placeCheck.message))}</p>{/if}</div>{/if}

      {#if nights.length}
        <div class="nh"><b>{lines.title}</b><span class="nleg"><span><i></i>backed up</span><span><i class="re"></i>caught up</span><span><i class="ms"></i>none</span></span></div>
        <BackupNights {nights} bind:pick={() => pick, (v) => (picked = v)} />
        {#if night}<div class="nsi"><b>{full(night.at)}{new Date(night.at).toDateString() === new Date().toDateString() ? ", today" : ""}</b><span>{nightLine(night, d.apps)}</span></div>{/if}
      {:else}<p class="small pchk">The first backup runs tonight; then a night appears here each day.</p>{/if}
    </section>

    <AskBand title="Lost something?" sub="Say what is missing or broken. I find the backup from before and bring it back." placeholder="What should come back?" about="Backups" suggest={["Someone deleted something yesterday", "An app shows old data since today", "What happens if the cell is lost?"]} />

    {#if admin}
      <BringBack apps={d.apps} backups={d.backups} changes={d.changes} day={picked < 0 ? undefined : night?.at} configured={!!target?.configured} bind:kind bind:chosen onload={load} onmove={() => (sheet = "move")} />
    {:else}
      <Section icon="undo" title="Bring something back" statement="An admin does it for you" caption="A file, an app or everything, as it was on any of these nights. Tell one of your admins what is missing and since when." wide />
    {/if}

    <Section icon="sec" title="Restore test" statement={!tested.length ? "Not tried yet" : flops.length ? `${flops.length === 1 ? (flops[0]!.app.title || flops[0]!.app.name) : plural(flops.length, "app")} did not come back` : "Bringing back works"} caption={proof && !flops.length ? `I brought back a copy of ${proof.app.title || proof.app.name} ${onDay(proof.at)}, and it came up. I try every app once a week and remove the copy again.` : "Once a week I bring each app's newest backup back as a hidden copy, check that it starts, and remove it."} need={flops.length > 0}>
      {#if tested.length}<RestoreTests tests={tested.map((t) => ({ title: t.app.title || t.app.name, at: t.at, passed: t.passed, mark: logo(t.app) }))} {next} />{/if}
      {#each flops.slice(0, 3) as t (t.app.name)}
        <Row title={t.app.title || t.app.name} note={plainOf(t.message) || "The copy did not come up."}>
          {#snippet lead()}{@render appLead(t.app)}{/snippet}
          {#snippet trail()}{#if ask.can}<button class="b" onclick={() => ask.open(flopAsk(t.app), t.app.title || t.app.name)}>Ask</button>{:else}<time>{ago(t.at)}</time>{/if}{/snippet}
        </Row>
      {/each}
      {#each held.slice(0, 2) as a (a.name)}
        <Row title={a.title || a.name} note={`Not tested: ${a.restoreTestHeld!.message}. I try again in a day.`}>
          {#snippet lead()}{@render appLead(a)}{/snippet}
          {#snippet trail()}<time>{ago(a.restoreTestHeld!.at)}</time>{/snippet}
        </Row>
      {/each}
    </Section>

    <Section icon="backup" title="How long they stay" statement={d.settings ? `Back up to ${plural(d.settings.retentionDays, "day")}` : "Every night one more"} caption={d.settings ? `Older copies go by themselves, except each app's newest ${word(d.settings.keepCopies)}${pinned ? ` and the ${word(pinned)} you keep for good` : ""}.` : "I could not read how long they stay just now."}>
      {#snippet link()}<button class="lk" onclick={() => (sheet = "all")}>{admin ? "Change" : "See all"} ›</button>{/snippet}
      <div class="stock hue" role="img" aria-label="The copies of each day, over {stock.n} days">
        {#each stock.bars as v, i (i)}<i class:zero={!v} style:height="{v ? Math.max(8, (100 * v) / stock.max) : 3}%" style:--p={i / stock.n} title="{i === stock.n - 1 ? 'today' : plural(stock.n - 1 - i, 'day') + ' ago'}: {plural(v, 'copy', 'copies')}"></i>{/each}
      </div>
      <div class="ends"><span>{stock.n} days ago</span><span>today</span></div>
      <Tech
        cells={[
          ["Backups go to", target?.configured ? `${kindTitle(target)}: ${target.where ?? ""}` : "nowhere yet"],
          ["Kept", d.settings ? `${d.settings.retentionDays} days; each app's newest ${d.settings.keepCopies} longer` : "unknown"],
          ["Last check of the target", target?.recheck ? `${target.recheck.state}, ${ago(target.recheck.at)}` : "none yet"],
          ["Backed up", `${plural(d.apps.filter(backedUp).length, "app")}; personal apps and copies keep none`],
        ]}
      />
    </Section>

    {#if exp}
      <Section icon="out" title="Take it along" statement={writing ? "I am writing an export" : ready ? `Everything you have, ${big(ready.bytes)}, ready to take` : "You can leave at any time"} wide>
        {#snippet link()}<button class="lk" onclick={() => (sheet = "move")}>Details ›</button>{/snippet}
        <Stations
          label="What an export is"
          steps={[
            { icon: "apps", title: "All that is yours", note: "every app's data, the people and the settings" },
            { icon: "files", title: writing ? `Writing: ${writing.apps.filter((a) => a.phase === "Completed").length} of ${plural(writing.apps.length, "app")}` : "In open formats", note: ready ? `from ${day(ready.completed ?? ready.started ?? "").replace(/^(Today|Yesterday)$/, (x) => x.toLowerCase())}, ${plural(ready.apps.length, "app")}${ready.left.length ? `; ${plural(ready.left.length, "thing")} cannot move, see Details` : ""}` : "in the place your backups go to", key: !!ready || !!writing },
            { icon: "out", title: "Wherever you like", note: "another cell takes it in, and so can any other tool" },
          ]}
        />
        {#if exp.exports[0]?.phase === "Failed"}<div class="pchk"><Failure error={quoted("The last export is not complete.", exp.exports[0].message)} doing="the export" onretry={startExport} /><p class="small why">{sentenceOf(plainOf(exp.exports[0].message))}</p></div>{/if}
        <div class="pline0 end">
          <span class="cap2">Starts by itself</span>
          <Seg bind:value={() => (exp.every ?? "") as Every, setEvery} options={[["", "By hand"], ["month", "Monthly"], ["quarter", "Quarterly"]]} label="How often an export starts" />
          {#if ready}<button class="b" disabled={fetching === ready.folder} onclick={() => download(ready.folder)}>{fetching === ready.folder ? "Downloading …" : "Download"}</button>{/if}
          {#if !writing}<button class="b p" disabled={doing === "export"} onclick={startExport}>Export now</button>{/if}
        </div>
        {#if ready}{@render failure(`dl:${ready.folder}`)}{/if}{@render failure("export")}{@render failure("every")}{@render done("export")}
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
  <Sheet title={oneApp.title || oneApp.name} icon="backup" page={`/apps/${encodeURIComponent(oneApp.name)}`} onclose={() => (one = "")}>
    {#snippet lead()}{@render appLead(oneApp)}{/snippet}
    {#if own.some(running)}<p class="says">It is being backed up right now.</p>
    {:else if g && g.state !== "incomplete"}<div class="pchk"><Failure error={quoted(gapLine(g), g.message)} doing={`the backup of ${oneApp.title || oneApp.name}`} />{#if g.message}<p class="small why">{sentenceOf(plainOf(g.message))}</p>{/if}</div>
    {:else}<p class="says">{newest ? `Last backed up ${when(newest.completedAt ?? newest.createdAt)}. You can go back to any of ${plural(own.filter(restorable).length, "backup")}.` : "No backup yet. The first one runs tonight."}{g ? ` ${gapLine(g)}` : ""}</p>{/if}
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
  .small.why {
    margin-top: 8px;
  }
  .nh {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    justify-content: space-between;
    gap: 4px 16px;
    margin-top: var(--s6);
    padding-top: var(--s4);
    border-top: 1px solid var(--hl);
  }
  .nh b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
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
  .stock {
    display: flex;
    align-items: flex-end;
    gap: 3px;
    height: 150px;
    margin-top: var(--s5);
    border-bottom: 1.5px solid color-mix(in oklch, var(--ink) 35%, transparent);
  }
  .stock i {
    flex: 1;
    min-width: 1px;
    border-radius: 2px 2px 0 0;
    background: var(--vizg);
    transform-origin: 50% 100%;
  }
  .stock i.zero {
    background: var(--tint2);
  }
  .ends {
    display: flex;
    justify-content: space-between;
    margin: 6px 0 var(--s3);
    font-size: var(--t-micro);
    color: var(--mute);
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
  .did {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 8px;
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--t2);
  }
  @media (prefers-reduced-motion: no-preference) {
    .stock i {
      animation: growy 0.5s calc(0.1s + var(--p) * 0.5s) var(--ease) both;
    }
  }
  @media (max-width: 720px) {
    .head {
      padding: var(--s6) var(--s4) 0;
    }
  }
</style>
