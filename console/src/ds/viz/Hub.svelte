<script lang="ts">
  // One thing in the middle and what it connects to around it, two on each
  // side: what every new app gets from the cell.
  import Icon from "../Icon.svelte";
  import type { IconName } from "../icons";

  let { center, nodes }: { center: string; nodes: [Node, Node, Node, Node] } = $props();
  type Node = { icon: IconName; title: string; note: string };
</script>

{#snippet node(n: Node)}
  <div class="n"><span class="mt neu"><Icon name={n.icon} /></span><b>{n.title}</b><small>{n.note}</small></div>
{/snippet}

<div class="hub">
  <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true"><path d="M50 50 16 22M50 50 16 78M50 50 84 22M50 50 84 78" vector-effect="non-scaling-stroke" /></svg>
  <div class="c">{@render node(nodes[0])}{@render node(nodes[1])}</div>
  <div class="m"><span class="mt neu"><Icon name="plus" /></span><b>{center}</b></div>
  <div class="c">{@render node(nodes[2])}{@render node(nodes[3])}</div>
</div>

<style>
  .hub {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
    align-items: center;
    gap: var(--s3);
    margin-top: var(--s4);
  }
  svg {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    pointer-events: none;
  }
  path {
    fill: none;
    stroke: var(--line);
    stroke-width: 1.5;
  }
  .c {
    display: grid;
    gap: var(--s3);
    position: relative;
  }
  .n,
  .m {
    position: relative;
    display: grid;
    justify-items: start;
    gap: 2px;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
  }
  .m {
    justify-items: center;
    background: var(--surface);
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
  .n .mt,
  .m .mt {
    width: 28px;
    height: 28px;
    margin-bottom: 4px;
  }
  small {
    color: var(--mute);
    font-size: var(--t-cap);
    line-height: 1.35;
  }
  @container sec (max-width: 420px) {
    .hub {
      grid-template-columns: minmax(0, 1fr);
    }
    svg {
      display: none;
    }
  }
</style>
