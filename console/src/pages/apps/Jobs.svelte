<script lang="ts">
  // What your apps do (E-464) as one board: every job a company may have is
  // a place in its part of the company, and the apps stand on the jobs they
  // do. Two on one place are a question, with the app to keep; an empty
  // place shows what could stand there. A place opens who does it and what
  // could; an app opens the box that corrects what it is for. The numbers
  // are the platform's.
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
    import { advice, basis, question, used, type Capability, type Mapped, type Overlap } from "../../lib/capabilities";
  import { andList } from "../../lib/deploy";
  import { follow } from "../../lib/live";
  import { mb } from "../../lib/container";
  import { logoKeys, mark } from "../../lib/logos";
  import { visit } from "../../lib/visit";
  import { itemPath } from "../../lib/route";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import { theme } from "@cell/ui/theme";
  import Thread from "../../ds/viz/Thread.svelte";
  import { hue } from "../../ds/viz/Wires.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import type { PageProps } from "../page";
  import Purpose from "./app/Purpose.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  type S = components["schemas"];
  let { onnavigate }: PageProps = $props();

  let map = $state<S["CapabilityMap"]>();
  let catalog = $state<S["CatalogEntry"][]>([]);
  let apps = $state<S["App"][]>([]);
  let failed = $state<unknown>(null);

  async function load(from = api) {
    try {
      const [m, c, a] = await Promise.all([from.GET("/v0/capabilities").then(must), from.GET("/v0/catalog").then(must), from.GET("/v0/apps").then(must)]);
      map = m;
      catalog = c;
      apps = a;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    const reload = visit(load);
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

  // Every job in its part of the company, the taken places first; what the
  // cell does by itself counts as taken.
  const parts = $derived(
    (map?.groups ?? []).map((g) => ({
      g,
      jobs: map!.capabilities
        .filter((c) => c.group === g.id)
        .map((c) => ({ c, on: doing(c.id) }))
        .sort((x, y) => Number(!x.on.length) - Number(!y.on.length) || Number(!x.c.cell) - Number(!y.c.cell)),
    })),
  );
  const covered = $derived((map?.capabilities ?? []).filter((c) => doing(c.id).length).length);
  // Nobody said what these are for, or the list has no job for part of it.
  const unsaid = $derived((map?.apps ?? []).filter((a) => !a.capabilities.length && !a.gaps.length));
  const gaps = $derived((map?.apps ?? []).flatMap((a) => a.gaps.map((g, i) => ({ a, g, i }))));

  const head = $derived.by(() => {
    if (!map) return "";
    const n = map.overlaps.length;
    return !map.apps.length ? "No app is on the board yet." : n ? `${n === 1 ? "One job has" : `${n} jobs have`} more than one app.` : covered < map.capabilities.length ? "No job has more than one app." : "Each job has one app.";
  });
  // Nobody said what an app is for; or the shelf has one for an empty place.
  const offers = $derived.by((): (Offer | false | undefined)[] => {
    const lost = unsaid[0];
    const gap = map?.capabilities.find((c) => !doing(c.id).length && !c.cell && could(c.id).length);
    return [
      lost && { key: `unsaid/${lost.app}`, say: `What is ${lost.title} for?`, why: "It stands on no job yet.", yes: "Say what it is for", open: () => edit(lost.app) },
      gap && { key: `gap/${gap.id}`, say: `I would add ${could(gap.id)[0]!.title} for ${gap.title.toLowerCase()}.`, why: "No app does it yet.", yes: `Add ${could(gap.id)[0]!.title}`, href: `/catalog#${could(gap.id)[0]!.name}` },
    ];
  });
  const share = (a: Mapped) => (a.use.signedIn !== undefined && a.use.mayOpen ? Math.min(100, (a.use.signedIn / a.use.mayOpen) * 100) : 0);
  const WAY = { remove: "x", merge: "arrow", agree: "check" } as const;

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
{#snippet folk(a: Mapped)}
  {#if a.use.signedIn !== undefined}<span class="fk"><span><Bar pct={share(a)} label={used(a.use)} /></span><small>{a.use.signedIn}{a.use.mayOpen ? ` of ${a.use.mayOpen}` : ""}</small></span>{:else}<small class="fk">{a.use.open ? "open" : "not known"}</small>{/if}
{/snippet}

{#if failed && !map}
  <Head title="What your apps do" />
  <div class="dwrap dtop"><Failure error={failed} doing="reading what your apps do" onretry={() => load()} /></div>
{:else if !map || !head}
  <Waiting title="Reading what your apps do" />
{:else}
  <Head title={head} />
  {#if failed}<div class="dwrap dtop"><Failure error={failed} doing="reading what your apps do" onretry={() => load()} /></div>{/if}

  <div class="dgrid top">
    {#if map.overlaps.length}
      <section class="dsec wide" aria-label="More than one app for the same job"><Fence>
        <div class="ch"><span class="ct"><Icon name="apps" /><h2>More than one app for the same job</h2></span></div>
        <div class="duels">
          {#each map.overlaps as o (o.capabilities.join())}
            {@const keep = mapped(o.keep)}
            <div class="duel">
              <button type="button" class="jn" onclick={() => (jobId = o.capabilities[0]!)}>{andList(o.capabilities.map(jobTitle))}</button>
              <div class="dl">
                <div class="lo">
                  {#each o.others as x (x.app)}
                    {@const a = mapped(x.app)}
                    {@const key = `${o.capabilities.join()}/${x.app}`}
                    <div class="side">
                      <a href={itemPath("/apps", a.app)}>{@render tile(a.app, a.title, 52)}<span><b id="duel-{a.app}">{a.title}</b>{@render folk(a)}</span></a>
                      <span class="wy {x.advice}"><span class="ln"><Thread state="rest" color={x.advice === "remove" ? undefined : hue(0.5)} dashed={x.advice === "remove"} /></span><i><Icon name={WAY[x.advice]} size={14} /></i><small>{advice[x.advice].label}</small></span>
                    </div>
                    <button type="button" class="b" aria-describedby="duel-{a.app}" disabled={!!busy} onclick={() => askAbout(o, x)}>{busy === key ? "Asking" : x.advice === "agree" ? "Ask Ops which to use" : "Ask Ops how to move it"}</button>
                    {#if askFailed?.key === key}<Failure error={askFailed.error} doing="asking about {a.title}" onretry={() => askAbout(o, x)} />{/if}
                  {/each}
                </div>
                <a class="kp" href={itemPath("/apps", keep.app)} title={o.why.join(" ")}><span class="kt">{@render tile(keep.app, keep.title, 76)}<i><Icon name="check" size={13} /></i></span><b>{keep.title}</b>{@render folk(keep)}</a>
              </div>
            </div>
          {/each}
        </div>
      </Fence></section>
    {/if}
    <Offers {offers} about="What your apps do" />

    <section class="dsec wide" aria-label="Every job"><Fence>
      <div class="ch"><span class="ct"><Icon name="todo" /><h2>Every job</h2></span><a class="lk" href="/guide/app-map">In the guide ›</a></div>
      <div class="cov"><span class="num">{covered}</span><span class="bar" role="img" aria-label="{covered} of {map.capabilities.length} jobs have an app">{#each map.capabilities as c, i (c.id)}<i class:on={i < covered} style:--c={theme.ramp((i / map.capabilities.length) * 0.45)}></i>{/each}</span><small>of {map.capabilities.length}</small></div>
      <div class="board">
        {#each parts as p (p.g.id)}
          <div class="part" style:--n={p.jobs.length}>
            <h3>{p.g.title}</h3>
            <ul>
              {#each p.jobs as { c, on } (c.id)}
                {@const e = on.length ? undefined : could(c.id)[0]}
                {@const twice = !!overlapOf(c.id)}
                <li class:on={on.length} class:many={on.length > 1} class:twice>
                  <button type="button" onclick={() => (jobId = c.id)} aria-label="{c.title}: {on.length ? andList(on.map((a) => a.title)) : c.cell ? 'the cell helps' : e ? `no app yet, ${e.title} could do it` : 'no app yet'}">
                    <span class="pl" style:--k={on.length}>
                      {#each on.slice(0, 3) as a (a.app)}{@render tile(a.app, a.title, on.length > 2 ? 34 : 44)}{:else}{#if e}<span class="gh"><AppIcon title={e.title} mark={mark(logoKeys(e))} size={30} /></span>{:else if c.cell}<Icon name="cloud" size={18} />{:else}<Icon name="plus" size={14} />{/if}{/each}
                    </span>
                    <b>{c.title}</b>
                  </button>
                </li>
              {/each}
            </ul>
          </div>
        {/each}
      </div>
    </Fence></section>

    {#if unsaid.length || gaps.length}
      <section class="dsec wide" aria-label="Not on the board"><Fence>
        <div class="ch"><span class="ct"><Icon name="info" /><h2>Not on the board</h2></span></div>
        <div class="lost">
          {#each unsaid as a (a.app)}<button type="button" onclick={() => edit(a.app)}>{@render tile(a.app, a.title, 44)}<span><b>{a.title}</b><small>Say what it is for</small></span></button>{/each}
          {#each gaps as { a, g, i } (`${a.app}/${i}`)}<button type="button" onclick={() => edit(a.app)} title="The list has no job for this">{@render tile(a.app, a.title, 44)}<span><b>{a.title}</b><small>also {g.what}</small></span></button>{/each}
        </div>
      </Fence></section>
    {/if}
    <AskBand title={map.apps.length ? "Not sure which to keep?" : "Not sure what you need?"} sub="" placeholder="What do you want to know?" about="What your apps do" suggest={[...map.overlaps.slice(0, 1).map((o) => `Which app should we use for ${jobTitle(o.capabilities[0]!).toLowerCase()}?`), "Do we have an app for invoices?"]} />
  </div>
{/if}

{#if job && map}
  {@const on = doing(job.id)}
  {@const o = overlapOf(job.id)}
  {@const more = could(job.id, on)}
  <Sheet title={job.title} icon="todo" mid onclose={() => (jobId = "")}>
    <p class="says">{job.says}</p>
    {#each on as a (a.app)}
      {@const x = o?.others.find((y) => y.app === a.app)}
      <div class="who" class:keep={o?.keep === a.app}>
        <a href={itemPath("/apps", a.app)}>{@render tile(a.app, a.title, 52)}<span><b id="duel-{a.app}">{a.title}</b>{@render folk(a)}</span></a>
        {#if o}<em>{o.keep === a.app ? "Keep" : x ? advice[x.advice].label : ""}</em>{/if}
        {#if o && (x?.why.length || o.keep === a.app)}<ul>{#each x?.why ?? o.why as w}<li>{w}</li>{/each}</ul>{/if}
        <span class="bs"><small>{basis(a)}</small><button type="button" class="lk" onclick={() => edit(a.app)}>Not right?</button></span>
      </div>
    {/each}
    {#if job.cell}<Row icon="cloud" title={job.cell} />{/if}
    {#each more as e (e.name)}
      <Row title={e.title} note={e.description} href="/catalog#{e.name}">{#snippet lead()}<AppIcon title={e.title} mark={mark(logoKeys(e))} size={44} />{/snippet}{#snippet trail()}<span class="lk">On the shelf ›</span>{/snippet}</Row>
    {/each}
    {#if ask.can && on.length !== 1}
      <p class="go"><button type="button" class="b p" onclick={() => askJob(job, on)}>{on.length ? "Which app should we use?" : "Find us a good app"}</button></p>
    {/if}
    {#if on.length}
      <Tech
        cells={on.flatMap((a): [string, string][] => [
          [`${a.title}: memory now`, a.use.memory === undefined ? "not known" : mb(a.use.memory)],
          [`${a.title}: storage reserved`, a.use.storage ? mb(a.use.storage) : "none of its own"],
          [`${a.title}: sign-in`, a.use.open ? "open without the cell's sign-in" : "through the cell"],
          ...(a.capabilities.find((j) => j.capability === job.id)?.file ? [[`${a.title}: read in`, a.capabilities.find((j) => j.capability === job.id)!.file!] as [string, string]] : []),
        ])}
      />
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
  .top {
    margin-top: var(--s5);
  }
  b {
    font-weight: 600;
  }
  a:not(.lk) {
    color: inherit;
    text-decoration: none;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  /* How many of those who may open it do. */
  .fk {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .fk span {
    width: 63px;
  }
  /* Many people is good news: none of the warm end of the light. */
  :global(:root[data-lv]) .fk :global(.vb.vb) {
    --ramp: linear-gradient(90deg, var(--g1), var(--g2));
  }
  /* Two apps on one job: the ones that can go on the left, the one to keep on the right. */
  .duels {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, 400px), 1fr));
    gap: var(--s3);
    margin-top: var(--s4);
  }
  .duel {
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .jn {
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    cursor: pointer;
  }
  .dl {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: center;
    margin-top: var(--s4);
  }
  .lo {
    display: grid;
    justify-items: start;
    gap: 8px;
  }
  .lo .b {
    background: var(--tint2);
    height: 30px;
    padding: 0 12px;
    margin: 0 0 var(--s3) 64px;
  }
  .lo .b:last-child {
    margin-bottom: 0;
  }
  .side {
    display: grid;
    grid-template-columns: auto minmax(60px, 1fr);
    gap: 12px;
    align-items: center;
    width: 100%;
  }
  .side a {
    display: flex;
    align-items: center;
    gap: 12px;
    font-size: var(--t-sm);
  }
  .side b {
    display: block;
    margin-bottom: 4px;
  }
  .wy {
    position: relative;
    display: grid;
    justify-items: center;
    gap: 4px;
    padding-top: 2px;
    text-align: center;
  }
  .wy .ln {
    position: absolute;
    top: 15px;
    left: 0;
    right: 0;
    display: flex;
  }
  .wy i {
    position: relative;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--warn);
    color: #111;
    box-shadow: 0 0 0 5px var(--bg-page);
  }
  .wy.agree i {
    background: var(--ink);
    color: var(--bg-page);
  }
  .kp {
    display: grid;
    justify-items: center;
    gap: 6px;
    padding-left: 12px;
    font-size: var(--t-sm);
    text-align: center;
  }
  .kt {
    position: relative;
  }
  .kt > i {
    position: absolute;
    right: -6px;
    bottom: -6px;
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 3px var(--bg-page);
  }
  /* How much of the list is covered. */
  .cov {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: var(--s3) 0 var(--s4);
  }
  .cov .num {
    font-size: var(--t-hero);
    font-weight: 600;
    line-height: 1;
    letter-spacing: var(--tr-s);
  }
  .cov .bar {
    flex: 1;
    display: flex;
    justify-content: space-between;
  }
  .cov .bar i {
    --p: var(--ink);
    width: 9px;
    aspect-ratio: 1;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 14%, transparent);
  }
  .cov .bar .on {
    background: var(--p);
  }
  :global(:root[data-lv]) .cov .bar .on {
    --p: var(--c);
    box-shadow: 0 0 10px color-mix(in oklch, var(--p) 60%, transparent);
  }
  /* The board: the parts of a company, a place for each job. */
  .board {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3);
  }
  .part {
    flex: var(--n) 1 calc(var(--n) * 92px + 32px);
    min-width: min(100%, 200px);
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  h3 {
    margin: 0 0 var(--s3);
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--mute);
  }
  .part ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(5.25rem, 1fr));
    gap: var(--s4) 8px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .part button {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 8px;
    width: 100%;
    padding: 0;
    border: 0;
    background: none;
    color: var(--mute);
    font: inherit;
    font-size: var(--t-cap);
    line-height: 1.25;
    cursor: pointer;
    outline: 0;
  }
  .part button b {
    text-wrap: balance;
    font-weight: 500;
  }
  .on button {
    color: var(--ink);
  }
  .on button b {
    font-weight: 600;
  }
  .pl {
    position: relative;
    display: flex;
    align-items: center;
    justify-content: center;
    width: 64px;
    height: 64px;
    border-radius: 18px;
    background: color-mix(in oklch, var(--ink) 4%, transparent);
    transition: translate var(--d1) var(--ease);
  }
  .on .pl {
    background: var(--surface);
  }
  .many .pl {
    width: auto;
    min-width: 64px;
    padding: 0 8px;
  }
  .twice .pl {
    box-shadow: inset 0 0 0 1.5px var(--warn);
  }
  .many .pl > :global(* + *) {
    margin-left: -10px;
  }
  .part button:hover .pl {
    translate: 0 -3px;
  }
  .part button:focus-visible .pl {
    outline: 2px solid var(--ink);
    outline-offset: 2px;
  }
  .gh {
    opacity: 0.4;
  }
  .lost {
    display: flex;
    flex-wrap: wrap;
    gap: var(--s3);
    margin-top: var(--s3);
  }
  .lost button {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 18px 12px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    font-size: var(--t-sm);
    text-align: left;
    cursor: pointer;
  }
  .lost button:hover {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .lost small {
    display: block;
  }
  .says {
    margin: 0 0 var(--s4);
    font-size: var(--t-sm);
    color: var(--t2);
  }
  .who {
    position: relative;
    margin-bottom: var(--s3);
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .who.keep {
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  .who a {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .who a b {
    display: block;
    margin-bottom: 4px;
  }
  .who em {
    position: absolute;
    top: var(--s4);
    right: var(--s4);
    font-style: normal;
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .who ul {
    margin: 12px 0 0;
    padding-left: 18px;
    color: var(--t2);
    line-height: 1.45;
  }
  .bs {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    margin-top: 12px;
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  .go {
    margin: var(--s4) 0;
  }
  .go .b {
    height: 36px;
    padding: 0 18px;
  }
  .b:disabled {
    opacity: 0.5;
    cursor: default;
  }
  @media (prefers-reduced-motion: no-preference) {
    .on .pl > :global(*) {
      animation: pop 0.4s var(--ease) backwards;
    }
  }
  @container sec (max-width: 480px) {
    .dl {
      grid-template-columns: minmax(0, 1fr);
      gap: var(--s4);
    }
    .kp {
      grid-template-columns: 76px auto;
      justify-items: start;
      column-gap: 14px;
      padding: 0;
      text-align: left;
    }
    .kt {
      grid-row: 1 / 3;
    }
    .kp b {
      align-self: end;
    }
    .cov .bar {
      flex-wrap: wrap;
      justify-content: start;
      gap: 6px;
    }
    .cov small {
      align-self: end;
      white-space: nowrap;
    }
    .part ul {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
  }
</style>
