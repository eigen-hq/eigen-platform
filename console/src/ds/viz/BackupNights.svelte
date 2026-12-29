<script lang="ts">
  // The last nights as buttons (E-552, E-587): how each went, under its
  // weekday; the picked one says it in words below. The picked night is
  // what the restore below brings back.
  import type { NightState } from "../../lib/nights";
  import DayMark from "./DayMark.svelte";
  let { nights, pick = $bindable() }: { nights: { at: number; state: NightState; label: string }[]; pick: number } = $props();
  const wd = (t: number) => new Date(t).toLocaleDateString("en", { weekday: "narrow" });
  const dn = (t: number) => new Date(t).getDate();
  const full = (t: number) => new Date(t).toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" });
  const says = (n: (typeof nights)[number]) => `${full(n.at)}: ${n.label.replace(/^[^:]*: /, "")}`;
</script>

<div class="nst" role="group" aria-label="Pick a night">
  {#each nights as n, i (n.at)}
    <button type="button" class="nc {n.state}" class:on={i === pick} aria-pressed={i === pick} title={says(n)} aria-label={says(n)} onclick={() => (pick = i)}>
      <small aria-hidden="true">{wd(n.at)}</small><DayMark state={n.state} p={i / Math.max(1, nights.length - 1)} size={24} /><b>{dn(n.at)}</b>
    </button>
  {/each}
</div>

<style>
  .nst {
    display: grid;
    grid-template-columns: repeat(14, minmax(0, 1fr));
    gap: 4px;
    margin: var(--s4) 0;
  }
  .nc {
    display: grid;
    justify-items: center;
    gap: 8px;
    padding: 12px 0;
    border: 0;
    border-radius: var(--r-md);
    background: transparent;
    color: inherit;
    font: inherit;
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  .nc small {
    font-size: var(--t-micro);
    color: var(--mute);
    font-weight: 500;
  }
  .nc b {
    font-size: var(--t-sm);
    font-weight: 500;
    font-variant-numeric: tabular-nums;
    color: var(--t2);
  }
  .nc:hover,
  .nc:focus-visible {
    background: var(--tint-ink);
  }
  .nc.on,
  .nc.on:hover {
    background: var(--bg-page);
  }
  .nc.on b {
    color: var(--ink);
    font-weight: 700;
  }
  @container sec (max-width: 520px) {
    .nst {
      gap: 0;
      margin-inline: -12px;
    }
    .nc {
      padding: 8px 0;
    }
    .nc b {
      font-size: var(--t-micro);
    }
    .nc :global(i) {
      width: 15px;
    }
  }
</style>
