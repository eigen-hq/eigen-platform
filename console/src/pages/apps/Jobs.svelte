<script lang="ts">
  // What your apps do (E-464): the jobs more than one app does, with the
  // app to keep and why, then every job a company may have and which app
  // does it. A job opens who does it and what could; an app opens the box
  // that corrects what it is for. The numbers are the platform's.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { hardlyUsed, useLine } from "../../lib/apps";
  import { advice, basis, question, used, type Capability, type Mapped, type Overlap } from "../../lib/capabilities";
  import { andList } from "../../lib/deploy";
  import { follow } from "../../lib/live";
  import { mb } from "../../lib/container";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { itemPath } from "../../lib/route";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import "../../ds/page/sheet.css";
  import Bar from "../../ds/viz/Bar.svelte";
  import People from "../../ds/viz/People.svelte";
  import type { PageProps } from "../page";
  import Purpose from "./app/Purpose.svelte";
  import "./app.css";

  type S = components["schemas"];
  let { onnavigate }: PageProps = $props();

  let map = $state<S["CapabilityMap"]>();
  let catalog = $state<S["CatalogEntry"][]>([]);
  let apps = $state<S["App"][]>([]);
  let failed = $state<unknown>(null);

  async function load() {
    try {
      const [m, c, a] = await Promise.all([api.GET("/v0/capabilities").then(must), api.GET("/v0/catalog").then(must), api.GET("/v0/apps").then(must)]);
      map = m;
      catalog = c;
      apps = a;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    const reload = coalesce(load);
    reload.run();
    let soon: ReturnType<typeof setTimeout> | undefined;
    const stop = follow(
      (signal) => api.GET("/v0/events", { parseAs: "stream", signal }),
      () => {
        clearTimeout(soon);
        soon = setTimeout(reload.run, 1000);
      },
      () => {},
    );
    return () => (clearTimeout(soon), reload.stop(), stop());
  });

  const byName = $derived(new Map(apps.map((a) => [a.name, a])));
  const markOf = (app: string) => mark(logoKeys(byName.get(app) ?? { name: app }));
  const titleOf = (app: string) => map?.apps.find((a) => a.app === app)?.title ?? app;
  const jobTitle = (id: string) => map?.capabilities.find((c) => c.id === id)?.title ?? id;
  const doing = (id: string) => (map?.apps ?? []).filter((a) => a.capabilities.some((j) => j.capability === id));
  const mapped = (app: string) => map!.apps.find((a) => a.app === app)!;
  const overlapOf = (id: string) => map?.overlaps.find((o) => (o.capabilities as string[]).includes(id));
  const could = (id: string, except: Mapped[] = []) => catalog.filter((e) => e.capabilities.some((j) => j.capability === id) && !except.some((a) => a.app === e.name));

  // The jobs an app does, by the list's parts; the ones no app does wait below.
  const parts = $derived(
    (map?.groups ?? [])
      .map((g) => ({ g, jobs: map!.capabilities.filter((c) => c.group === g.id).map((c) => ({ c, on: doing(c.id) })).filter((j) => j.on.length) }))
      .filter((p) => p.jobs.length),
  );
  const covered = $derived(parts.reduce((n, p) => n + p.jobs.length, 0));
  const none = $derived((map?.capabilities ?? []).filter((c) => !doing(c.id).length).sort((x, y) => Number(!could(x.id).length) - Number(!could(y.id).length)));
  let allNone = $state(false);
  // Nobody said what these are for, or the list has no job for part of it.
  const unsaid = $derived((map?.apps ?? []).filter((a) => !a.capabilities.length && !a.gaps.length));
  const gaps = $derived((map?.apps ?? []).flatMap((a) => a.gaps.map((g, i) => ({ a, g, i }))));

  const head = $derived.by(() => {
    if (!map) return null;
    const n = map.overlaps.length,
      a = map.apps.length;
    return {
      title: !a ? "No app is on the list yet." : n ? `${n === 1 ? "One job has" : `${n} jobs have`} more than one app.` : "Each job has one app.",
      sub: a ? `${plural(a, "app")} ${a === 1 ? "does" : "do"} ${covered} of the ${map.capabilities.length} jobs a company may have.` : "Once an app runs, it shows here with the jobs it does.",
      dot: n ? ("warn" as const) : ("" as const),
    };
  });

  // An overlap goes to the agent as a task of its own, with the map's facts.
  let busy = $state("");
  let askFailed = $state<{ key: string; error: unknown } | null>(null);
  async function askAbout(o: Overlap, other: Overlap["others"][number]) {
    const key = `${o.capabilities.join()}/${other.app}`;
    busy = key;
    askFailed = null;
    try {
      const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", app: other.app, input: question(o, other, map!.apps, titleOf, jobTitle) } }));
      onnavigate(itemPath("/agents", t.name));
    } catch (e) {
      askFailed = { key, error: e };
    } finally {
      busy = "";
    }
  }

  let jobId = $state("");
  let editing = $state("");
  const job = $derived<Capability | undefined>(map?.capabilities.find((c) => c.id === jobId));
  const edited = $derived(map?.apps.find((a) => a.app === editing));
  const edit = (app: string) => {
    jobId = "";
    editing = app;
  };
  // What the agent gets when asked from a job: the job and who does it.
  function askJob(c: Capability, on: Mapped[]) {
    const facts = on.length ? `Done by ${on.map((a) => `${a.title} (${used(a.use).replace(/\.$/, "")})`).join(", ")}.` : "No app of ours does it.";
    ask.open(on.length > 1 ? `Which app should we use for ${c.title.toLowerCase()}? ${facts}` : `Find us a good app for ${c.title.toLowerCase()}. ${facts}`, c.title, true);
    jobId = "";
  }
</script>

{#snippet tile(app: string, title: string, size = 32)}<AppIcon {title} mark={markOf(app)} {size} />{/snippet}

{#if failed && !map}
  <Head title="What your apps do" />
  <div class="dwrap dtop"><Failure error={failed} doing="reading what your apps do" onretry={load} /></div>
{:else if !map || !head}
  <Head title="Reading what your apps do …" />
{:else}
  <Head title={head.title} sub={head.sub} dot={head.dot} about="What your apps do" />
  {#if failed}<div class="dwrap dtop"><Failure error={failed} doing="reading what your apps do" onretry={load} /></div>{/if}

  {#if map.overlaps.length}
    <div class="dh">
      <span class="ct"><Icon name="apps" /><span>More than one app for the same job</span></span>
      <span class="dh-n">Nothing changes until you decide</span>
    </div>
    <div class="jgrid">
      {#each map.overlaps as o (o.capabilities.join())}
        {@const keep = mapped(o.keep)}
        {@const all = [keep, ...o.others.map((x) => mapped(x.app))]}
        <Section icon="apps" title={andList(o.capabilities.map(jobTitle))} statement="Keep {keep.title}" caption="{o.why.join(' ')} Two places to look, two to back up." wide={map.overlaps.length === 1}>
          <div class="ppl" style:--n={all.filter((a) => a.use.signedIn !== undefined).length}>
            <People label="People who signed in within 30 days, by app" apps={all.flatMap((a) => (a.use.signedIn === undefined ? [] : [{ title: a.title, mark: markOf(a.app), n: a.use.signedIn, low: hardlyUsed(a.use), href: itemPath("/apps", a.app), note: used(a.use) }]))} />
          </div>
          <Row title={keep.title} note={useLine(keep.use) || used(keep.use)} href={itemPath("/apps", keep.app)}>
            {#snippet lead()}{@render tile(keep.app, keep.title)}{/snippet}
            {#snippet trail()}<span class="zs"><i></i>Keep</span>{/snippet}
          </Row>
          {#each o.others as x (x.app)}
            {@const a = mapped(x.app)}
            {@const key = `${o.capabilities.join()}/${x.app}`}
            <Row title={a.title} note={x.why.join(" ")} href={itemPath("/apps", a.app)}>
              {#snippet lead()}{@render tile(a.app, a.title)}{/snippet}
            </Row>
            <div class="pline">
              <span class="zs {advice[x.advice].tone === 'warn' ? 'warn' : 'off'}"><i></i>{advice[x.advice].label}</span>
              <button class="b" disabled={!!busy} onclick={() => askAbout(o, x)}><Icon name="spark" size={13} />{busy === key ? "Asking" : x.advice === "agree" ? "Ask Ops which to use" : "Ask Ops how to move it"}</button>
            </div>
            {#if askFailed?.key === key}<Failure error={askFailed.error} doing="asking about {a.title}" onretry={() => askAbout(o, x)} />{/if}
          {/each}
        </Section>
      {/each}
    </div>
  {/if}

  <div class="dh">
    <span class="ct"><Icon name="todo" /><span>Every job</span></span>
    <span class="dh-n">{covered} of {map.capabilities.length} have an app</span>
  </div>
  {#each parts as p (p.g.id)}
    {@const twice = p.jobs.filter((j) => overlapOf(j.c.id)).length}
    <div class="dh gp"><span class="ct"><span>{p.g.title}</span></span><span class="dh-n">{twice ? `${twice === 1 ? "One" : twice} with more than one app` : plural(p.jobs.length, "job")}</span></div>
    <div class="pgrid">
      {#each p.jobs as { c, on }, i (c.id)}
        {@const o = overlapOf(c.id)}
        {@const one = on.length === 1 ? on[0]!.use : undefined}
        <div class="cw" class:twice={!!o} style:--i={i}>
          <div class="pa-t">
            <span class="stack" class:many={on.length > 1}>{#each on.slice(0, 3) as a (a.app)}{@render tile(a.app, a.title, on.length > 1 ? 32 : 44)}{/each}</span>
            <span class="pa-n"><button class="ov" onclick={() => (jobId = c.id)}><b>{c.title}</b></button><small>{andList(on.map((a) => a.title))}</small></span>
          </div>
          <div class="pa-b">
            {#if o}
              <span class="zs warn"><i></i>Keep {titleOf(o.keep)}</span>
            {:else if on.length > 1}
              <span class="pz">{on.length} apps</span>
            {:else if one?.signedIn !== undefined}
              <span class="pz">{one.mayOpen ? `${one.signedIn} of ${plural(one.mayOpen, "person", "people")} use it` : useLine(one)}</span>
              {#if one.mayOpen}<span class="jb"><Bar pct={(one.signedIn / one.mayOpen) * 100} label="{one.signedIn} of {one.mayOpen} who may open it signed in within 30 days" /></span>{/if}
            {:else}
              <span class="pz">{used(on[0]!.use)}</span>
            {/if}
          </div>
        </div>
      {/each}
    </div>
  {:else}
    <div class="dwrap"><p class="small lg-m">No app says yet what it is for. <a class="lk" href="/catalog">Find one in the catalog ›</a></p></div>
  {/each}

  <div class="dgrid">
    <AskBand
      title="Not sure which to keep?"
      sub="Ask me. I look at who uses each app and what is in it, and change nothing until you say so."
      placeholder="What do you want to know?"
      about="What your apps do"
      suggest={[...map.overlaps.slice(0, 1).map((o) => `Which app should we use for ${jobTitle(o.capabilities[0]!).toLowerCase()}?`), "Do we have an app for invoices?", "Which apps does hardly anyone use?"]}
    />

    {#if unsaid.length || gaps.length}
      <Section icon="info" title="Not on the board" statement={unsaid.length ? `${plural(unsaid.length, "app says", "apps say")} nothing yet` : `${plural(gaps.length, "thing")} the list has no job for`} caption="So they are in no comparison. Tell me what people open them for.">
        {#each unsaid as a (a.app)}
          <Row title={a.title} note={a.basis === "person" ? `${basis(a)}: none of the jobs` : "Nobody has said what it is for yet"}>
            {#snippet lead()}{@render tile(a.app, a.title)}{/snippet}
            {#snippet trail()}<button class="b p" onclick={() => edit(a.app)}>Say what it is for</button>{/snippet}
          </Row>
        {/each}
        {#each gaps as { a, g, i } (`${a.app}/${i}`)}
          <Row title={a.title} note="Also {g.what}: the list has no job for this">
            {#snippet lead()}{@render tile(a.app, a.title)}{/snippet}
            {#snippet trail()}<button class="b" onclick={() => edit(a.app)}>Change its jobs</button>{/snippet}
          </Row>
        {/each}
      </Section>
    {/if}

    {#if none.length}
      <Section icon="search" title="No app yet" statement="{plural(none.length, 'job has', 'jobs have')} no app" caption="The cell does some by itself, the catalog has apps for others. Tap one to see.">
        <div class="jchips">
          {#each allNone ? none : none.slice(0, 12) as c (c.id)}
            {@const e = could(c.id)[0]}
            <button type="button" class:lead={!!e || !!c.cell} onclick={() => (jobId = c.id)}>{#if e}<AppIcon title={e.title} mark={mark(logoKeys(e))} size={20} />{:else if c.cell}<Icon name="cloud" size={14} />{/if}{c.title}</button>
          {/each}
          {#if none.length > 12}<button type="button" class="more" aria-expanded={allNone} onclick={() => (allNone = !allNone)}>{allNone ? "Fewer" : `${none.length - 12} more`}</button>{/if}
        </div>
      </Section>
    {/if}

    <div class="dlast"><span>Every cell compares its apps by the same list of {map.capabilities.length} jobs.</span><a class="lk" href="/guide/app-map">How this works ›</a></div>
  </div>
{/if}

{#if job && map}
  {@const on = doing(job.id)}
  {@const o = overlapOf(job.id)}
  {@const more = could(job.id, on)}
  <Sheet title={job.title} icon="todo" mid onclose={() => (jobId = "")}>
    <div class="ap-h">
      <div class="ap-s">
        <span class="ap-n">{job.says}</span>
        <span class="ap-z"><span class="zs {on.length > 1 ? 'warn' : on.length ? '' : 'off'}"><i></i>{on.length > 1 ? `${on.length} apps do it` : on.length ? `${on[0]!.title} does it` : "No app does it yet"}</span>{#if o}<span>Keep {titleOf(o.keep)}</span>{/if}</span>
      </div>
    </div>
    {#if on.length}
      <div class="pcard">
        {#each on as a (a.app)}
          <Row title={a.title} note="{o ? (o.keep === a.app ? 'Keep this one · ' : 'Does the same job · ') : ''}{used(a.use)}" href={itemPath("/apps", a.app)}>
            {#snippet lead()}{@render tile(a.app, a.title)}{/snippet}
          </Row>
          <div class="pline"><span class="cap2">{basis(a)}</span><button class="b" onclick={() => edit(a.app)}>Not right?</button></div>
        {/each}
      </div>
      <Tech
        cells={on.flatMap((a): [string, string][] => [
          [`${a.title}: memory now`, a.use.memory === undefined ? "not known" : mb(a.use.memory)],
          [`${a.title}: storage reserved`, a.use.storage ? mb(a.use.storage) : "none of its own"],
          [`${a.title}: sign-in`, a.use.open ? "open without the cell's sign-in" : "through the cell"],
          ...(a.capabilities.find((j) => j.capability === job.id)?.file ? [[`${a.title}: read in`, a.capabilities.find((j) => j.capability === job.id)!.file!] as [string, string]] : []),
        ])}
      />
    {/if}
    {#if job.cell}
      <div class="pcard"><Row icon="cloud" title="The cell helps" note={job.cell} /></div>
    {/if}
    {#if more.length}
      <h3 class="sh-h">{on.length ? "The catalog also has" : "From the catalog"}</h3>
      <div class="pcard">
        {#each more as e (e.name)}
          <Row title={e.title} note={e.description} href="/catalog">
            {#snippet lead()}<AppIcon title={e.title} mark={mark(logoKeys(e))} size={32} />{/snippet}
          </Row>
        {/each}
      </div>
    {/if}
    {#if ask.can && on.length !== 1}
      <div class="pact"><button class="b p" onclick={() => askJob(job, on)}><Icon name="spark" size={13} />{on.length ? "Which app should we use?" : "Find us a good app"}</button></div>
    {/if}
  </Sheet>
{/if}

{#if edited}
  <Sheet title={edited.title} icon="apps" mid onclose={() => (editing = "")}>
    {#snippet lead()}{@render tile(edited.app, edited.title, 24)}{/snippet}
    {#key edited.app}
      <Purpose
        purpose={edited}
        app={edited.app}
        title={edited.title}
        start
        oncancel={() => (editing = "")}
        onsaved={() => {
          editing = "";
          load();
        }}
      />
    {/key}
  </Sheet>
{/if}

<style>
  /* The jobs done twice, two cards a row. */
  .jgrid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: var(--s3);
    padding: 0 var(--pad);
    margin-top: var(--s3);
  }

  /* A few bars side by side, not spread over the card. */
  .ppl {
    max-width: calc(var(--n) * 72px);
  }

  /* A job as a card: the apps that do it, the job, how it stands. */
  .pgrid {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: var(--s3);
    padding: 0 var(--pad);
    margin-top: var(--s2);
  }
  .cw {
    background: var(--surface);
    border-radius: var(--r-lg);
    padding: var(--s4);
    display: flex;
    flex-direction: column;
    gap: var(--s4);
    position: relative;
    animation: rise 0.3s calc(var(--i, 0) * 24ms) var(--ease) both;
    transition: background var(--d2) var(--ease);
  }
  .cw:hover,
  .cw:focus-within {
    background: color-mix(in oklch, var(--ink) 4%, var(--surface));
  }
  .cw.twice {
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--warn) 55%, transparent);
  }
  .pa-t {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .stack {
    display: flex;
    flex: none;
  }
  .stack.many > :global(* + *) {
    margin-left: -10px;
  }
  .stack.many > :global(*) {
    box-shadow: 0 0 0 2px var(--surface);
    border-radius: var(--r-sm);
  }
  .pa-n {
    min-width: 0;
    flex: 1;
    display: grid;
    gap: 1px;
  }
  .pa-n b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.25;
    text-wrap: balance;
  }
  .pa-n small {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .ov {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    color: inherit;
    text-align: left;
    cursor: pointer;
    outline: 0;
    min-width: 0;
  }
  .ov::after {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: var(--r-lg);
  }
  .ov:focus-visible::after {
    box-shadow: 0 0 0 2px var(--ink);
  }
  .pa-b {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin-top: auto;
    min-height: 20px;
  }
  .pz {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
    min-width: 0;
  }
  .jb {
    flex: none;
    width: 56px;
  }

  /* The jobs no app does: one tap each. */
  .jchips {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .jchips button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 30px;
    padding: 0 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 500;
    white-space: nowrap;
  }
  .jchips button.lead {
    padding-left: 5px;
  }
  .jchips button:hover {
    background: color-mix(in oklch, var(--ink) 8%, var(--bg-page));
  }
  .jchips .more {
    background: none;
    color: var(--accent-ink);
  }

  @container sheet (max-width: 1249px) {
    .pgrid {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
  }
  @container sheet (max-width: 999px) {
    .pgrid {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @container sheet (max-width: 859px) {
    .jgrid {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @container sheet (max-width: 560px) {
    .pgrid {
      grid-template-columns: minmax(0, 1fr);
    }
  }
  @media (max-width: 720px) {
    .pgrid,
    .jgrid {
      padding: 0 var(--s4);
    }
  }
</style>
