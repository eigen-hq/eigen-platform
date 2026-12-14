<script lang="ts">
  // The last days as a strip, today on the right: a full stroke is a day
  // every app answered, a hollow one a day with an outage.
  let { days, label }: { days: { title: string; bad: boolean }[]; label: string } = $props();
</script>

<div class="upt" role="img" aria-label={label}>
  {#each days as d, i (i)}<i class:re={d.bad} style:--j={i} title={d.title}></i>{/each}
</div>

<style>
  .upt {
    display: flex;
    justify-content: space-between;
    height: 22px;
    margin: 2px 0 8px;
  }
  i {
    flex: none;
    width: 5px;
    border-radius: var(--r-xs);
    background: var(--viz);
    transform-origin: 50% 100%;
    animation: growy 0.5s calc(0.2s + var(--j) * 30ms) var(--ease) both;
  }
  i.re {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
</style>
