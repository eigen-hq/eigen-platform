<script lang="ts">
  // How long something lasts: how full it is today, the way it fills at the
  // pace measured, and the day it meets its limit. Flat when nothing grows.
  let { pct, until, label, tight = false }: { /** How full it is now, 0 to 100. */ pct: number; /** When it is full, in words; "" when it never is at this pace. */ until: string; /** The picture in words. */ label: string; tight?: boolean } = $props();
  const y = $derived(100 - Math.max(3, Math.min(97, pct)));
</script>

<div class="fc" class:tight role="img" aria-label={label}>
  <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
    <path class="now" d="M0 100V{y}H16V100Z" />
    <path class="then" d="M16 100V{y}L{until ? "88 0V100" : `100 ${y}V100`}Z" />
    <path class="way" d="M16 {y}L{until ? "88 0" : `100 ${y}`}" vector-effect="non-scaling-stroke" />
  </svg>
  <i class="dot" style:top="{y}%"></i>
  {#if until}<i class="end"></i>{/if}
  <span class="a"><b>{Math.round(pct)} %</b>today</span>
  {#if until}<span class="z"><b>full</b>{until}</span>{/if}
</div>

<style>
  .fc {
    position: relative;
    height: 150px;
    margin: var(--s5) 0 46px;
    border-top: 1.5px dashed var(--hl3);
    border-bottom: 1.5px solid color-mix(in oklch, var(--ink) 35%, transparent);
  }
  svg {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    overflow: visible;
  }
  path {
    fill: none;
  }
  .now {
    fill: var(--viz);
  }
  .then {
    fill: var(--hl);
  }
  .way {
    stroke: var(--ink);
    stroke-width: 2;
    stroke-dasharray: 5 5;
  }
  .dot,
  .end {
    position: absolute;
    left: 16%;
    width: 10px;
    height: 10px;
    margin: -5px 0 0 -5px;
    border-radius: 50%;
    background: var(--ink);
    box-shadow: 0 0 0 3px var(--surface);
  }
  .end {
    left: 88%;
    top: 0;
    background: var(--surface);
    box-shadow: inset 0 0 0 2px var(--ink);
  }
  .tight .end {
    box-shadow: inset 0 0 0 2px var(--bad);
  }
  span {
    position: absolute;
    top: calc(100% + 8px);
    display: grid;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .a {
    left: 0;
  }
  .z {
    right: 0;
    justify-items: end;
    white-space: nowrap;
  }
  b {
    font-size: var(--t-sm);
    color: var(--ink);
  }
  .tight .z b {
    color: var(--bad);
  }
  @media (prefers-reduced-motion: no-preference) {
    .now {
      transform-origin: 50% 100%;
      animation: growy 0.5s var(--ease) both;
    }
    .then,
    .way {
      animation: wipe 0.9s 0.35s var(--ease) both;
    }
    .dot {
      animation: pop 0.3s 0.4s var(--ease) both;
    }
    .end {
      animation: pop 0.3s 1.1s var(--ease) both;
    }
  }
</style>
