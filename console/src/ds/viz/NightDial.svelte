<script lang="ts">
  // A day as a ring of lights, midnight on top where the moon stands, noon
  // below at the sun (E-587): the hours the window is open are lit, and the
  // bright one is now. A slow light goes round the lit ones.
  import { theme } from "../../lib/theme/theme.svelte";
  import { CALM } from "../motion";
  import Icon from "../Icon.svelte";

  let { start, hours, now, label }: { start: number; hours: number; /** The hour now, in the same zone. */ now: number; label: string } = $props();
  // A light every twenty minutes.
  const N = 72, R = 51;
  const ring = $derived(
    Array.from({ length: N }, (_, i) => {
      const h = (i / N) * 24, a = (i / N) * 2 * Math.PI, into = (h - start + 24) % 24, on = into < hours || hours >= 24;
      return { x: 60 + R * Math.sin(a), y: 60 - R * Math.cos(a), on, k: into / hours };
    }),
  );
  const at = $derived({ x: 60 + R * Math.sin((now / 24) * 2 * Math.PI), y: 60 - R * Math.cos((now / 24) * 2 * Math.PI) });
</script>

<div class="nd" role="img" aria-label={label}>
  <svg viewBox="0 0 120 120" aria-hidden="true">
    {#each ring as p, i (i)}<circle class:on={p.on} cx={p.x.toFixed(2)} cy={p.y.toFixed(2)} r={p.on ? 2 : 1.2} style:fill={p.on && theme.level ? theme.ramp(p.k * CALM) : undefined} style:--k={p.on ? p.k.toFixed(2) : undefined} />{/each}
    <circle class="now" cx={at.x} cy={at.y} r="3.4" />
  </svg>
  <span class="s"><Icon name="moon" size={13} /></span>
  <span class="t"><b>{String(start).padStart(2, "0")}:00</b>for {hours} {hours === 1 ? "hour" : "hours"}</span>
  <span class="s"><Icon name="sun" size={13} /></span>
</div>

<style>
  .nd {
    position: relative;
    display: grid;
    align-content: space-between;
    justify-items: center;
    width: 168px;
    height: 168px;
    padding: 24px 0;
    flex: none;
  }
  svg {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    overflow: visible;
  }
  circle {
    fill: color-mix(in oklch, var(--ink) 24%, transparent);
  }
  .on {
    filter: drop-shadow(0 0 2.5px color-mix(in oklch, var(--g2) 80%, transparent));
  }
  :global(:root:not([data-lv])) .on {
    fill: var(--ink);
    filter: none;
  }
  .now {
    fill: var(--ink);
    stroke: color-mix(in oklch, var(--ink) 22%, transparent);
    stroke-width: 4;
  }
  .s {
    position: relative;
    line-height: 0;
    color: var(--mute);
  }
  .t {
    position: relative;
    display: grid;
    justify-items: center;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .t b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: -0.02em;
    line-height: 1.2;
    font-variant-numeric: tabular-nums;
    color: var(--ink);
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .on {
      animation: round 3.8s calc(var(--k) * 1.6s) ease-in-out infinite;
    }
  }
  @keyframes round {
    0%,
    45%,
    100% {
      opacity: 1;
    }
    22% {
      opacity: 0.4;
    }
  }
</style>
