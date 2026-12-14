<script lang="ts">
  // Counts per day as stacked bars, today on the right: one shade per kind,
  // the darkest first, as the legend under them names them.
  let { days, keys, label }: { days: { label: string; parts: number[] }[]; keys: string[]; label: string } = $props();
  const most = $derived(Math.max(1, ...days.map((d) => d.parts.reduce((s, n) => s + n, 0))));
</script>

<div class="db" role="img" aria-label={label}>
  {#each days as d, i (i)}
    {@const total = d.parts.reduce((s, n) => s + n, 0)}
    <span title="{d.label}: {d.parts.map((n, k) => `${n} ${keys[k]?.toLowerCase()}`).join(', ')}" class:on={i === days.length - 1}>
      {#each d.parts as n, k (k)}{#if n}<i class="k{k}" style:height="{(n / most) * 100}%"></i>{/if}{/each}
      {#if !total}<i class="z"></i>{/if}
    </span>
  {/each}
</div>
<div class="lg">{#each keys as k, i (k)}<span><i class="k{i}"></i>{k}</span>{/each}<span class="r">{days[0]?.label} to today</span></div>

<style>
  .db {
    display: flex;
    align-items: flex-end;
    gap: 3px;
    height: 72px;
    margin-top: var(--s4);
  }
  .db span {
    flex: 1 1 0;
    min-width: 0;
    height: 100%;
    display: flex;
    flex-direction: column-reverse;
    gap: 1px;
  }
  i {
    display: block;
    border-radius: var(--r-2);
    background: var(--viz);
    min-height: 2px;
  }
  .k1 {
    background: color-mix(in oklch, var(--viz) 48%, transparent);
  }
  .k2 {
    background: color-mix(in oklch, var(--viz) 22%, transparent);
  }
  .z {
    height: 2px;
    background: var(--hl);
  }
  .lg {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    align-items: center;
    margin-top: 8px;
    font-size: var(--t-micro);
    color: var(--mute);
  }
  .lg span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .lg i {
    width: 8px;
    height: 8px;
    min-height: 0;
  }
  .lg .r {
    margin-left: auto;
  }
</style>
