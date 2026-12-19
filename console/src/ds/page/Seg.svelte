<script lang="ts" generics="T extends string">
  // A small switch between a few views or values (E-552). One that stands for a provider wears its logo.
  import { mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";
  let { value = $bindable(), options, label }: { value: T; options: [T, string, logo?: string][]; label: string } = $props();
</script>

<span class="seg2" role="group" aria-label={label}>
  {#each options as [v, t, logo] (v)}
    <button type="button" class:on={value === v} aria-pressed={value === v} onclick={() => (value = v)}>{#if logo}<AppIcon title={t} mark={mark([logo])} size={18} />{/if}{t}</button>
  {/each}
</span>

<style>
  button {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    border: 0;
    background: none;
    font: inherit;
    color: var(--mute);
    padding: 1px 8px;
    border-radius: var(--r-pill);
    cursor: pointer;
  }
  /* The picked one is filled with the ink, as the design's switches and tabs are. */
  button.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  :global(.dsec) button,
  :global(.dh) button {
    padding: 4px 12px;
    white-space: nowrap;
  }
</style>
