<script lang="ts">
  // A clock with hands, the one way the console draws a time of day on a dial
  // (E-552). Small it is the set's clock icon on its disc, same size and line
  // as the icons beside it, only that its hands go. Big enough the disc is
  // the face, with the hours along the rim and a second hand in the look's
  // color, which ticks with a small spring and is left out where things
  // stand still.
  import { moves } from "../alive";
  import { offset } from "../../lib/zone";

  let { now, zone = "", size = 48 }: { /** The moment it shows; whoever uses it lets it run. */ now: number; /** Where it hangs; empty is UTC. */ zone?: string; size?: number } = $props();
  const big = $derived(size >= 64);
  const HALF = 12 * 3600;
  const there = $derived(Math.floor(now / 1000) + offset(zone, new Date(now)) * 60);
  // Counted on from the half day it started in, so no hand ever runs back past twelve.
  let from: number | undefined;
  const s = $derived(there - (from ??= Math.floor(there / HALF) * HALF));
</script>

<svg class:big viewBox="0 0 80 80" width={size} height={size} aria-hidden="true">
  <circle class="face" cx="40" cy="40" r="40" />
  {#if big}{#each { length: 12 } as _, i (i)}<path class="t" class:q={i % 3 === 0} d="M40 6.5v{i % 3 === 0 ? 5 : 3}" transform="rotate({i * 30} 40 40)" />{/each}{/if}
  {#if !big}<circle class="ring" cx="40" cy="40" r="15" />{/if}
  <path class="h" d="M40 40V{big ? 23 : 33.5}" style:rotate="{Math.floor(s / 60) / 2}deg" />
  <path class="m" d="M40 40V{big ? 15.5 : 30}" style:rotate="{Math.floor(s / 60) * 6}deg" />
  {#if big && moves()}<path class="s" d="M40 47V14" style:rotate="{s * 6}deg" />{/if}
  {#if big}<circle class="pin" cx="40" cy="40" r="2.6" />{/if}
</svg>

<style>
  svg {
    display: block;
    flex: none;
  }
  .face {
    fill: var(--surface);
  }
  path,
  .ring {
    fill: none;
    stroke: var(--ink);
    stroke-width: 2.5;
    stroke-linecap: round;
  }
  .h,
  .m,
  .s {
    transform-origin: 40px 40px;
  }
  .big .h {
    stroke-width: 3.5;
  }
  .big .m {
    stroke-width: 2.25;
  }
  .t {
    stroke: color-mix(in oklch, var(--ink) 26%, transparent);
    stroke-width: 1.5;
  }
  .t.q {
    stroke: color-mix(in oklch, var(--ink) 62%, transparent);
  }
  .s {
    stroke: var(--g2, var(--accent));
    stroke-width: 1.25;
  }
  .pin {
    fill: var(--g2, var(--accent));
    stroke: var(--surface);
    stroke-width: 1.25;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) :is(.h, .m, .s) {
      transition: rotate 0.32s cubic-bezier(0.3, 1.9, 0.5, 1);
    }
  }
</style>
