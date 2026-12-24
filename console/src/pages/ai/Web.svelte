<script lang="ts">
  // The agents' way to the web (E-359): out of the cell through its own
  // search engine, and the switch at the wall. On, light runs through;
  // off, nothing moves and the way ends at the switch.
  import Switch from "../deploy/Switch.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Thread from "../../ds/viz/Thread.svelte";

  let { on, busy, onflip }: { on: boolean; busy: boolean; onflip: () => void } = $props();
</script>

{#snippet line(flows: boolean, out = false)}<span class="ln"><Thread state={flows ? "works" : "rest"} both dashed={out} /></span>{/snippet}

<div class="web" class:on>
  <div class="cell">
    <span class="n"><Mascot mood={on ? "happy" : "neutral"} size={56} /><small>Agents</small></span>
    {@render line(on)}
    <span class="n"><span class="i"><Icon name="search" size={24} /></span><small>Your own search</small></span>
    {@render line(on)}
  </div>
  <span class="sw"><Switch {on} disabled={busy} label="The agents may search the web through the cell's own search engine" {onflip} /></span>
  <span class="out">{@render line(on, true)}<span class="n"><span class="i"><Icon name="globe" size={28} /></span><small>Web</small></span></span>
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
    padding: 28px 0 20px 18px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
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
    background: var(--surface);
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  /* The lines run at the height of the icons, above the words. */
  .ln {
    display: flex;
    margin-bottom: 22px;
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
    padding: 28px 0 20px;
    transition: opacity var(--d2) var(--ease);
  }
  .web:not(.on) .out :is(.ln, .i) {
    opacity: 0.4;
  }
  .out .i {
    background: var(--bg-page);
  }
</style>
