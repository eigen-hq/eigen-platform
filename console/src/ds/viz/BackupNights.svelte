<script lang="ts">
  // The last nights as buttons (E-552): a bar per night, an outline where a
  // backup failed first and was caught up, a red outline where none
  // completed. The picked night is what the restore below brings back.
  let { nights, pick = $bindable() }: { nights: { at: number; state: "ok" | "late" | "miss"; label: string }[]; pick: number } = $props();
  const wd = (t: number) => new Date(t).toLocaleDateString("en", { weekday: "narrow" });
  const dn = (t: number) => new Date(t).getDate();
  const full = (t: number) => new Date(t).toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long" });
</script>

<div class="nst" role="group" aria-label="Pick a night">
  {#each nights as n, i (n.at)}
    <button type="button" class="nc {n.state}" class:on={i === pick} aria-pressed={i === pick} title="{full(n.at)}: {n.label.replace(/^[^:]*: /, '')}" onclick={() => (pick = i)} style:--p={(i / Math.max(1, nights.length - 1)).toFixed(3)}>
      <small>{wd(n.at)}</small><i></i><b>{dn(n.at)}</b>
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
    outline: 0;
    transition: background var(--d1) var(--ease);
  }
  .nc small {
    font-size: var(--t-micro);
    color: var(--mute);
    font-weight: 500;
  }
  .nc i {
    width: 6px;
    height: 28px;
    border-radius: var(--r-xs);
    background: var(--viz);
    transform-origin: 50% 100%;
    animation: growy 0.6s calc(0.15s + var(--p, 0) * 0.35s) var(--ease) both;
  }
  .nc.late i {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--viz);
  }
  .nc.miss i {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--bad);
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
    }
    .nc {
      padding: 8px 0;
    }
    .nc b {
      font-size: var(--t-micro);
    }
    .nc i {
      width: 4px;
      border-radius: var(--r-2);
    }
  }
</style>
