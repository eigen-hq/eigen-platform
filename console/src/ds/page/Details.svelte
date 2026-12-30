<script lang="ts">
  // What only some want to read, one press away (E-1833): the same word and
  // the same place in every window.
  import type { Snippet } from "svelte";
  import { prefs } from "../../lib/prefs.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { label = "Details", open = $bindable(), children }: { /** Where "Details" would not say what comes. */ label?: string; open?: boolean; children: Snippet } = $props();
  // People who chose to see technical detail see it open.
  const shown = $derived(open ?? prefs.tech);
  const id = $props.id();
</script>

<div class="det" class:shown>
  <button type="button" aria-expanded={shown} aria-controls={id} onclick={() => (open = !shown)}>{label}<Icon name="caret" size={14} /></button>
  {#if shown}<div {id} class="in">{@render children()}</div>{/if}
</div>

<style>
  button {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: var(--h-b);
    margin-left: -12px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    font-weight: 500;
    color: var(--mute);
    cursor: pointer;
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  button:hover,
  .shown > button {
    color: var(--ink);
  }
  button:hover {
    background: var(--tint-ink);
  }
  button :global(svg) {
    transition: rotate var(--d2) var(--ease);
  }
  .shown > button :global(svg) {
    rotate: 180deg;
  }
  .in {
    padding-top: var(--s2);
  }
  @media (prefers-reduced-motion: no-preference) {
    .in {
      animation: fadein 0.25s var(--ease) both;
    }
  }
</style>
