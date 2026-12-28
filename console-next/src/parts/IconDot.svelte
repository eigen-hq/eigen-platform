<script lang="ts">
  // That something is there, on an icon's corner, as Eigen Office has it: a dot in one's own
  // color. Under the pointer or with the keyboard on its link (the one it lies in or follows)
  // it grows to its number, and is it all the time where one is (`open`). For the eye alone:
  // the link says it in words.
  import CountSign from "./CountSign.svelte";
  let { count, open = false, folded = false }: { count: number; open?: boolean; /** Only in the folded side bar: in the open one the number stands at the row's end. */ folded?: boolean } = $props();
</script>

{#if count}
  <span class={["dot font-mono text-xs font-medium tabular-nums", { open, folded }]} aria-hidden="true"><span class="number"><span class="flex justify-center px-1"><CountSign {count} /></span></span></span>
{/if}

<style>
  .dot {
    --ease: cubic-bezier(0.4, 0, 0.2, 1);
    position: absolute;
    z-index: 1;
    top: 0.125rem;
    left: 1.375rem;
    display: grid;
    grid-template-columns: 0fr;
    align-items: center;
    min-width: 0.5rem;
    height: 0.5rem;
    overflow: hidden;
    pointer-events: none;
    border-radius: 999px;
    color: var(--on-own);
    background: var(--own);
    transition:
      top var(--motion-ms) var(--ease),
      left var(--motion-ms) var(--ease),
      min-width var(--motion-ms) var(--ease),
      height var(--motion-ms) var(--ease),
      grid-template-columns var(--motion-ms) var(--ease),
      scale var(--fold-ms) var(--ease);
  }
  /* In a button, whose border it is placed within. */
  :global(a) > .dot {
    margin: -1px 0 0 -1px;
  }
  .number {
    min-width: 0;
    overflow: hidden;
    opacity: 0;
    transition: opacity var(--motion-ms) var(--ease);
  }
  /* It ends where the folded bar does (3rem), which cuts there. */
  .open,
  :global(a:is(:hover, :focus-visible)) > .dot,
  :global(a:is(:hover, :focus-visible)) ~ .dot {
    top: -0.25rem;
    left: 1.25rem;
    grid-template-columns: 1fr;
    min-width: 1.25rem;
    height: 1.25rem;
    & .number {
      opacity: 1;
    }
  }
  .folded {
    scale: 0;
  }
  /* Comes once the bar's edge has arrived. */
  :global([data-collapsible="icon"]) .folded {
    scale: 1;
    transition-delay: 0s, 0s, 0s, 0s, 0s, var(--fold-ms);
  }
</style>
