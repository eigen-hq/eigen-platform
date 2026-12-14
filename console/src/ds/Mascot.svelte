<script lang="ts">
  // The agent: the mark with a face. ring wraps it in the agent's gradient
  // (where it is busy or speaks); hover is the mood it shows under the pointer.
  import { animate, hop, type Mood } from "./mascot";
  let { mood = "neutral", hover, size = 24, ring = false, label }: { mood?: Mood; hover?: Mood; size?: number; ring?: boolean; label?: string } = $props();
  let over = $state(false);
  let svg = $state<SVGSVGElement>();
  const now = $derived<Mood>(over && hover ? hover : mood);
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<span class="m" class:ring style:--ms="{size}px" role={label ? "img" : undefined} aria-label={label} onpointerenter={() => (over = true)} onpointerleave={() => (over = false)} onclick={() => svg && hop(svg)}>
  <svg bind:this={svg} viewBox="0 0 160 160" aria-hidden="true" use:animate={() => now}>
    <g data-p="b"><rect data-p="el" /><rect data-p="er" /><g data-p="al"><rect data-p="sl" /></g><g data-p="ar"><rect data-p="sr" /></g></g>
  </svg>
</span>

<style>
  .m {
    display: inline-block;
    flex: none;
    width: var(--ms);
    height: var(--ms);
    color: var(--ink);
  }
  svg {
    display: block;
    width: 100%;
    height: 100%;
    fill: currentColor;
    overflow: visible;
  }
  .ring {
    border: 2px solid transparent;
    border-radius: 50%;
    padding: calc(var(--ms) * 0.14);
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, var(--grad) border-box;
  }
  :global(:root[data-lv]) .ring {
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, conic-gradient(from 200deg in oklch, var(--g1), var(--g2), var(--g3), var(--g4), var(--g1)) border-box;
  }
</style>
