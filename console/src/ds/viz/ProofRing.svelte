<script lang="ts">
  // What the platform can prove (E-607) as one ring: a part each, drawn in
  // light where it is covered, orange where something waits to be fixed,
  // a faint dashed line where the platform records nothing yet. The parts
  // draw themselves in, and the one picked stands out;
  // the list beside the ring is what picks.
  import { theme } from "../../lib/theme/theme.svelte";

  type Part = { key: string; title: string; state: "covered" | "gaps" | "missing"; gaps: number };
  let { parts, picked = "", size = 200 }: { parts: Part[]; picked?: string; size?: number } = $props();

  // The gap holds the round ends of both arcs: 15 units wide at a radius of 78 take some 11 degrees.
  const C = 100, R = 78, GAP = 16;
  const point = (deg: number) => [C + R * Math.sin((deg * Math.PI) / 180), C - R * Math.cos((deg * Math.PI) / 180)];
  const arc = (i: number, n: number) => {
    const a = (i * 360) / n + GAP / 2, b = ((i + 1) * 360) / n - GAP / 2;
    const [x1, y1] = point(a), [x2, y2] = point(b);
    return `M ${x1!.toFixed(2)} ${y1!.toFixed(2)} A ${R} ${R} 0 ${b - a > 180 ? 1 : 0} 1 ${x2!.toFixed(2)} ${y2!.toFixed(2)}`;
  };
  const covered = $derived(parts.filter((p) => p.state === "covered").length);
  const said = $derived(`${covered} of ${parts.length} parts complete. ${parts.map((p) => `${p.title}: ${p.state === "covered" ? "complete" : p.state === "gaps" ? `${p.gaps} to fix` : "not recorded yet"}`).join(". ")}.`);
</script>

<svg class="ring" viewBox="0 0 200 200" width={size} height={size} role="img" aria-label={said}>
  <g aria-hidden="true">
    {#each parts as p, i (p.key)}
      <path
        d={arc(i, parts.length)}
        pathLength="100"
        class="arc {p.state}"
        class:on={picked === p.key}
        style:--i={i}
        style:stroke={p.state === "covered" ? (theme.level ? theme.ramp((0.45 * i) / Math.max(1, parts.length - 1)) : "var(--ok)") : undefined}
      />
    {/each}
  </g>
  <text class="n" x="100" y="102" text-anchor="middle" aria-hidden="true">{covered}<tspan class="of" dx="2">/{parts.length}</tspan></text>
  <text class="cap" x="100" y="126" text-anchor="middle" aria-hidden="true">complete</text>
</svg>

<style>
  .ring {
    display: block;
    max-width: 100%;
    height: auto;
    overflow: visible;
  }
  .arc {
    fill: none;
    stroke-width: 15;
    stroke-linecap: round;
    stroke-dasharray: 100 100;
    stroke-dashoffset: 0;
    transition:
      stroke-width var(--d2) var(--spring, var(--ease)),
      opacity var(--d2) var(--ease);
    animation: draw 0.9s var(--ease) both;
    animation-delay: calc(var(--i) * 90ms);
  }
  .arc.gaps {
    stroke: var(--warn);
  }
  .arc.missing {
    stroke: var(--tint2);
    stroke-width: 6;
    stroke-dasharray: 2 4;
    animation: none;
  }
  .arc.on {
    stroke-width: 21;
  }
  .arc.missing.on {
    stroke-width: 9;
  }
  :global(:root[data-lv]) .arc.covered {
    filter: drop-shadow(0 0 5px color-mix(in oklab, currentColor 0%, transparent));
  }
  .n {
    font-size: 46px;
    font-weight: 700;
    letter-spacing: -0.03em;
    fill: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  .of {
    font-size: 22px;
    font-weight: 600;
    fill: var(--mute);
  }
  .cap {
    font-size: 12px;
    fill: var(--mute);
    letter-spacing: 0.06em;
    text-transform: uppercase;
  }
  @keyframes draw {
    from {
      stroke-dashoffset: 100;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .arc {
      animation: none;
      transition: none;
    }
  }
</style>
