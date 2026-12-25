<script lang="ts">
  // An amount per month: a step down or up, or typed to the cent. Empty is
  // no limit.
  import { say } from "@cell/ui/keyboard";
  import { step } from "../../lib/spend";

  let { value = $bindable(), label, sign, none = "No limit", by }: { value: number | null; label: string; /** The currency's sign. */ sign: string; none?: string; /** How much a tap adds; without it a tap fits a budget of tens and hundreds. */ by?: number } = $props();
  const next = (v: number, up: boolean) => (by ? Math.max(0, (up ? Math.floor(v / by) + 1 : Math.ceil(v / by) - 1) * by) : step(v, up));
  const to = (v: number | null) => ((value = v), say(v ? `${sign}${v}` : none));
</script>

<span class="am" role="group" aria-label={label}>
  <button type="button" aria-disabled={!value} onclick={() => value && to(next(value, false) || null)} aria-label="{label}: less">−</button>
  <label class:set={!!value}>{#if value}<span>{sign}</span>{/if}<input type="number" min="0" step="0.01" aria-label={label} bind:value placeholder={none} /></label>
  <button type="button" onclick={() => to(next(value ?? 0, true))} aria-label="{label}: more">+</button>
</span>

<style>
  .am {
    display: inline-flex;
    align-items: center;
    gap: 2px;
    padding: 2px;
    border-radius: var(--r-pill);
    background: var(--surface);
  }
  button {
    width: 28px;
    height: 28px;
    display: grid;
    place-items: center;
    padding: 0;
    border: 0;
    border-radius: 50%;
    background: none;
    color: inherit;
    font: inherit;
    font-size: var(--t-lead);
    line-height: 1;
    cursor: pointer;
  }
  button:hover {
    background: var(--tint2);
  }
  button[aria-disabled="true"] {
    opacity: 0.3;
    cursor: default;
  }
  label {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 104px;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  input {
    width: 100%;
    min-width: 0;
    padding: 4px 0;
    border: 0;
    border-radius: 4px;
    background: none;
    color: inherit;
    font: inherit;
    text-align: center;
    font-variant-numeric: tabular-nums;
    appearance: textfield;
  }
  /* German puts the currency after the number: "200 $". */
  .set:lang(de) {
    flex-direction: row-reverse;
    gap: 3px;
  }
  .set input {
    width: auto;
    field-sizing: content;
    max-width: 60px;
  }
  input::-webkit-inner-spin-button {
    appearance: none;
  }
  input::placeholder {
    color: var(--mute);
    font-weight: 500;
  }
</style>
