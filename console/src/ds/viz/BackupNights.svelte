<script lang="ts">
  // The last nights as buttons (E-552, E-587): a moon per night, and under
  // them what each shape that is not a full moon means. The picked night is
  // what the restore below brings back.
  import type { NightState } from "../../pages/start";
  import Moon from "./Moon.svelte";
  let { nights, pick = $bindable() }: { nights: { at: number; state: NightState; label: string }[]; pick: number } = $props();
  const wd = (t: number) => new Date(t).toLocaleDateString("en", { weekday: "narrow" });
  const dn = (t: number) => new Date(t).getDate();
  const KEY: [NightState, string][] = [["ok", "Backed up"], ["late", "Backed up after a second try"], ["part", "An app is missing"], ["miss", "No backup"]];
  const key = $derived(nights.every((n) => n.state === "ok") ? [] : KEY.filter(([s]) => nights.some((n) => n.state === s)));
  const full = (t: number) => new Date(t).toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" });
  const says = (n: (typeof nights)[number]) => `${full(n.at)}: ${n.label.replace(/^[^:]*: /, "")}`;
</script>

<div class="nst" role="group" aria-label="Pick a night">
  {#each nights as n, i (n.at)}
    <button type="button" class="nc {n.state}" class:on={i === pick} aria-pressed={i === pick} title={says(n)} aria-label={says(n)} onclick={() => (pick = i)}>
      <small aria-hidden="true">{wd(n.at)}</small><Moon state={n.state} p={i / Math.max(1, nights.length - 1)} size={24} /><b>{dn(n.at)}</b>
    </button>
  {/each}
</div>
{#if key.length}<ul class="key">{#each key as [s, say] (s)}<li><Moon state={s} size={12} />{say}</li>{/each}</ul>{/if}

<style>
  .key {
    display: flex;
    flex-wrap: wrap;
    gap: 6px var(--s4);
    margin: 0 0 var(--s4);
    padding: 0;
    list-style: none;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .key li {
    display: flex;
    align-items: center;
    gap: 6px;
  }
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
