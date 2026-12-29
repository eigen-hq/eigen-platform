<script lang="ts">
  // How many of those who may open an app do (E-1690): a ring around its
  // logo, closed when everybody comes, as people know it from their watch.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";

  let { apps, label }: { apps: { title: string; mark?: Mark; n: number; /** How many may open it; without it the rings compare the apps. */ of?: number; href: string; note: string }[]; label: string } = $props();
  const most = $derived(Math.max(1, ...apps.map((a) => a.n)));
  const R = 43, C = 2 * Math.PI * R;
  const uid = $props.id();
</script>

<svg class="defs" aria-hidden="true"><linearGradient id="{uid}-g" x1="0" y1="1" x2="1" y2="0"><stop class="a" /><stop class="b" offset="1" /></linearGradient></svg>
<div class="ur" role="group" aria-label={label}>
  {#each apps as a, i (a.href)}
    {@const part = Math.min(1, a.n / Math.max(1, a.of ?? most))}
    <a href={a.href} title={a.note} style:--i={i}>
      <span class="r">
        <svg viewBox="0 0 100 100" aria-hidden="true"><circle class="t" cx="50" cy="50" r={R} />{#if part}<circle class="glow" cx="50" cy="50" r={R} stroke="url(#{uid}-g)" stroke-dasharray="{part * C} {C}" /><circle class="v" cx="50" cy="50" r={R} stroke="url(#{uid}-g)" stroke-dasharray="{part * C} {C}" style:--c={part * C} />{/if}</svg>
        <AppIcon title={a.title} mark={a.mark} size={44} />
      </span>
      <b>{a.title}</b>{" "}<small>{#if a.of}{a.n} of {a.of}{:else}{a.n}{/if}</small>
    </a>
  {/each}
</div>

<style>
  .defs {
    position: absolute;
    width: 0;
    height: 0;
  }
  .a,
  .b {
    stop-color: var(--ink);
  }
  :global(:root[data-lv]) .a {
    stop-color: var(--g1);
  }
  :global(:root[data-lv]) .b {
    stop-color: var(--g2);
  }
  .ur {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(96px, 1fr));
    gap: var(--s5) var(--s2);
    margin-top: var(--s5);
  }
  a {
    display: grid;
    justify-items: center;
    gap: 2px;
    min-width: 0;
    color: inherit;
    text-align: center;
    text-decoration: none;
  }
  .r {
    position: relative;
    display: grid;
    place-items: center;
    width: 92px;
    aspect-ratio: 1;
    margin-bottom: 6px;
    transition: scale var(--d2) var(--ease);
  }
  a:hover .r {
    scale: 1.04;
  }
  .r svg {
    position: absolute;
    inset: 0;
    overflow: visible;
    rotate: -90deg;
  }
  circle {
    fill: none;
    stroke-width: 7;
    stroke-linecap: round;
  }
  .t {
    stroke: color-mix(in oklch, var(--ink) 8%, transparent);
  }
  .v {
    animation: run 0.9s calc(var(--i) * 40ms) var(--ease) backwards;
  }
  .glow {
    opacity: 0.35;
    filter: blur(4px);
  }
  b {
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  small {
    font-size: var(--t-cap);
    color: var(--t2);
    font-variant-numeric: tabular-nums;
  }
  @keyframes run {
    from {
      stroke-dasharray: 0 999;
    }
  }
</style>
