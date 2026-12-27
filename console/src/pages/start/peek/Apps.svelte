<script lang="ts">
  // Apps one click deeper (E-552): every app as on a phone, or as a table
  // with its state and version; then what people used most today.
  import { api, ApiError, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import type { Mark } from "../../../lib/logos";
  import { calls } from "../../../lib/apps";
  import { plural } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon, { STATE_LABEL } from "../../../ds/AppIcon.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import Swarm from "../../../ds/viz/Swarm.svelte";
  import { appBadge } from "../../../lib/home";
  import type { Data } from "../../start";

  type App = components["schemas"]["App"];
  let { d, admin, markOf }: { d: Data; admin: boolean; markOf: (a: App) => Mark | undefined } = $props();

  let view = $state<"grid" | "table">("grid");
  let today = $state<components["schemas"]["SignIns"]["today"] | null>(null);
  let failed = $state<unknown>(null);
  async function load() {
    try {
      today = must(await api.GET("/v0/sign-ins")).today;
      failed = null;
    } catch (e) {
      // Sign-ins are for admins and auditors; the rest shows without them.
      if (!(e instanceof ApiError && e.problem.code === "forbidden")) failed = e;
    }
  }
  $effect(() => void load());

  const say = $derived(calls(d.apps));
  const name = (a: App) => say.short(a.name);
  /** Its product's name, where it goes by another. */
  const also = (a: App) => (a.title && a.title !== name(a) ? a.title : "");
  const states = $derived(d.apps.map((a) => ({ a, s: appBadge(a, d.tasks) })));
  const count = (s: string) => states.filter((x) => x.s === s).length;
  const top = $derived(
    (today ?? [])
      .filter((x) => x.people > 0)
      .sort((x, y) => y.people - x.people)
      .slice(0, 6)
      .flatMap((x) => {
        const a = d.apps.find((p) => p.name === x.app);
        return a ? [{ a, people: x.people }] : [];
      }),
  );
</script>

<div class="pkrow"><Seg bind:value={view} options={[["grid", "Grid"], ["table", "Table"]]} label="How to show the apps" /></div>
{#if view === "grid"}
  <div class="alist">
    {#each states as { a, s }, i (a.name)}
      <a class="it" href="/apps/{encodeURIComponent(a.name)}" style:--j={i}>
        <AppIcon title={name(a)} mark={markOf(a)} state={s} size={54} />
        <span>{name(a)}<small>{also(a)}</small></span>
      </a>
    {/each}
  </div>
{:else}
  <div class="ctab">
    {#each states as { a, s } (a.name)}
      <a class="r" href="/apps/{encodeURIComponent(a.name)}">
        <AppIcon title={name(a)} mark={markOf(a)} size={30} />
        <span class="nm">{name(a)}<small>{[also(a), a.runningVersion || a.version].filter(Boolean).join(" ")}</small></span>
        <span class="s {s}"><i></i>{STATE_LABEL[s]}</span>
      </a>
    {/each}
  </div>
{/if}
{#if failed}<Failure error={failed} doing="reading who used the apps today" onretry={load} />{/if}
{#if top.length}
  <div class="ptop">
    <span class="cap2">Used most today</span>
    <Swarm label="People who used each app today" apps={top.map((x) => ({ title: name(x.a), mark: markOf(x.a), n: x.people, low: false, href: `/apps/${encodeURIComponent(x.a.name)}`, note: `${plural(x.people, "person", "people")} today` }))} />
  </div>
{/if}
<div class="wf">
  <div class="st"><span>Running</span><b>{states.filter((x) => x.s === "" || x.s === "upd").length}</b></div>
  {#if count("work") || count("need")}<div class="st" class:bad={!!count("need")}><span>{count("need") ? "Need you" : "Being repaired"}</span><b>{count("need") || count("work")}</b></div>{/if}
  <div class="st"><span>Paused</span><b>{count("sleep")}</b></div>
  {#if count("new")}<div class="st"><span>Being set up</span><b>{count("new")}</b></div>{/if}
  {#if admin}<a class="lk" href="/catalog">Add an app ›</a>{/if}
</div>

<style>
  .pkrow {
    display: flex;
    justify-content: flex-end;
    margin-top: -4px;
  }
  .pkrow :global(.seg2) {
    background: var(--bg-page);
    padding: 2px;
    font-size: var(--t-cap);
  }
  .pkrow :global(.seg2 button) {
    padding: 6px 12px;
  }
  .alist {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(4.75rem, 1fr));
    gap: var(--s3) var(--s2);
  }
  .it {
    display: grid;
    justify-items: center;
    gap: 6px;
    text-align: center;
    font-size: var(--t-cap);
    line-height: 1.2;
    color: inherit;
    text-decoration: none;
    min-width: 0;
    animation: rise 0.3s var(--ease) both;
    animation-delay: calc(var(--j) * 18ms);
  }
  .it span {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .it small {
    display: block;
    color: var(--mute);
    font-size: var(--t-micro);
    min-height: 1.2em;
  }
  .it:hover span {
    color: var(--link);
  }
  .ctab {
    display: grid;
  }
  .r {
    display: grid;
    grid-template-columns: 30px minmax(0, 1fr) auto;
    gap: 4px 12px;
    align-items: center;
    padding: 8px 0;
    border-top: 1px solid var(--hl);
    font-size: var(--t-cap);
    color: inherit;
    text-decoration: none;
  }
  .r:first-child {
    border-top: 0;
  }
  .r:hover .nm {
    color: var(--link);
  }
  .nm small {
    display: block;
    color: var(--mute);
    font-size: var(--t-micro);
  }
  .s {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    white-space: nowrap;
  }
  .s i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ok);
  }
  .s.upd i {
    background: var(--accent);
  }
  .s.work i,
  .s.new i {
    background: var(--grad);
  }
  .s.need i {
    background: var(--bad);
  }
  .s.sleep i {
    background: var(--mute);
  }
  .ptop {
    display: grid;
    gap: 8px;
  }
</style>
