<script lang="ts">
  // Which apps people use, the most used first (E-1690): the app, how many
  // opened it and a bar as long as that, beside the others. An app hardly
  // anyone opens stands at the end with an almost empty bar.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";

  let { apps, label }: { apps: { title: string; mark?: Mark; n: number; /** How many may open it; without it the bars compare the apps. */ of?: number; low?: boolean; href: string; note: string }[]; label: string } = $props();
  const most = $derived(Math.max(1, ...apps.map((a) => a.n)));
</script>

<div class="ub" role="group" aria-label={label}>
  {#each apps as a, i (a.href)}
    <a href={a.href} class:low={a.low} aria-label="{a.title}: {a.note}" title={a.note} style:--i={i} style:--x={i / Math.max(1, apps.length - 1)}>
      <AppIcon title={a.title} mark={a.mark} size={32} />
      <b>{a.title}</b><span>{a.n}{#if a.of}<small>of {a.of}</small>{/if}</span>
      <i style:--w="{Math.min(1, a.n / Math.max(1, a.of ?? most)) * 100}%"></i>
    </a>
  {/each}
</div>

<style>
  .ub {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 250px), 1fr));
    gap: var(--s2) var(--s6);
    margin: var(--s4) -8px 0;
  }
  a {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) auto;
    align-items: end;
    gap: 5px 12px;
    padding: 8px;
    border-radius: var(--r-md);
    color: inherit;
    text-decoration: none;
    transition: background var(--d1) var(--ease);
  }
  a:hover {
    background: var(--tint-ink);
  }
  a > :global(:first-child) {
    grid-row: 1 / span 2;
    align-self: center;
  }
  b {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
  }
  span {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
    font-variant-numeric: tabular-nums;
  }
  small {
    margin-left: 0.3em;
    font-size: var(--t-cap);
    font-weight: 400;
    color: var(--mute);
  }
  i {
    grid-column: 2 / -1;
    height: 6px;
    border-radius: 3px;
    background: linear-gradient(var(--ink), var(--ink)) 0 0 / var(--w) 100% no-repeat, color-mix(in oklch, var(--ink) 9%, transparent);
    overflow: hidden;
  }
  :global(:root[data-lv]) i {
    background: linear-gradient(90deg, var(--g1), var(--g2)) 0 0 / var(--w) 100% no-repeat, color-mix(in oklch, var(--ink) 9%, transparent);
  }
  .low :is(span, b) {
    color: var(--t2);
  }
  :global(:root[data-lv]) .low i,
  .low i {
    background: linear-gradient(var(--mute), var(--mute)) 0 0 / var(--w) 100% no-repeat, color-mix(in oklch, var(--ink) 9%, transparent);
  }
</style>
