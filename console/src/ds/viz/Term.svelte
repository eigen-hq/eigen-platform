<script lang="ts">
  // A term that runs out and renews (E-566): what it is, a bar of how much
  // of it is over, and when it ends.
  import Icon from "../Icon.svelte";
  import type { IconName } from "../icons";
  import Bar from "./Bar.svelte";

  let { icon, title, note, pct, end, bad = false }: { icon: IconName; title: string; note: string; pct: number; end: string; bad?: boolean } = $props();
</script>

<div class="trm">
  <span class="mt neu"><Icon name={icon} /></span>
  <span class="nm">{title}<small>{note}</small></span>
  <span class="b"><Bar {pct} {bad} label="{Math.round(pct)} percent of the term is over" /></span>
  <time>{end}</time>
</div>

<style>
  .trm {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) minmax(90px, 1.3fr) auto;
    gap: 12px;
    align-items: center;
    padding: 8px 0;
    font-size: var(--t-sm);
  }
  .trm + :global(.trm) {
    border-top: 1px solid var(--hl);
  }
  .mt {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
  }
  .nm {
    font-weight: 600;
    min-width: 0;
  }
  .nm small {
    display: block;
    font-weight: 400;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  time {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  @container sec (max-width: 520px) {
    .trm {
      grid-template-columns: 32px minmax(0, 1fr) auto;
    }
    .b {
      grid-column: 2 / -1;
      grid-row: 2;
    }
  }
</style>
