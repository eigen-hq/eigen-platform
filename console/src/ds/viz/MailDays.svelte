<script lang="ts">
  // The cell's mail per day (E-566), today on the right: what came in, as
  // a filled bar, and what went out, as an outlined one beside it. A day
  // whose incoming mail was not counted has no in-bar.
  let { days, label }: { days: { label: string; in?: number; out: number }[]; label: string } = $props();
  const most = $derived(Math.max(1, ...days.map((d) => Math.max(d.in ?? 0, d.out))));
  const h = (n: number) => `${Math.max(3, Math.round((n / most) * 100))}%`;
</script>

<div class="mbr" role="img" aria-label={label}>
  {#each days as d, i (i)}
    <span class:on={i === days.length - 1} title="{d.label}: {d.in !== undefined ? `${d.in} in, ` : ''}{d.out} out">
      {#if d.in !== undefined}<i style:height={h(d.in)}></i>{:else}<i class="z"></i>{/if}
      <i class="o" style:height={h(d.out)}></i>
    </span>
  {/each}
</div>
<div class="mlg"><span><i></i>in</span><span><i class="o"></i>out</span><span class="r">The last {days.length} days, today on the right</span></div>

<style>
  .mbr {
    display: flex;
    align-items: flex-end;
    gap: 6px;
    height: 116px;
    margin-top: var(--s4);
  }
  .mbr span {
    flex: 1 1 0;
    min-width: 0;
    display: flex;
    align-items: flex-end;
    gap: 2px;
    height: 100%;
  }
  .mbr i {
    flex: 1 1 0;
    border-radius: 3px 3px 1px 1px;
    background: color-mix(in oklch, var(--viz) 30%, transparent);
  }
  .mbr i.o {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--viz) 30%, transparent);
  }
  .mbr i.z {
    height: 0;
  }
  .mbr .on i {
    background: var(--viz);
  }
  .mbr .on i.o {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--viz);
  }
  .mlg {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    align-items: center;
    font-size: var(--t-micro);
    color: var(--mute);
    margin-top: 8px;
  }
  .mlg span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .mlg i {
    width: 8px;
    height: 8px;
    border-radius: var(--r-2);
    background: var(--viz);
  }
  .mlg i.o {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--viz);
  }
  .mlg .r {
    margin-left: auto;
  }
  @container sec (max-width: 520px) {
    .mbr {
      height: 88px;
      gap: 4px;
    }
  }
</style>
