<script lang="ts">
  // How many of the people who may open an app use it: a dot per person,
  // filled for who signed in within 30 days. Nothing is guessed: without a
  // number it says why there is none.
  import { dots, used, type Mapped } from "../capabilities";
  let { use }: { use: Mapped["use"] } = $props();
  const d = $derived(dots(use));
</script>

<span class="use">
  {#if use.signedIn !== undefined && d.all}
    <span class="dots" aria-hidden="true">{#each { length: d.all } as _, i (i)}<i class:on={i < d.on}></i>{/each}</span>
  {/if}
  <span>{used(use)}{#if d.each > 1 && use.signedIn !== undefined}<span class="each">, a dot is {d.each} people</span>{/if}</span>
</span>

<style>
  .use {
    display: grid;
    gap: 6px;
    font-size: 12.5px;
    line-height: 1.4;
    color: var(--color-text);
  }
  .dots {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    max-width: 260px;
  }
  i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1px var(--color-line-strong);
  }
  i.on {
    background: var(--color-ink);
    box-shadow: none;
  }
  .each {
    color: var(--color-muted);
  }
</style>
