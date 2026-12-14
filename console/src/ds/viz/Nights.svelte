<script lang="ts">
  // The last nights' backups: a bar per night; an outline where one was late, a gap where none ran.
  let { nights }: { nights: { state: "ok" | "late" | "miss"; label: string }[] } = $props();
  const said = $derived(`The last ${nights.length} nights: ${nights.filter((n) => n.state === "ok").length} backed up${nights.some((n) => n.state !== "ok") ? `, ${nights.filter((n) => n.state !== "ok").length} not on time` : ""}`);
</script>

<div class="vn" role="img" aria-label={said}>
  {#each nights as n, i (i)}<i class={n.state} style:--p={(i / Math.max(1, nights.length - 1)).toFixed(3)} title={n.label}></i>{/each}
</div>

<style>
  .vn {
    display: flex;
    justify-content: space-between;
    height: 24px;
    width: 100%;
  }
  i {
    flex: none;
    width: 6px;
    border-radius: var(--r-xs);
    background: var(--viz);
    transform-origin: 50% 100%;
    animation: growy 0.6s calc(0.2s + var(--p, 0) * 0.35s) var(--ease) both;
  }
  i.late {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--viz);
  }
  i.miss {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  :global(:root[data-lv]) i:not(.late):not(.miss) {
    background: var(--vizg);
    background-size: 1400% 100%;
    background-position: calc(var(--p, 0) * 100%) 0;
  }
  @container sheet (max-width: 611px) {
    .vn {
      width: 124px;
    }
    i {
      width: 4px;
      border-radius: var(--r-2);
    }
  }
</style>
