<script lang="ts">
  // Layers of protection as nested arcs: full where the layer is complete.
  let { layers }: { layers: { label: string; done: boolean; note: string }[] } = $props();
  const id = `va${Math.random().toString(36).slice(2, 8)}`;
  const said = $derived(`${layers.length} layers of protection, ${layers.filter((l) => l.done).length} complete`);
</script>

<svg class="va" viewBox="0 0 124 62" role="img" aria-label={said}>
  <defs>
    <linearGradient {id} gradientUnits="userSpaceOnUse" x1="6" y1="0" x2="118" y2="0">
      {#each [0, 0.34, 0.67, 1] as o, i (i)}<stop offset={o} style="stop-color:var(--vz{i + 1},var(--viz))" />{/each}
    </linearGradient>
  </defs>
  {#each layers as l, i (l.label)}
    {@const r = 11 + i * (42 / Math.max(1, layers.length - 1))}
    <path d="M{62 - r} 59 A{r} {r} 0 0 1 {62 + r} 59" pathLength="1" class:open={!l.done} style:--j={i} style:stroke={l.done ? `url(#${id}) var(--viz)` : undefined}><title>{l.label}: {l.note}</title></path>
  {/each}
</svg>

<style>
  .va {
    height: 46px;
    width: 92px;
    display: block;
    overflow: visible;
  }
  path {
    fill: none;
    stroke: var(--viz);
    stroke-width: 5.5;
    stroke-linecap: round;
    animation: draw 0.9s calc(0.25s + var(--j, 0) * 70ms) var(--ease) both;
  }
  path.open {
    stroke: var(--warn);
  }
</style>
