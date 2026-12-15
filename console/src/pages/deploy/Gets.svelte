<script lang="ts">
  // What an app gets with its install (E-222), as rows: what widens its
  // reach first, in the warning tone; an address and its ports one click
  // deeper (E-419).
  import type { grants } from "../../lib/change";
  import Icon from "../../ds/Icon.svelte";
  import Row from "../../ds/page/Row.svelte";
  import { ic } from "./words";

  let { items }: { items: ReturnType<typeof grants> } = $props();
  const sorted = $derived([...items.filter((g) => g.warn), ...items.filter((g) => !g.warn)]);
  let open = $state("");
</script>

{#each sorted as g (g.text)}
  <div class="gt" class:warn={g.warn}>
    <Row title={g.text} note={g.warn ? "Reaches past the sign-in" : ""}>
      {#snippet lead()}<span class="mt neu"><Icon name={ic(g.icon)} /></span>{/snippet}
      {#snippet trail()}{#if g.detail}<button class="lk" aria-expanded={open === g.text} onclick={() => (open = open === g.text ? "" : g.text)}>{open === g.text ? "Less" : "Details"}</button>{/if}{/snippet}
    </Row>
    {#if g.detail && open === g.text}
      <div class="ap-t">{#each g.detail as [k, v] (k)}<div><span>{k}</span><b>{v}</b></div>{/each}</div>
    {/if}
  </div>
{/each}

<style>
  .gt + .gt {
    border-top: 1px solid var(--hl);
  }
  .gt :global(.prow) {
    border: 0;
  }
  .warn :global(.mt.neu) {
    background: color-mix(in oklch, var(--bad) 14%, transparent);
    color: var(--bad);
  }
  .ap-t {
    margin: 0 0 var(--s2) 44px;
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
</style>
