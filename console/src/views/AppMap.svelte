<script lang="ts">
  // What the company's apps are for, as one picture (E-464): first the jobs
  // two apps do, with what to keep and why, then every job and who does it.
  // A job opens what does it, how much it is used and what could; an app
  // opens its page or the box that corrects what it is for.
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { basis, question, used, type Capability, type CapabilityMap, type Mapped, type Overlap, type Purpose } from "../lib/capabilities";
  import { mb } from "../lib/container";
  import { follow } from "../lib/live";
  import { newest, STALE } from "../lib/newest";
  import { itemPath } from "../lib/route";
  import { plural } from "../lib/text";
  import Button from "../lib/ui/Button.svelte";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import Logo from "../lib/ui/Logo.svelte";
  import UseDots from "../lib/ui/UseDots.svelte";
  import Composer from "./Composer.svelte";
  import GuideHelp from "./GuideHelp.svelte";
  import JobBoard from "./JobBoard.svelte";
  import OverlapFigure from "./OverlapFigure.svelte";
  import PurposeEditor from "./PurposeEditor.svelte";

  let { onnavigate }: { onnavigate: (href: string) => void } = $props();
  let map = $state<CapabilityMap | null>(null);
  let catalog = $state<components["schemas"]["CatalogEntry"][]>([]);
  let apps = $state<components["schemas"]["App"][]>([]);
  let failed = $state("");
  let busy = $state(false);
  let jobId = $state("");
  let editing = $state("");

  const guard = newest();
  async function load() {
    try {
      const answer = await guard(Promise.all([api.GET("/v0/capabilities"), api.GET("/v0/catalog"), api.GET("/v0/apps")]));
      if (answer === STALE) return;
      map = must(answer[0]);
      catalog = must(answer[1]);
      apps = must(answer[2]);
      failed = "";
    } catch (e) {
      failed = e instanceof Error ? e.message : String(e);
    }
  }
  $effect(() => {
    load();
    let soon: ReturnType<typeof setTimeout> | undefined;
    const stop = follow(
      (signal) => api.GET("/v0/events", { parseAs: "stream", signal }),
      () => {
        clearTimeout(soon);
        soon = setTimeout(load, 1000);
      },
      () => {},
    );
    return () => {
      clearTimeout(soon);
      stop();
    };
  });

  // The app itself, for the logo its image stands for.
  const logo = (app: string) => apps.find((a) => a.name === app) ?? { name: app };
  const titleOf = (app: string) => map?.apps.find((a) => a.app === app)?.title ?? app;
  const jobTitle = (id: string) => map?.capabilities.find((c) => c.id === id)?.title ?? id;
  const doing = (id: string) => (map?.apps ?? []).filter((a) => a.capabilities.some((j) => j.capability === id));
  const covered = $derived((map?.capabilities ?? []).filter((c) => doing(c.id).length).length);
  // Nobody has said what these are for, or an admin said nothing of the list.
  const unsaid = $derived((map?.apps ?? []).filter((a) => !a.capabilities.length && !a.gaps.length));
  const gaps = $derived((map?.apps ?? []).flatMap((a) => a.gaps.map((g) => ({ a, g }))));
  const job = $derived<Capability | undefined>(map?.capabilities.find((c) => c.id === jobId));
  const on = $derived(job ? doing(job.id) : []);
  const overlap = $derived(job && map?.overlaps.find((o) => (o.capabilities as string[]).includes(job.id)));
  const could = $derived(job ? catalog.filter((e) => e.capabilities.some((j) => j.capability === job.id) && !on.some((a) => a.app === e.name)) : []);
  const edited = $derived(map?.apps.find((a) => a.app === editing));
  const file = (a: Mapped, id: string) => a.capabilities.find((j) => j.capability === id)?.file;

  async function ask(o: Overlap, other: Overlap["others"][number]) {
    busy = true;
    failed = "";
    try {
      const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", app: other.app, input: question(o, other, map!.apps, titleOf, jobTitle) } }));
      onnavigate(itemPath("/agents", t.name));
    } catch (e) {
      failed = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }
  function saved(_: Purpose) {
    editing = "";
    load();
  }
  const edit = (app: string) => {
    jobId = "";
    editing = app;
  };
</script>

<nav class="crumb" aria-label="Breadcrumb"><a href="/apps">Apps</a><span aria-hidden="true">/</span><span>What they do</span></nav>
<header class="page-head">
  <div>
    <h1>What your apps do</h1>
    <p>
      {#if map}
        {plural(map.apps.length, "app")} {map.apps.length === 1 ? "does" : "do"} {covered} of {map.capabilities.length} jobs a company may have.
        {map.overlaps.length ? `${plural(map.overlaps.length, "job is", "jobs are")} done more than once.` : "No job is done twice."}
      {:else}The jobs a company has, and which app does each.{/if}
    </p>
  </div>
  <GuideHelp slug="app-map" here="/map" admin />
</header>

{#if failed}<p class="fail" role="alert">{failed}</p>{/if}

{#if map}
  {#if map.overlaps.length}
    <section class="sec" aria-labelledby="h-twice">
      <div class="sec-head">
        <h2 id="h-twice">More than one app for the same job</h2>
        <span>Two places to look, two to back up. Nothing changes until you decide it.</span>
      </div>
      <div class="figs">
        {#each map.overlaps as o (o.capabilities.join())}
          <OverlapFigure overlap={o} apps={map.apps} {logo} {jobTitle} {busy} onask={ask} onjob={(id) => (jobId = id)} />
        {/each}
      </div>
    </section>
  {/if}

  <section class="sec" aria-labelledby="h-jobs">
    <div class="sec-head">
      <h2 id="h-jobs">Every job</h2>
      <span>Open one to see what does it, or what could</span>
    </div>
    <JobBoard {map} {logo} onjob={(id) => (jobId = id)} />
  </section>

  {#if unsaid.length || gaps.length}
    <section class="sec" aria-labelledby="h-off">
      <div class="sec-head"><h2 id="h-off">Not on the board</h2><span>So they are in no comparison</span></div>
      <ul class="list">
        {#each unsaid as a (a.app)}
          <li class="off">
            <Logo app={logo(a.app)} title={a.title} size={36} />
            <span class="who"><a href={itemPath("/apps", a.app)}>{a.title}</a><small>{a.basis === "person" ? `${basis(a)}: none of the jobs` : "Nobody has said what it is for yet"}</small></span>
            <Button kind="outline" size="sm" onclick={() => edit(a.app)}>Say what it is for</Button>
          </li>
        {/each}
        {#each gaps as { a, g } (a.app + g.what)}
          <li class="off">
            <Logo app={logo(a.app)} title={a.title} size={36} />
            <span class="who"><a href={itemPath("/apps", a.app)}>{a.title}</a><small>The list has no job for this: {g.what}{#if g.file}<span class="mono">{g.file}</span>{/if}</small></span>
            <Button kind="plain" size="sm" onclick={() => edit(a.app)}>Change its jobs</Button>
          </li>
        {/each}
      </ul>
    </section>
  {/if}
{:else if !failed}
  <p class="empty plain">Reading what your apps do</p>
{/if}

{#if job}
  <Drawer title={job.title} subtitle={job.says} onclose={() => (jobId = "")}>
    {#if on.length}
      <ul class="doers">
        {#each on as a (a.app)}
          {@const from = file(a, job.id)}
          <li>
            <Logo app={logo(a.app)} title={a.title} size={44} />
            <div>
              <p class="name"><a href={itemPath("/apps", a.app)}>{a.title}</a>{#if overlap}<span>{overlap.keep === a.app ? "Keep this one" : "Does the same job"}</span>{/if}</p>
              <UseDots use={a.use} />
              <p class="facts">{a.use.memory !== undefined ? `${mb(a.use.memory)} of memory now, ` : ""}{a.use.storage ? `${mb(a.use.storage)} of storage reserved` : "no storage of its own"}{a.use.open ? ", open without sign-in" : ""}</p>
              <p class="basis">{basis(a)}{#if from}<span class="mono">{from}</span>{/if}<button type="button" onclick={() => edit(a.app)}>Not right?</button></p>
            </div>
            {#if a.url}<Button kind="outline" size="sm" external href={a.url}>Open</Button>{/if}
          </li>
        {/each}
      </ul>
    {:else}
      <p class="none">No app of yours does this{job.cell ? " yet, but the cell helps" : ""}.</p>
    {/if}
    {#if job.cell}<p class="cell"><Icon name="cell" size={16} stroke={1.7} />{job.cell}</p>{/if}
    {#if could.length}
      <section aria-labelledby="h-could">
        <h3 id="h-could">{on.length ? "The catalog also has" : "From the catalog"}</h3>
        <ul class="could">
          {#each could as e (e.name)}
            <li><Logo app={{ name: e.name }} title={e.title} size={32} /><span><strong>{e.title}</strong><small>{e.description}</small></span></li>
          {/each}
        </ul>
        {#if !on.length}<Button kind="outline" size="sm" href="/catalog">To the catalog<Icon name="right" size={13} stroke={2} /></Button>{/if}
      </section>
    {/if}
    <Composer
      big={false}
      context={{ label: job.title, note: `Asked from the console's map of what the apps do, about the job "${job.title}" (${job.says}) ${on.length ? `Done by ${on.map((a) => `${a.title} (${used(a.use)})`).join(", ")}.` : "No app does it."}` }}
      suggestions={on.length > 1
        ? [{ text: `Which app should we use for ${job.title.toLowerCase()}?`, icon: "spark" }]
        : on.length
          ? []
          : [{ text: `Find us a good app for ${job.title.toLowerCase()}`, icon: "search" }]}
    />
  </Drawer>
{/if}
{#if edited && map}
  {#key edited.app}<PurposeEditor app={edited.app} title={edited.title} purpose={edited} {map} onclose={() => (editing = "")} onsaved={saved} />{/key}
{/if}

<style>
  .crumb {
    display: flex;
    gap: 8px;
    margin-bottom: 18px;
    font-size: 13px;
    color: var(--color-muted);
  }
  .crumb a:hover,
  .crumb span:last-child {
    color: var(--color-ink);
  }
  .figs {
    display: grid;
    gap: 20px;
  }
  .off {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 12px 20px;
  }
  .who {
    flex: 1;
    min-width: 0;
  }
  .who a,
  .who small {
    display: block;
  }
  .who a,
  .name a {
    font-weight: 500;
  }
  .who a:hover,
  .name a:hover {
    color: var(--color-agent-ink);
  }
  small {
    font-size: 12.5px;
    color: var(--color-text);
  }
  .who .mono,
  .basis .mono {
    margin-left: 8px;
    color: var(--color-muted);
  }
  .doers,
  .could {
    display: grid;
    gap: 22px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .doers li {
    display: flex;
    align-items: flex-start;
    gap: 14px;
  }
  .doers div {
    display: grid;
    flex: 1;
    gap: 6px;
    min-width: 0;
  }
  .doers p,
  .none,
  .cell {
    margin: 0;
  }
  .name {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 2px 10px;
    font-size: 16px;
  }
  .name span,
  .facts,
  .basis {
    font-size: 12.5px;
    color: var(--color-muted);
  }
  .basis button {
    margin-left: 8px;
    padding: 0;
    border: 0;
    background: none;
    color: var(--color-text);
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .basis button:hover {
    color: var(--color-ink);
  }
  .none {
    color: var(--color-text);
  }
  .cell {
    display: flex;
    gap: 10px;
    padding: 12px 14px;
    border-radius: var(--radius-box);
    background: var(--color-surface-2);
    font-size: 13.5px;
    color: var(--color-text);
  }
  .cell > :global(svg) {
    flex: none;
    margin-top: 2px;
  }
  h3 {
    margin: 0 0 12px;
    font-size: 15px;
    font-weight: 500;
  }
  .could {
    gap: 14px;
    margin-bottom: 14px;
  }
  .could li {
    display: flex;
    gap: 12px;
  }
  .could strong,
  .could small {
    display: block;
  }
  .could strong {
    font-size: 14px;
    font-weight: 500;
  }
  @media (max-width: 720px) {
    .off {
      flex-wrap: wrap;
      padding: 14px 16px;
    }
    .off .who {
      flex-basis: calc(100% - 60px);
    }
  }
</style>
