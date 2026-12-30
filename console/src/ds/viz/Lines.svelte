<script lang="ts" module>
  import type { IconName } from "@cell/ui/icons";
  import type { Mark } from "../../lib/logos";
  export type Line = { key: string; title: string; mark?: Mark; /** A sign on the look's light instead of a logo. */ icon?: IconName; /** How full it is, 0 to 1: a little gauge instead of a logo. */ share?: number; /** Nobody measured it: an empty outline. */ unknown?: boolean; /** So many small ones together. */ few?: number; note?: string; value: string; warn?: boolean };
</script>

<script lang="ts">
  // What stands in a solid picture, as lines under it (E-1770): each opens
  // the same as its part, and pointing at one lifts the other.
  import type { Snippet } from "svelte";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { items, hot = $bindable(""), onpick, more }: { items: Line[]; hot?: string; onpick?: (key: string) => void; /** What else there is to say of one, under its line. */ more?: Snippet<[string]> } = $props();
</script>

{#snippet inside(x: Line)}
  {#if x.few}<i class="few" data-i="+{x.few}"></i>{:else if x.unknown}<i class="gau none"></i>{:else if x.share !== undefined}<i class="gau" class:warn={x.warn} style:--k={Math.max(0.06, Math.min(1, x.share))}></i>{:else if x.icon}<i class="sys"><Icon name={x.icon} size={14} /></i>{:else}<AppIcon title={x.title} mark={x.mark} size={24} />{/if}
  <span>{x.title}{#if x.note}<small>{x.note}</small>{/if}</span><b class:warn={x.warn}>{x.value}</b>
{/snippet}

<ul>
  {#each items as x (x.key)}
    <li>
      {#if onpick}<button type="button" class="r" onpointerenter={() => (hot = x.key)} onpointerleave={() => (hot = "")} onfocus={() => (hot = x.key)} onblur={() => (hot = "")} onclick={() => onpick(x.key)}>{@render inside(x)}</button>
      {:else}<div class="r">{@render inside(x)}</div>{/if}
      {@render more?.(x.key)}
    </li>
  {/each}
</ul>

<style>
  ul {
    list-style: none;
    margin: 6px -8px 0;
    padding: 0;
  }
  .r {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr) auto;
    align-items: center;
    gap: 10px;
    width: 100%;
    min-height: 36px;
    padding: 6px 8px;
    border-radius: var(--r-sm, 8px);
    background: none;
    text-align: left;
    font-size: var(--t-sm);
    transition: background var(--d1) var(--ease);
  }
  button.r:hover {
    background: var(--tint-ink);
  }
  span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  span small {
    margin-left: 6px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  b {
    font-weight: 500;
    color: var(--t2);
    font-variant-numeric: tabular-nums;
  }
  b.warn {
    color: var(--warn-ink);
  }
  i {
    display: grid;
    place-items: center;
    width: 24px;
    height: 24px;
    border-radius: 5.4px;
    font-size: 9px;
    font-style: normal;
    font-weight: 700;
  }
  .few {
    background: var(--app-mono);
    color: var(--white);
  }
  .gau {
    position: relative;
    overflow: hidden;
    background: color-mix(in oklch, var(--ink) 12%, transparent);
  }
  .gau::before {
    content: "";
    position: absolute;
    inset: 0;
    background: linear-gradient(120deg, var(--g1), var(--g2));
    clip-path: inset(calc(100% * (1 - var(--k))) 0 0);
  }
  .gau.warn::before {
    background: var(--warn);
  }
  .gau.none {
    background: none;
    border: 1.5px dashed var(--hl3);
  }
  .gau.none::before {
    content: none;
  }
  .sys {
    background: linear-gradient(120deg, var(--g1), var(--g2));
    color: var(--white);
  }
</style>
