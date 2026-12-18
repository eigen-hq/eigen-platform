<script lang="ts">
  // What a model costs, folded under the budgets: each by its maker's logo
  // with its price per million tokens, filled from the release's list where
  // that knows it.
  import type { components } from "../../lib/api/schema";
  import { modelLogo } from "../../lib/aimodels";
  import { mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import { bare } from "./askers";
  import { prefilled, type Prices } from "./pricing";
  import { pretty } from "./words";

  let {
    open = $bindable(),
    currency = $bindable(),
    prices = $bindable(),
    filled = $bindable(),
    first,
    missing,
    list,
  }: {
    open: boolean;
    currency: string;
    prices: Prices;
    /** The ones the release's list filled in. */
    filled: string[];
    /** The model that answers first. */
    first: string;
    /** The ones a limit needs and that have none. */
    missing: string[];
    list?: components["schemas"]["ModelPriceList"]["prices"];
  } = $props();

  let another = $state("");
  function add() {
    const m = another.trim();
    if (m && !prices[m]) {
      prices[m] = { input: null, output: null };
      filled = [...filled, ...prefilled({ [m]: prices[m] }, currency, list)];
    }
    another = "";
  }
  const names = $derived(Object.keys(prices));
</script>

<section class="pr">
  <button type="button" class="h" aria-expanded={open} onclick={() => (open = !open)}>
    <span class="lg">{#each names.slice(0, 4) as m (m)}<AppIcon title={pretty(m)} mark={mark(modelLogo(bare(m)))} size={28} />{/each}</span>
    <span class="n"><b>What a model costs</b><small class:bad={missing.length > 0}>{missing.length ? `${missing.map(pretty).join(", ")} ${missing.length === 1 ? "needs" : "need"} a price` : `${names.length} ${names.length === 1 ? "model" : "models"}, per million tokens in ${currency.toUpperCase()}`}</small></span>
    <span class="ca" class:open><Icon name="caret" size={16} /></span>
  </button>
  {#if open}
    <div class="frm">
      {#each Object.entries(prices) as [m, p] (m)}
        <fieldset class:need={missing.includes(m)}>
          <legend class="vh">{pretty(m)}</legend>
          <AppIcon title={pretty(m)} mark={mark(modelLogo(bare(m)))} size={32} />
          <span class="n"><b>{pretty(m)}</b><small>{filled.includes(m) ? "from this release's price list; check it against your provider" : m === first ? "answers first" : m}</small></span>
          <label>What it reads<input type="number" min="0" step="0.001" bind:value={p.input} required={p.output != null} placeholder="?" /></label>
          <label>What it writes<input type="number" min="0" step="0.001" bind:value={p.output} required={p.input != null} placeholder="?" /></label>
        </fieldset>
      {/each}
      <div class="two end">
        <label>Another model<span class="add"><input bind:value={another} placeholder="as the provider names it" autocomplete="off" onkeydown={(e) => { if (e.key === "Enter") { e.preventDefault(); add(); } }} /><button type="button" class="b" onclick={add} disabled={!another.trim()}>Add</button></span><small>price it before the cell switches to it</small></label>
        <label>Currency<input bind:value={currency} required minlength="3" maxlength="3" autocomplete="off" /><small>of every amount and price here</small></label>
      </div>
    </div>
  {/if}
</section>

<style>
  .pr {
    margin-top: var(--s6);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .h {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    gap: 14px;
    align-items: center;
    width: 100%;
    padding: 14px 16px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .h:hover,
  .h:focus-visible {
    background: var(--tint-ink);
  }
  .lg {
    display: flex;
  }
  .lg > :global(* + *) {
    margin-left: -8px;
  }
  .n {
    display: grid;
    min-width: 0;
  }
  .n b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  small.bad {
    color: var(--bad);
  }
  .ca {
    display: grid;
    transition: rotate var(--d2) var(--ease);
  }
  .ca.open {
    rotate: 180deg;
  }
  .frm {
    padding: 0 16px 16px;
    gap: 0;
  }
  fieldset {
    grid-template-columns: 32px minmax(0, 1fr) 104px 104px;
    gap: 12px !important;
    align-items: center;
    padding: 12px 0 !important;
    border-top: 1px solid var(--hl) !important;
  }
  fieldset.need label {
    color: var(--bad);
  }
  .vh {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  .end {
    padding-top: 12px;
    border-top: 1px solid var(--hl);
  }
  .add {
    display: flex;
    gap: 6px;
    align-items: center;
  }
  .add .b {
    background: var(--surface);
  }
  @media (max-width: 720px) {
    fieldset {
      grid-template-columns: 32px minmax(0, 1fr) minmax(0, 1fr);
    }
    fieldset .n {
      grid-column: 2 / -1;
    }
    fieldset label:first-of-type {
      grid-column: 2;
    }
  }
</style>
