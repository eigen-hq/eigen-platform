<script lang="ts">
  // What somebody did on each of seven days (E-1690): a bar a day with its
  // number on it, today in bold. What was not finished is the amber foot.
  let { days, top = 0, high = 48 }: { /** A full bar, in pixels. */ high?: number; /** What a full bar stands for, so several weeks beside each other compare. */ top?: number; days: { key: string; label: string; title: string; today?: boolean; done: number; bad: number }[] } = $props();
  const most = $derived(Math.max(1, top, ...days.map((d) => d.done + d.bad)));
</script>

<span class="db" aria-hidden="true">
  {#each days as d, i (d.key)}
    {@const n = d.done + d.bad}
    <span class="d" class:now={d.today} class:z={!n} style:--x={i / 6} title="{d.title}: {d.done} done{d.bad ? `, ${d.bad} not finished` : ''}">
      <b>{n || ""}</b>
      <i style:height="{n ? Math.max(6, Math.round((top ? Math.sqrt(n / most) : n / most) * high)) : 3}px">{#if d.bad}<em style:height="{Math.max(3, (d.bad / n) * 100)}%"></em>{/if}</i>
      <small>{d.label}</small>
    </span>
  {/each}
</span>

<style>
  .db {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 1fr));
    gap: 6px;
    font-variant-numeric: tabular-nums;
  }
  .d {
    display: grid;
    grid-template-rows: 1fr auto auto;
    justify-items: center;
    align-items: end;
    gap: 3px;
    min-height: 86px;
  }
  b {
    font-size: var(--t-cap);
    font-weight: 600;
    line-height: 1.2;
  }
  i {
    display: flex;
    align-items: flex-end;
    width: min(100%, 28px);
    overflow: hidden;
    border-radius: 6px;
    background: var(--ink);
  }
  :global(:root[data-lv]) i {
    background: color-mix(in oklch, var(--g2) calc(var(--x) * 100%), var(--g1));
  }
  .z i,
  :global(:root[data-lv]) .z i {
    border-radius: 2px;
    background: color-mix(in oklch, var(--ink) 14%, transparent);
  }
  em {
    width: 100%;
    background: var(--warn);
  }
  small {
    margin-top: 2px;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .now small {
    font-weight: 600;
    color: var(--ink);
  }
</style>
