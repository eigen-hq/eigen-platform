<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  import type { IconName } from "../icons";
  /** One side's item: who gets in on the left, what leaves on the right. */
  export type GateNode = { id: string; label: string; sub: string; icon: IconName; mark?: Mark; warn?: boolean };
</script>

<script lang="ts">
  // The cell's edge as a picture (E-511, E-552): who gets in on the left,
  // the cell with its apps in the middle, what leaves on the right, a line
  // each across the edge. Amber marks what wants a look. Each item opens
  // its detail.
  import AppIcon from "../AppIcon.svelte";
  import Icon from "../Icon.svelte";

  let {
    inn,
    out,
    cell,
    apps,
    onpick,
  }: {
    inn: GateNode[];
    out: GateNode[];
    cell: { label: string; sub: string };
    apps: { title: string; mark?: Mark }[];
    onpick: (id: string) => void;
  } = $props();

  // A curve from each item's middle to the cell's: the items stack evenly.
  const curves = (n: GateNode[], left: boolean) =>
    n.map((x, i) => {
      const y = ((i + 0.5) / n.length) * 100;
      return { d: left ? `M0 ${y}C55 ${y} 45 50 100 50` : `M0 50C55 50 45 ${y} 100 ${y}`, warn: !!x.warn };
    });
</script>

{#snippet node(x: GateNode)}
  <button type="button" class="g-n" class:warn={x.warn} onclick={() => onpick(x.id)} aria-label="{x.label}: {x.sub}. Open details">
    {#if x.mark}<AppIcon title={x.label} mark={x.mark} size={32} />{:else}<span class="mt neu"><Icon name={x.icon} size={17} /></span>{/if}
    <span class="nm">{x.label}{#if x.sub}<small>{x.sub}</small>{/if}</span>
    {#if x.warn}<i class="wd" title="Wants a look"></i>{/if}
  </button>
{/snippet}

<div class="gate">
  <span class="cap2 c1">Who gets in</span><span class="cap2 c5">What leaves</span>
  <div class="g-l">{#each inn as x (x.id)}{@render node(x)}{:else}<span class="g-0">Nobody yet</span>{/each}</div>
  <svg class="s2" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">{#each curves(inn, true) as c, i (i)}<path d={c.d} class:warn={c.warn} vector-effect="non-scaling-stroke" />{/each}</svg>
  <div class="g-c">
    <span class="nm">{cell.label}<small>{cell.sub}</small></span>
    {#if apps.length}<span class="g-a">{#each apps.slice(0, 12) as a, i (i)}<AppIcon title={a.title} mark={a.mark} size={24} />{/each}{#if apps.length > 12}<small>+{apps.length - 12}</small>{/if}</span>{/if}
  </div>
  <svg class="s4" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">{#each curves(out, false) as c, i (i)}<path d={c.d} class:warn={c.warn} vector-effect="non-scaling-stroke" />{/each}</svg>
  <div class="g-r">{#each out as x (x.id)}{@render node(x)}{:else}<span class="g-0">Nothing leaves</span>{/each}</div>
</div>

<style>
  .gate {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 44px minmax(0, 0.8fr) 44px minmax(0, 1fr);
    grid-template-rows: auto 1fr;
    gap: 6px 0;
    margin-top: var(--s4);
  }
  .c1 {
    grid-column: 1;
  }
  .c5 {
    grid-column: 5;
    padding-left: 6px;
  }
  .g-l,
  .g-r {
    grid-row: 2;
    display: grid;
    gap: 6px;
    align-content: center;
  }
  .g-l {
    grid-column: 1;
  }
  .g-r {
    grid-column: 5;
    padding: 6px;
    border-radius: var(--r-lg);
    border: 1.5px dashed var(--hl3);
  }
  svg {
    grid-row: 2;
    width: 100%;
    height: 100%;
    min-height: 0;
  }
  .s2 {
    grid-column: 2;
  }
  .s4 {
    grid-column: 4;
  }
  path {
    fill: none;
    stroke: var(--hl3);
    stroke-width: 1.5;
  }
  path.warn {
    stroke: var(--warn);
  }
  .g-c {
    grid-column: 3;
    grid-row: 2;
    align-self: center;
    display: grid;
    gap: 12px;
    padding: var(--s4);
    border-radius: var(--r-lg);
    border: 1.5px solid var(--ink);
    min-width: 0;
  }
  .g-a {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    align-items: center;
  }
  .g-a small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .g-n {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 10px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: inherit;
    font: inherit;
    font-size: var(--t-sm);
    text-align: left;
    min-width: 0;
    cursor: pointer;
    transition: box-shadow var(--d1) var(--ease);
  }
  .g-n:hover,
  .g-n:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
  }
  .g-n .mt {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    background: var(--surface);
    flex: none;
  }
  .nm {
    flex: 1;
    min-width: 0;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .nm small {
    display: block;
    font-weight: 400;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .wd {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--warn);
    flex: none;
  }
  .g-0 {
    font-size: var(--t-sm);
    color: var(--mute);
    padding: 8px;
  }
  /* Narrow: the three columns stack and the lines go. */
  @container sec (max-width: 640px) {
    .gate {
      grid-template-columns: minmax(0, 1fr);
      grid-template-rows: auto;
    }
    .c1,
    .c5,
    .g-l,
    .g-r,
    .g-c {
      grid-column: 1;
      grid-row: auto;
    }
    .c5 {
      padding-left: 0;
      margin-top: 8px;
    }
    svg {
      display: none;
    }
    .c1 {
      order: 1;
    }
    .g-l {
      order: 2;
    }
    .g-c {
      order: 3;
      margin-top: 8px;
    }
    .c5 {
      order: 4;
    }
    .g-r {
      order: 5;
    }
  }
</style>
