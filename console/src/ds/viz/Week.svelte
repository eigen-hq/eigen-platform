<script lang="ts">
  // A week of changes: a dot each, the agents' in the gradient, people's in ink.
  let { days, label }: { days: { label: string; title: string; agents: number; people: number }[]; label: string } = $props();
  const id = `vw${Math.random().toString(36).slice(2, 8)}`;
  const top = $derived(Math.max(4, ...days.map((d) => d.agents + d.people)));
  const step = $derived(Math.min(9, 30 / top));
</script>

<svg class="vw" viewBox="0 0 196 56" preserveAspectRatio="xMinYMax meet" role="img" aria-label={label}>
  <defs><linearGradient {id} x1="0" y1="1" x2="1" y2="0"><stop offset="0" class="s1" /><stop offset=".34" class="s2" /><stop offset=".67" class="s3" /><stop offset="1" class="s4" /></linearGradient></defs>
  {#each days as d, i (i)}
    {@const x = 14 + i * 28}
    <g><title>{d.title}: {d.agents} by agents, {d.people} by people</title>
      {#each Array.from({ length: d.agents + d.people }) as _, j (j)}
        <circle cx={x} cy={38 - j * step} r={j < d.agents ? 2.9 : 3.6} class={j < d.agents ? "ag" : "hu"} style="--j:{i * 4 + j}{j < d.agents ? `;stroke:url(#${id})` : ''}" />
      {/each}
      <text {x} y="54" text-anchor="middle">{d.label}</text>
    </g>
  {/each}
</svg>

<style>
  .s1 { stop-color: var(--g1); }
  .s2 { stop-color: var(--g2); }
  .s3 { stop-color: var(--g3); }
  .s4 { stop-color: var(--g4); }
  .vw {
    height: 56px;
    width: 100%;
    display: block;
    margin-bottom: -4px;
    overflow: visible;
  }
  text {
    font-size: 9px;
    fill: var(--mute);
    font-family: inherit;
  }
  .hu {
    fill: var(--ink);
  }
  .ag {
    fill: none;
    stroke-width: 1.8;
  }
  circle {
    transform-box: fill-box;
    transform-origin: center;
    animation: pop 0.4s calc(0.3s + var(--j, 0) * 22ms) var(--ease) both;
  }
</style>
