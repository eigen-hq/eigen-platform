<script lang="ts">
  // Which of the cell's agents may do something: one chip each with its
  // face, and one for all of them ("*" to the API).
  import { api, must } from "../../lib/api/client";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { cap } from "./words";

  let { value = $bindable(), label }: { value: string[]; label: string } = $props();

  let names = $state<string[]>([]);
  let failed = $state(false);
  async function load() {
    try {
      names = must(await api.GET("/v0/agents")).map((a) => a.name);
      failed = false;
    } catch {
      failed = true; // Said below, with a way to try again.
    }
  }
  $effect(() => {
    load();
  });
  // One that is chosen but gone stays, so it can be taken out.
  const all = $derived([...new Set([...names, ...value.filter((n) => n !== "*")])]);
  const every = $derived(value.includes("*"));
  // With every agent in, a tap on one takes out just that one.
  const flip = (n: string) => (value = every ? all.filter((x) => x !== n) : value.includes(n) ? value.filter((x) => x !== n) : [...value, n]);
</script>

<div class="fl">
  <span>{label}</span>
  <div class="ps" role="group" aria-label={label}>
    <button type="button" class:on={every} aria-pressed={every} onclick={() => (value = every ? [] : ["*"])}>Every agent</button>
    {#each all as n (n)}
      {@const on = every || value.includes(n)}
      <button type="button" class:on aria-pressed={on} onclick={() => flip(n)}><Mascot mood="neutral" size={20} />{cap(n)}</button>
    {/each}
  </div>
  {#if failed}<small>I could not read your agents. <button type="button" class="lk" onclick={load}>Try again</button></small>{/if}
</div>

<style>
  .ps {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .ps button {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 36px;
    padding: 0 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--mute);
    font: inherit;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  .ps button.on {
    color: var(--ink);
    font-weight: 600;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .ps button:focus-visible {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  .lk {
    border: 0;
    padding: 0;
    background: none;
    font: inherit;
    cursor: pointer;
  }
</style>
