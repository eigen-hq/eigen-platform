<script lang="ts">
  // Apps one click deeper (E-552): every app as on a phone, or as a table
  // with its state and version; then what people used most today.
  import { api, ApiError, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import type { Mark } from "../../../lib/logos";
  import { plural } from "../../../lib/text";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon, { STATE_LABEL } from "../../../ds/AppIcon.svelte";
  import Seg from "../../../ds/page/Seg.svelte";
  import { appBadge, type Data } from "../../start";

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

  const name = (a: App) => a.usedFor || a.title || a.name;
  const states = $derived(d.apps.map((a) => ({ a, s: appBadge(a, d.tasks) })));
  const count = (s: string) => states.filter((x) => x.s === s).length;
  const top = $derived(
    (today ?? [])
      .filter((x) => x.people > 0)
      .sort((x, y) => y.people - x.people)
      .slice(0, 3)
      .flatMap((x) => {
        const a = d.apps.find((p) => p.name === x.app);
        return a ? [{ a, people: x.people }] : [];
      }),
  );
  const most = $derived(Math.max(1, ...top.map((x) => x.people)));
  const hex = (a: App) => {
    const m = markOf(a);
    return m && "hex" in m ? `#${m.hex}` : "var(--ink)";
  };
</script>

<div class="pkrow"><Seg bind:value={view} options={[["grid", "Grid"], ["table", "Table"]]} label="How to show the apps" /></div>
{#if view === "grid"}
  <div class="alist">
    {#each states as { a, s }, i (a.name)}
      <a class="it" href="/apps/{encodeURIComponent(a.name)}" style:--j={i}>
        <AppIcon title={name(a)} mark={markOf(a)} state={s} size={54} />
        <span>{name(a)}<small>{a.usedFor && a.title ? a.title : ""}</small></span>
      </a>
    {/each}
  </div>
{:else}
  <div class="ctab">
    {#each states as { a, s } (a.name)}
      <a class="r" href="/apps/{encodeURIComponent(a.name)}">
        <AppIcon title={name(a)} mark={markOf(a)} size={30} />
        <span class="nm">{name(a)}<small>{[a.usedFor && a.title ? a.title : "", a.runningVersion || a.version].filter(Boolean).join(" ")}</small></span>
        <span class="s {s}"><i></i>{STATE_LABEL[s]}</span>
      </a>
    {/each}
  </div>
{/if}
{#if failed}<Failure error={failed} doing="reading who used the apps today" onretry={load} />{/if}
{#if top.length}
  <div class="ptop">
    <span class="cap2">Used most today</span>
    {#each top as x (x.a.name)}
      <div>
        <AppIcon title={name(x.a)} mark={markOf(x.a)} size={24} />
        <span>{name(x.a)}</span>
        <span class="bar"><i style:width="{Math.round((x.people / most) * 100)}%" style:background={hex(x.a)}></i></span>
        <span class="num">{plural(x.people, "person", "people")}</span>
      </div>
    {/each}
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
    grid-template-columns: repeat(auto-fill, minmax(76px, 1fr));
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
  .ptop > div {
    display: grid;
    grid-template-columns: 24px 110px minmax(0, 1fr) auto;
    gap: 8px;
    align-items: center;
    font-size: var(--t-cap);
  }
  .bar {
    height: 8px;
    border-radius: var(--r-xs);
    background: var(--bg-page);
    overflow: hidden;
  }
  .bar i {
    display: block;
    height: 100%;
    opacity: 0.85;
  }
  .num {
    font-size: var(--t-micro);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
    white-space: nowrap;
  }
</style>
