<script lang="ts">
  // Where everything lies twice (E-552, E-565): the cell with its apps on
  // the left, every place that holds a copy on the right, joined by the
  // way the copy takes. The line runs while a copy is on its way, breaks
  // where one is missing. A solid edge stands with the company, a dashed
  // one outside.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";

  export type Spot = { key: string; icon: IconName; title: string; note: string; tag: string; state: "ok" | "copying" | "behind" | "failed"; local?: boolean; onpick?: () => void };
  let { apps, places, onadd, onapp }: { apps: { name: string; title: string; mark?: Mark; need?: boolean; /** Its data lies on two machines. */ twice?: boolean }[]; places: Spot[]; /** For an admin: one more place. */ onadd?: () => void; onapp: (name: string) => void } = $props();

  // Rows of equal height, the free place included, so each line meets its place in the middle.
  const rows = $derived(places.length + (onadd || !places.length ? 1 : 0));
  const y = (i: number) => ((i + 0.5) / rows) * 100;
</script>

<div class="cp" style:--rows={rows}>
  <div class="cell">
    <span class="ct1"><b>Your cell</b></span>
    <div class="logos">
      {#each apps.slice(0, 20) as a, i (a.name)}<button type="button" style:--k={i} onclick={() => onapp(a.name)} class:twice={a.twice} title={a.twice ? `${a.title}, kept twice, on two machines` : a.title} aria-label="{a.title}{a.need ? ': not backed up' : ''}{a.twice ? ', kept twice, on two machines' : ''}"><AppIcon title={a.title} mark={a.mark} size={32} state={a.need ? "need" : ""} /></button>{/each}
      {#if apps.length > 20}<em>+{apps.length - 20}</em>{/if}
    </div>
  </div>
  <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
    {#each places as p, i (p.key)}<path class={p.state} d="M0 50C55 50 45 {y(i)} 100 {y(i)}" pathLength={p.state === "ok" ? 1 : undefined} style:--i={i} vector-effect="non-scaling-stroke" />{/each}
    {#if !places.length}<path class="none" d="M0 50H100" vector-effect="non-scaling-stroke" />{/if}
  </svg>
  <div class="spots">
    {#each places as p, i (p.key)}
      <button type="button" class="sp {p.state}" class:local={p.local} style:--i={i} onclick={p.onpick} aria-label="{p.title}: {p.tag}. {p.note}" title={p.note}>
        <span class="mt neu"><Icon name={p.icon} /></span>
        <span class="nm"><b>{p.title}</b></span>
        <span class="tg">{#if p.state === "ok"}<Icon name="lock" size={12} />{/if}<Icon name={p.state === "ok" ? "check" : p.state === "copying" ? "up" : "warn"} size={14} />{p.tag}</span>
      </button>
    {/each}
    {#if onadd}
      <button type="button" class="sp free" onclick={onadd}><span class="mt neu"><Icon name="plus" /></span><span class="nm"><b>{places.length ? "Add a place" : "Choose a place"}</b>{#if !places.length}<small>so a lost machine does not take the data with it</small>{/if}</span></button>
    {:else if !places.length}
      <div class="sp free"><span class="nm"><b>No place yet</b><small>An admin chooses one</small></span></div>
    {/if}
  </div>
</div>

<style>
  .cp {
    display: grid;
    grid-template-columns: minmax(0, 1.05fr) clamp(40px, 12cqw, 120px) minmax(0, 1fr);
    align-items: stretch;
  }
  .cell {
    align-self: center;
    display: grid;
    gap: var(--s4);
    padding: var(--s5);
    border-radius: var(--r-lg);
    box-shadow: inset 0 0 0 1.5px var(--ink);
    min-width: 0;
  }
  .ct1 b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .logos {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
  }
  .logos button {
    display: inline-flex;
    padding: 0;
    border: 0;
    border-radius: 8px;
    background: none;
    cursor: pointer;
    transition: transform var(--d2) var(--ease);
  }
  /* Kept twice: a second edge behind the logo. */
  .logos .twice {
    box-shadow: 4px -4px 0 -1px var(--surface), 4px -4px 0 0.5px var(--ink);
  }
  .logos button:hover {
    transform: translateY(-3px);
  }
  .logos em {
    font: 600 var(--t-cap) var(--font);
    color: var(--mute);
  }
  svg {
    width: 100%;
    height: 100%;
    min-height: 0;
    overflow: visible;
  }
  path {
    fill: none;
    stroke: color-mix(in oklch, var(--ink) 45%, transparent);
    stroke-width: 1.5;
  }
  path.copying {
    stroke: var(--ink);
    stroke-width: 2;
    stroke-dasharray: 4 4;
  }
  path.behind {
    stroke: var(--warn);
    stroke-dasharray: 3 5;
  }
  path.failed {
    stroke: var(--bad);
    stroke-dasharray: 3 5;
  }
  path.none {
    stroke: var(--hl3);
    stroke-dasharray: 3 5;
  }
  .spots {
    display: grid;
    grid-auto-rows: 1fr;
    gap: 10px;
    min-width: 0;
  }
  .sp {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    min-width: 0;
    min-height: 62px;
    padding: 12px 14px;
    border: 1.5px dashed var(--hl3) !important;
    border-radius: var(--r-lg);
    background: transparent;
    color: inherit;
    font: inherit;
    text-align: left;
    transition: background var(--d1) var(--ease), border-color var(--d1) var(--ease);
  }
  .sp.local {
    border: 1.5px solid var(--ink) !important;
  }
  .sp.failed {
    border-color: var(--bad) !important;
  }
  button.sp {
    cursor: pointer;
  }
  button.sp:hover {
    background: var(--tint-ink);
    border-color: var(--ink) !important;
  }
  .sp .mt {
    width: 32px;
    height: 32px;
  }
  .nm {
    min-width: 0;
  }
  .nm b {
    display: block;
    font-size: var(--t-body);
    font-weight: 600;
    line-height: 1.3;
    overflow-wrap: anywhere;
  }
  .nm small {
    display: block;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .tg {
    display: inline-flex;
    align-items: center;
    gap: 5px;
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .failed .tg {
    color: var(--bad);
    font-weight: 600;
  }
  .behind .tg {
    color: var(--warn);
  }
  .free {
    background: transparent;
    color: var(--t2);
  }
  @media (prefers-reduced-motion: no-preference) {
    path.ok {
      animation: draw 0.8s calc(0.25s + var(--i) * 0.12s) var(--ease) backwards;
    }
    path.copying {
      animation: flow 0.9s linear infinite;
    }
    .logos button {
      animation: pop 0.4s calc(0.05s + var(--k) * 30ms) var(--ease) backwards;
    }
    button.sp:not(.free) {
      animation: popin 0.4s calc(0.5s + var(--i) * 0.12s) var(--ease) backwards;
    }
  }
  @container sec (max-width: 640px) {
    .cp {
      grid-template-columns: minmax(0, 1fr);
      gap: 10px;
    }
    svg {
      display: none;
    }
    .spots {
      grid-auto-rows: auto;
    }
  }
</style>
