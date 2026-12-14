<script lang="ts">
  // What the edge caught per day, today on the right (E-563).
  let { days }: { days: number[] } = $props();
  const top = $derived(Math.max(1, ...days));
  const h = (v: number) => `${v ? Math.max(4, Math.round((v / top) * 100)) : 0}%`;
  const said = $derived(`Caught in the last ${days.length} days: ${days.reduce((n, v) => n + v, 0)}, ${days[days.length - 1] ?? 0} today`);
</script>

<div class="cb" role="img" aria-label={said}>
  {#each days as v, i (i)}
    <span class:on={i === days.length - 1} title="{days.length - 1 - i === 0 ? 'Today' : `${days.length - 1 - i} days ago`}: {v} caught"><i style:height={h(v)}></i></span>
  {/each}
</div>
<p class="lg">The last {days.length} days, today on the right.</p>

<style>
  .cb {
    display: flex;
    align-items: flex-end;
    gap: 3px;
    height: 72px;
    margin: var(--s4) 0 0;
  }
  .cb span {
    flex: 1 1 0;
    display: flex;
    align-items: flex-end;
    height: 100%;
    min-width: 0;
  }
  .cb i {
    flex: 1 1 0;
    border-radius: var(--r-2, 2px) var(--r-2, 2px) 0 0;
    background: color-mix(in oklch, var(--viz) 30%, transparent);
    animation: rise 0.3s var(--ease) both;
  }
  .cb .on i {
    background: var(--viz);
  }
  .lg {
    font-size: var(--t-micro);
    color: var(--mute);
    margin: 8px 0 var(--s3);
  }
</style>
