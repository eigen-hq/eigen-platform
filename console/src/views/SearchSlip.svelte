<script lang="ts">
  // The one choice of the knowledge search that waits for an admin (E-483),
  // as one row: no machine has the memory for its model, and a provider
  // could read the texts. Whatever they choose, it goes.
  import Icon from "../lib/ui/Icon.svelte";
  import Tile from "../lib/ui/Tile.svelte";

  let { provider }: { provider: string } = $props();
</script>

<a class="slip row" href="/knowledge#/search">
  <Tile icon="search" size={36} />
  <span class="txt">
    <strong>The search of your knowledge finds words only</strong>
    <small>To also find what means the same, something has to read the texts, and no machine has the memory to spare. {provider} could do it.</small>
  </span>
  <span class="go">Decide<Icon name="right" size={13} stroke={2} /></span>
</a>

<style>
  .slip {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 16px;
    padding: 18px 22px;
  }
  strong,
  small {
    display: block;
    overflow-wrap: anywhere;
  }
  strong {
    font-size: 15px;
    font-weight: 500;
    color: var(--color-ink);
  }
  small {
    margin-top: 2px;
    font-size: 13px;
    color: var(--color-text);
  }
  @media (max-width: 640px) {
    .slip {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .go {
      grid-column: 2;
    }
  }
</style>
