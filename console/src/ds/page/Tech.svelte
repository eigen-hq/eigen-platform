<script lang="ts">
  // "For technicians" (E-552): the technical facts of a thing, one click
  // deeper. People who chose to see technical detail see them open.
  import { prefs } from "../../lib/prefs.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { cells, onshow }: { cells: [string, string][]; /** Told when they open and close, for what a page shows beside them. */ onshow?: (shown: boolean) => void } = $props();
  let open = $state<boolean>();
  const shown = $derived(open ?? prefs.tech);
  $effect(() => onshow?.(shown));
</script>

<div class="tech" class:shown>
  <button type="button" aria-expanded={shown} onclick={() => (open = !shown)}><Icon name="tools" size={15} />{shown ? "Hide technical detail" : "Show for technicians"}</button>
  {#if shown}
    <div class="ap-t">
      {#each cells as [l, v] (l)}<div><span>{l}</span><b>{v}</b></div>{/each}
    </div>
  {/if}
</div>

<style>
  .tech {
    margin-top: var(--s4);
  }
  button {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: var(--h-b);
    padding: 0 12px;
    margin-left: -12px;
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
  .shown button {
    color: var(--ink);
  }
  button:hover {
    background: var(--tint-ink);
  }
</style>
