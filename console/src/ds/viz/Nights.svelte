<script lang="ts">
  // The last nights as moons on their way across the sky (E-587), last night
  // on the right: full where the backup was made, a crescent where it came
  // late, an empty ring where none ran.
  let { nights }: { nights: { state: "ok" | "late" | "miss"; label: string }[] } = $props();
  const said = $derived(`The last ${nights.length} nights: ${nights.filter((n) => n.state === "ok").length} backed up${nights.some((n) => n.state !== "ok") ? `, ${nights.filter((n) => n.state !== "ok").length} not on time` : ""}`);
  const at = (i: number) => i / Math.max(1, nights.length - 1);
</script>

<div class="vn" role="img" aria-label={said}>
  {#each nights as n, i (i)}<i class={n.state} style:--p={at(i).toFixed(3)} style:--up={Math.sin(at(i) * Math.PI).toFixed(3)} title={n.label}></i>{/each}
</div>

<style>
  .vn {
    display: flex;
    justify-content: space-between;
    align-items: flex-end;
    height: 40px;
    width: 100%;
  }
  i {
    --m: light-dark(color-mix(in oklab, var(--g3) 78%, white), color-mix(in oklab, var(--g3) calc((1 - var(--p)) * 45% + 8%), var(--ink)));
    flex: none;
    width: calc(8px + var(--p) * 6px);
    aspect-ratio: 1;
    border-radius: 50%;
    translate: 0 calc(var(--up) * -22px);
    animation: pop 0.5s calc(0.15s + var(--p) * 0.6s) var(--ease) both;
    transition: scale var(--d2) var(--ease);
  }
  i:hover {
    scale: 1.35;
  }
  .ok {
    background: radial-gradient(circle at 34% 32%, color-mix(in oklch, black 12%, transparent) 0 14%, transparent 15%), radial-gradient(circle at 64% 62%, color-mix(in oklch, black 10%, transparent) 0 18%, transparent 19%), var(--m);
    box-shadow: 0 0 calc(5px + var(--p) * 9px) color-mix(in oklch, var(--g3) 55%, transparent);
  }
  .late {
    box-shadow: inset calc(-2.6px - var(--p) * 1.4px) 0 0 var(--m);
  }
  .miss {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  :global(:root:not([data-lv])) i {
    --m: var(--ink);
  }
  :global(:root:not([data-lv])) .ok {
    box-shadow: none;
  }
  @container sheet (max-width: 611px) {
    .vn {
      width: 124px;
      height: 30px;
    }
    i {
      width: calc(5px + var(--p) * 3px);
      translate: 0 calc(var(--up) * -14px);
    }
  }
</style>
