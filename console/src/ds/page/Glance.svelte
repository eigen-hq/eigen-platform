<script lang="ts">
  // What a window says before anyone reads (E-1833): a picture, a sentence,
  // what to press. Lines with a name and how it stands come below, and
  // everything else waits behind "Details". A window opened by somebody in a
  // hurry has no other place for text.
  import type { Snippet } from "svelte";
  import Details from "./Details.svelte";

  let { says, pic, acts, children, more, open = $bindable() }: { /** One or two short sentences: what it is about, and how it stands. */ says: string; pic?: Snippet; /** The button that settles it, and at most one beside it. */ acts?: Snippet; /** Lines: a name and its state. */ children?: Snippet; /** What only some want to read. */ more?: Snippet; open?: boolean } = $props();
</script>

<div class="gl">
  {@render pic?.()}
  <p>{says}</p>
  {#if acts}<div class="acts">{@render acts()}</div>{/if}
  {@render children?.()}
  {#if more}<Details bind:open>{@render more()}</Details>{/if}
</div>

<style>
  .gl {
    display: grid;
    gap: var(--s4);
    grid-template-columns: minmax(0, 1fr);
  }
  .gl > :global(*) {
    margin-block: 0;
  }
  p {
    max-width: 46ch;
    margin: 0;
    font-size: var(--t-lead);
    font-weight: 500;
    line-height: 1.4;
    text-wrap: pretty;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .acts :global(a.b) {
    text-decoration: none;
  }
  @media (max-width: 720px) {
    .acts > :global(.b) {
      flex: 1 1 auto;
      justify-content: center;
    }
  }
</style>
