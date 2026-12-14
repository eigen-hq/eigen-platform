<script lang="ts">
  // A quiet miniature of another view: the map (apps above, the services they
  // use below) or the knowledge graph. Decoration of a door, so hidden from
  // screen readers; the tile's words say where it leads.
  import { icons, type IconName } from "../icons";

  let {
    map,
    graph,
  }: {
    map?: { apps: string[]; services: IconName[]; links: [number, number][] };
    graph?: { nodes: { x: number; y: number; big: boolean }[]; edges: [number, number][] };
  } = $props();

  const fill = (hex: string) => (hex ? `color-mix(in oklch, ${hex} calc(var(--appsat, 1) * 100%), var(--app-mono))` : "var(--app-mono)");
  const step = $derived(map ? Math.min(24.5, 270 / Math.max(1, map.apps.length)) : 0);
  const ax = (i: number) => 15 + 8 + i * step;
  const sx = (j: number) => 300 / 2 + (j - (map!.services.length - 1) / 2) * 44;
</script>

{#if map}
  <svg class="dmap" viewBox="0 0 300 150" preserveAspectRatio="xMidYMid meet" aria-hidden="true">
    {#each map.links as [a, s], k (k)}
      <path class="dl" d="M{ax(a)} 30 C{ax(a)} 74 {sx(s)} 74 {sx(s)} 112" />
    {/each}
    {#each map.apps as hex, i (i)}
      <rect x={ax(i) - 8} y="14" width="16" height="16" rx="4" style:fill={fill(hex)} />
    {/each}
    {#each map.services as s, j (j)}
      <rect class="ds" x={sx(j) - 15} y="112" width="30" height="24" rx="7" />
      <svg x={sx(j) - 7} y="117" width="14" height="14" viewBox="0 0 256 256"><path class="icn" d={icons[s]} /></svg>
    {/each}
  </svg>
{:else if graph}
  <svg class="dkg" viewBox="110 20 780 580" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
    {#each graph.edges as [a, b], k (k)}
      <line class="dl" x1={graph.nodes[a]!.x} y1={graph.nodes[a]!.y} x2={graph.nodes[b]!.x} y2={graph.nodes[b]!.y} />
    {/each}
    {#each graph.nodes as n, i (i)}
      <circle class="dn" cx={n.x} cy={n.y} r={n.big ? 17 : 8} class:big={n.big} />
    {/each}
  </svg>
{/if}

<style>
  svg {
    display: block;
    width: 100%;
    height: 100%;
    max-height: 148px;
  }
  .dl {
    stroke: var(--ink);
    opacity: 0.16;
    fill: none;
    vector-effect: non-scaling-stroke;
    stroke-width: 1;
    transition: opacity var(--d1) var(--ease);
  }
  :global(.door:hover) .dl {
    opacity: 0.34;
  }
  :global(:root[data-lv]) :global(.door:hover) .dl {
    stroke-dasharray: 4 4;
    animation: flow 1.6s linear infinite;
  }
  .dn {
    fill: color-mix(in oklch, var(--ink) 38%, var(--surface));
  }
  .dn.big {
    fill: var(--accent);
    opacity: 0.8;
  }
  .ds {
    fill: var(--bg-page);
  }
  .icn {
    fill: var(--ink);
  }
  :global(:root[data-lv]) :global(.door:hover) .big {
    transform-box: fill-box;
    transform-origin: center;
    animation: breathe 1.4s ease-in-out infinite alternate;
  }
</style>
