<script lang="ts">
  // The agents' way to the web (E-359): out of the cell through its own
  // search engine, and the switch at the wall. On, the line runs through;
  // off, it is cut there.
  import Switch from "../deploy/Switch.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";

  let { on, busy, onflip }: { on: boolean; busy: boolean; onflip: () => void } = $props();
</script>

{#snippet line(flows: boolean)}<svg class="ln" class:flows viewBox="0 0 100 2" preserveAspectRatio="none" aria-hidden="true"><line x1="0" x2="100" y1="1" y2="1" /></svg>{/snippet}

<div class="web" class:on>
  <div class="cell">
    <span class="n"><Mascot mood={on ? "happy" : "neutral"} size={56} /><small>Agents</small></span>
    {@render line(on)}
    <span class="n"><span class="i"><Icon name="search" size={24} /></span><small>Your own search</small></span>
    {@render line(on)}
  </div>
  <span class="sw"><Switch {on} disabled={busy} label="The agents may search the web through the cell's own search engine" {onflip} /></span>
  <span class="out">{@render line(on)}<span class="n"><span class="i"><Icon name="globe" size={28} /></span><small>Web</small></span></span>
</div>

<style>
  .web {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto minmax(0, 0.42fr);
    align-items: center;
    margin-top: var(--s5);
  }
  .cell {
    position: relative;
    display: grid;
    grid-template-columns: auto minmax(12px, 1fr) auto minmax(12px, 0.5fr);
    align-items: center;
    padding: 36px 0 28px 18px;
  }
  /* The wall has an opening, and the switch stands in it. */
  .cell::before {
    content: "";
    position: absolute;
    inset: 0;
    border-radius: var(--r-lg);
    box-shadow: inset 0 0 0 1.5px var(--ink);
    mask: linear-gradient(90deg, #000 calc(100% - 24px), transparent 0), linear-gradient(#000 calc(50% - 24px), transparent 0 calc(50% + 4px), #000 0);
  }
  .n {
    display: grid;
    justify-items: center;
    gap: 6px;
  }
  .i {
    width: 56px;
    height: 56px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--bg-page);
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  /* The lines run at the height of the icons, above the words. */
  .ln {
    width: 100%;
    height: 2px;
    margin-bottom: 22px;
    overflow: visible;
  }
  .ln line {
    stroke: var(--hl3);
    stroke-width: 2;
    stroke-dasharray: 2 6;
    vector-effect: non-scaling-stroke;
    transition: stroke var(--d2) var(--ease);
  }
  .ln.flows line {
    stroke: var(--ink);
    stroke-dasharray: 10 6;
  }
  .sw {
    z-index: 1;
    display: grid;
    margin: -22px 0 0 -18px;
  }
  .out {
    display: grid;
    grid-template-columns: minmax(12px, 1fr) auto;
    align-items: center;
    padding: 36px 0 28px;
    transition: opacity var(--d2) var(--ease);
  }
  .web:not(.on) .out {
    opacity: 0.35;
  }
  .out .i {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--hl3);
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .ln.flows line {
      animation: flow 0.9s linear infinite;
    }
  }
</style>
