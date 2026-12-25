<script lang="ts">
  // What a model costs, folded under the budgets: each by its maker's logo
  // with its price per million tokens, filled from the release's list where
  // that knows it. One nobody knows counts at a guess until it is typed
  // here, so nothing has to be (E-935).
  import type { components } from "../../lib/api/schema";
  import { modelLogo } from "../../lib/aimodels";
  import { LANG } from "../../lib/languages";
  import { mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { bare } from "./askers";
  import { convert, type Rates } from "../../lib/prices";
  import { guessed, prefilled, type Prices } from "./pricing";
  import { pretty } from "./words";

  let {
    open = $bindable(),
    currency = $bindable(),
    prices = $bindable(),
    filled = $bindable(),
    first,
    list,
    guess,
    at,
  }: {
    open: boolean;
    currency: string;
    prices: Prices;
    /** The ones the release's list filled in. */
    filled: string[];
    /** The model that answers first. */
    first: string;
    list?: components["schemas"]["ModelPriceList"];
    /** What one nobody knows counts at, in the currency at. */
    guess: { input: number; output: number };
    at: string;
  } = $props();

  let another = $state("");
  function add() {
    const m = another.trim();
    if (m && !prices[m]) {
      prices[m] = { input: null, output: null };
      filled = [...filled, ...prefilled({ [m]: prices[m] }, currency, list?.prices, list?.rates)];
    }
    another = "";
  }
  const names = $derived(Object.keys(prices));
  const unknown = $derived(guessed(prices));
  const rates = $derived<Rates>(list?.rates ?? { [currency]: 1 });
  const about = $derived.by(() => {
    const g = { x: { ...guess } };
    convert(g, at, currency, rates);
    return g.x;
  });
  function move(to: string) {
    convert(prices, currency, to, rates);
    currency = to;
  }
  const titleOf = (c: string) => new Intl.DisplayNames(LANG, { type: "currency" }).of(c) ?? c;
</script>

<section class="pr">
  <button type="button" class="h" aria-expanded={open} onclick={() => (open = !open)}>
    <span class="lg">{#each names.slice(0, 4) as m (m)}<AppIcon title={pretty(m)} mark={mark(modelLogo(bare(m)))} size={28} />{/each}</span>
    <span class="n"><b>What a model costs</b><small>{unknown.length ? `I guess the price of ${unknown.map(pretty).join(", ")}, rather high` : `${names.length} ${names.length === 1 ? "model" : "models"}, per million tokens in ${currency}`}</small></span>
    <span class="ca" class:open><Icon name="caret" size={16} /></span>
  </button>
  {#if open}
    <div class="frm">
      {#each Object.entries(prices) as [m, p] (m)}
        <fieldset>
          <legend class="vh">{pretty(m)}</legend>
          <AppIcon title={pretty(m)} mark={mark(modelLogo(bare(m)))} size={32} />
          <span class="n"><b>{pretty(m)}</b><small>{unknown.includes(m) ? "a guess, your provider's page has the price" : filled.includes(m) ? "from the price list" : m === first ? "answers first" : m}</small></span>
          <label>What it reads<input type="number" min="0" step="0.001" bind:value={p.input} required={p.output != null} placeholder={`≈ ${about.input.toLocaleString("en", { maximumSignificantDigits: 2, useGrouping: false })}`} /></label>
          <label>What it writes<input type="number" min="0" step="0.001" bind:value={p.output} required={p.input != null} placeholder={`≈ ${about.output.toLocaleString("en", { maximumSignificantDigits: 2, useGrouping: false })}`} /></label>
        </fieldset>
      {/each}
      <div class="two end">
        <label>Another model<span class="add"><input bind:value={another} placeholder="as the provider names it" autocomplete="off" onkeydown={(e) => { if (e.key === "Enter") { e.preventDefault(); add(); } }} /><button type="button" class="b" onclick={add} disabled={!another.trim()}>Add</button></span></label>
        <label>Currency<select value={currency} onchange={(e) => move(e.currentTarget.value)}>{#each Object.keys(rates).sort() as c (c)}<option value={c}>{titleOf(c)}</option>{/each}</select></label>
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
