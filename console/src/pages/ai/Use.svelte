<script lang="ts">
  // Who uses the models: each with its face, its last two weeks as bars and
  // what it cost. A day far over the usual one stands out.
  import type { components } from "../../lib/api/schema";
  import { growth, UNUSUAL, type Asker } from "./askers";
  import Face from "./Face.svelte";

  let { all, apps, money, onopen }: { all: Asker[]; apps: components["schemas"]["App"][]; money: (n: number) => string; onopen: (a: Asker) => void } = $props();
  const DAYS = 14;
  const days = (u: Asker) => u.days.slice(-DAYS);
  const times = (u: Asker) => Math.round(growth(u));
  const word = (u: Asker) => (u.flag === "stopped" ? "stopped at its budget" : growth(u) >= UNUSUAL ? `${times(u)} times its usual day` : u.flag === "nearly" ? "nearly at its budget" : u.note);
</script>

<div class="us">
  {#each all as u (u.key)}
    {@const top = Math.max(1, ...days(u))}
    <button type="button" onclick={() => onopen(u)}>
      <Face who={u.who} title={u.title} {apps} size={32} />
      <span class="n"><b>{u.title}</b><small class:bad={u.flag === "stopped"} class:warn={u.flag !== "stopped" && (growth(u) >= UNUSUAL || u.flag === "nearly")}>{word(u)}</small></span>
      <span class="d" aria-hidden="true">{#each days(u) as v, i (i)}<i class:hot={i === DAYS - 1 && growth(u) >= UNUSUAL} style:height="{Math.max(6, (v / top) * 100).toFixed(0)}%"></i>{/each}</span>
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
    grid-template-columns: 32px minmax(0, 1fr) 84px 56px;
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
    color: var(--mute);
  }
  small.warn {
    color: var(--warn-ink, var(--warn));
    font-weight: 500;
  }
  small.bad {
    color: var(--bad);
    font-weight: 500;
  }
  .d {
    display: flex;
    align-items: flex-end;
    gap: 2px;
    height: 28px;
  }
  .d i {
    flex: 1;
    border-radius: 1.5px;
    background: var(--viz);
    opacity: 0.35;
    transform-origin: bottom;
  }
  button:hover .d i,
  .d i:last-child {
    opacity: 1;
  }
  .d i.hot {
    background: var(--warn);
  }
  .m {
    font-size: var(--t-sm);
    font-weight: 600;
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .d i {
      animation: growy 0.5s var(--ease) 0.2s backwards;
    }
  }
  @container sec (max-width: 400px) {
    button {
      grid-template-columns: 32px minmax(0, 1fr) 48px auto;
    }
    .d i:nth-child(-n + 7) {
      display: none;
    }
  }
</style>
