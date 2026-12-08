<script lang="ts">
  // What an app gets with a change (E-222), the same list wherever a person
  // approves: the slip and the deploy page. What widens its reach comes
  // first, in the warning tone; an address and its ports one click deeper
  // (E-419).
  import type { grants } from "../lib/change";
  import Icon from "../lib/ui/Icon.svelte";

  let { items }: { items: ReturnType<typeof grants> } = $props();
  const sorted = $derived([...items.filter((g) => g.warn), ...items.filter((g) => !g.warn)]);
</script>

<ul class="gets" aria-label="What the app gets">
  {#each sorted as g (g.text)}
    <li class:warn={g.warn}>
      {#if g.detail}
        <details class="more">
          <summary><Icon name={g.icon} size={13} stroke={2} /><span>{g.text}</span><span class="chev"><Icon name="down" size={12} stroke={2} /></span></summary>
          <dl>{#each g.detail as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}</dl>
        </details>
      {:else}
        <Icon name={g.icon} size={13} stroke={2} />{g.text}
      {/if}
    </li>
  {/each}
</ul>

<style>
  .gets {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
    gap: 6px 18px;
    margin: 0;
    padding: 0;
    list-style: none;
    font-size: 13px;
  }
  .gets li {
    display: flex;
    align-items: center;
    gap: 7px;
    color: var(--color-text);
  }
  .gets li.warn {
    color: var(--color-warn-text);
    font-weight: 500;
  }
  .more summary {
    display: flex;
    align-items: center;
    gap: 7px;
    list-style: none;
    cursor: pointer;
  }
  .more summary::-webkit-details-marker {
    display: none;
  }
  .more .chev {
    display: inline-flex;
    flex: none;
    transition: transform 0.15s;
  }
  .more[open] .chev {
    transform: rotate(180deg);
  }
  .more dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 2px 12px;
    margin: 6px 0 2px 20px;
    font-size: 12.5px;
    font-weight: 400;
    color: var(--color-muted);
  }
  .more dd {
    margin: 0;
    font-family: var(--font-mono);
    color: var(--color-text);
    overflow-wrap: anywhere;
  }
</style>
