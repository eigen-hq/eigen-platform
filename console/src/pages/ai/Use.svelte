<script lang="ts">
  // Who uses the models: each with its face, its last two weeks as points
  // of light and what it cost. A day far over the usual one stands out.
  import type { components } from "../../lib/api/schema";
  import Points from "../../ds/viz/Points.svelte";
  import { growth, UNUSUAL, type Asker } from "./askers";
  import Face from "./Face.svelte";

  let { all, apps, money, onopen }: { all: Asker[]; apps: components["schemas"]["App"][]; money: (n: number) => string; onopen: (a: Asker) => void } = $props();
  const DAYS = 14;
  const days = (u: Asker) => u.days.slice(-DAYS);
  const times = (u: Asker) => Math.round(growth(u));
  const word = (u: Asker) => (u.flag === "stopped" ? "stopped at its budget" : growth(u) >= UNUSUAL ? `${times(u)} times its usual day` : u.flag === "nearly" ? "nearly at its budget" : "");
</script>

<div class="us">
  {#each all as u (u.key)}
    <button type="button" onclick={() => onopen(u)}>
      <Face who={u.who} title={u.title} name={u.name} {apps} size={32} />
      <span class="n"><b title={u.note}>{u.title}</b>{#if word(u)}<small class:bad={u.flag === "stopped"}>{word(u)}</small>{/if}</span>
      <span class="d">{#if u.days.length}<Points of={days(u)} hot={growth(u) >= UNUSUAL} />{/if}</span>
      <b class="m">{money(u.spent)}</b>
    </button>
  {/each}
</div>

<style>
  .us {
    display: grid;
    margin-top: var(--s3);
  }
  button {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) 140px 56px;
    gap: 12px;
    align-items: center;
    padding: 9px 12px;
    margin: 0 -12px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  button:hover,
  button:focus-visible {
    outline: 0;
    background: var(--tint-ink);
  }
  .n {
    display: grid;
    min-width: 0;
  }
  .n b {
    font-size: var(--t-sm);
    font-weight: 600;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  small {
    font-size: var(--t-cap);
    color: var(--warn-ink);
    font-weight: 500;
  }
  small.bad {
    color: var(--bad);
  }
  .m {
    font-size: var(--t-sm);
    font-weight: 600;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  @container sec (max-width: 400px) {
    button {
      grid-template-columns: 32px minmax(0, 1fr) 64px auto;
    }
    .d :global(i:nth-child(-n + 7)) {
      display: none;
    }
  }
</style>
