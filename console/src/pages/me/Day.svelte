<script lang="ts">
  // A day with its quiet hours (E-555, E-506): the sun and the moon over
  // it, and two handles to pull the quiet hours by. The arrow keys move a
  // handle too.
  import { hh, quiet } from "../../lib/soul";
  import Icon from "../../ds/Icon.svelte";

  let {
    from = $bindable(),
    until = $bindable(),
    now,
    step = 1,
    small = false,
    ondone,
  }: {
    /** Hours of the day, 20.5 for half past eight. */
    from: number;
    until: number;
    /** The hour it is, as a line. */
    now?: number;
    step?: number;
    small?: boolean;
    /** A handle was let go. */
    ondone?: () => void;
  } = $props();
  const calm = $derived(quiet(from, until));
  // A handle stays in the hand while it passes the other one.
  let held = $state(false);
  const pc = (h: number) => `${((h / 24) * 100).toFixed(2)}%`;
</script>

{#snippet handle(label: string, h: number, set: (h: number) => void)}
  <input type="range" min="0" max={24 - step} {step} aria-label={label} aria-valuetext={hh(h)} value={h} oninput={(e) => ((held = true), set(+e.currentTarget.value))} onchange={() => ((held = false), ondone?.())} />
  <span class="h" style:left={pc(h)} aria-hidden="true"><b>{hh(h)}</b></span>
{/snippet}

<div class="day" class:small style:--last={24 - step}>
  <div class="sky">
    {#each calm as [a, b] (a)}<i class="q" style:left={pc(a)} style:width={pc(b - a)}></i>{/each}
    <span class="s sun" class:dim={calm.some(([a, b]) => a <= 12 && b > 12)}><Icon name="sun" size={small ? 15 : 18} /></span>
    <span class="s m1"><Icon name="moon" size={small ? 13 : 15} /></span>
    {#if now !== undefined}<i class="n" style:left={pc(now)} title="Now, {hh(now)}"></i>{/if}
    {#if calm.length || held}
      {@render handle("Quiet from", from, (h) => (from = h))}
      {@render handle("Until", until, (h) => (until = h))}
    {/if}
  </div>
  <div class="x" aria-hidden="true">{#each [0, 6, 12, 18, 24] as h (h)}<span style:left={pc(h)}>{h}</span>{/each}</div>
</div>

<style>
  .day {
    --h: 72px;
    padding-top: 34px;
  }
  .small {
    --h: 44px;
    padding-top: 30px;
  }
  .sky {
    position: relative;
    height: var(--h);
    border-radius: var(--r-md);
    background: var(--ink);
    color: var(--bg-page);
  }
  .sky > i {
    position: absolute;
    top: 0;
    bottom: 0;
  }
  .q {
    background: repeating-linear-gradient(135deg, var(--hl3) 0 1.5px, transparent 1.5px 7px), var(--bg-page);
  }
  .q:first-child {
    border-radius: var(--r-md) 0 0 var(--r-md);
  }
  .s {
    position: absolute;
    top: 50%;
    translate: -50% -50%;
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
  }
  .sun {
    left: 52%;
  }
  .sun.dim {
    color: var(--mute);
  }
  .m1 {
    left: 8%;
    background: var(--ink);
  }
  .n {
    width: 3px;
    margin-left: -1.5px;
    border-radius: var(--r-2);
    background: var(--accent);
    box-shadow: 0 0 0 1.5px var(--surface);
  }
  /* The hours sit at their place on the bar of 24, whose last one is the next day. */
  input {
    position: absolute;
    left: -14px;
    top: -6px;
    width: calc(100% * var(--last) / 24 + 28px);
    height: calc(var(--h) + 12px);
    margin: 0;
    opacity: 0;
    pointer-events: none;
    appearance: none;
  }
  input::-webkit-slider-thumb {
    appearance: none;
    width: 28px;
    height: calc(var(--h) + 12px);
    pointer-events: auto;
    cursor: ew-resize;
  }
  input::-moz-range-thumb {
    width: 28px;
    height: calc(var(--h) + 12px);
    pointer-events: auto;
    cursor: ew-resize;
  }
  .h {
    position: absolute;
    top: -6px;
    bottom: -6px;
    width: 8px;
    margin-left: -4px;
    border-radius: 4px;
    background: var(--ink);
    box-shadow: 0 0 0 3px var(--surface);
    pointer-events: none;
    transition: scale var(--d1) var(--ease);
  }
  .h b::before {
    content: "\2039";
    margin-right: 5px;
    color: var(--mute);
  }
  .h b::after {
    content: "\203A";
    margin-left: 5px;
    color: var(--mute);
  }
  .h b {
    white-space: nowrap;
    position: absolute;
    bottom: calc(100% + 6px);
    left: 50%;
    translate: -50% 0;
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--ink);
    font-variant-numeric: tabular-nums;
  }
  input:hover + .h,
  input:active + .h {
    scale: 1.15 1;
  }
  input:focus-visible + .h {
    outline: 2px solid var(--focus);
    outline-offset: 4px;
  }
  .x {
    position: relative;
    height: 16px;
    margin-top: 12px;
    font-size: var(--t-micro);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  .x span {
    position: absolute;
    translate: -50% 0;
  }
  .x span:first-child {
    translate: 0 0;
  }
  .x span:last-child {
    translate: -100% 0;
  }
</style>
