<script lang="ts">
  // Many things that were looked at, a dot each, and the ones that are not
  // as they should be large and red among them. It draws itself the way a
  // check goes over them. From 1,200 on a dot stands for several.
  let { n, bad = 0, label }: { n: number; bad?: number; label: string } = $props();
  const P = 8;
  let w = $state(0);
  const per = $derived(Math.max(1, Math.ceil(n / 1200)));
  const all = $derived(Math.ceil(n / per));
  const cols = $derived(Math.max(1, Math.floor(w / P)));
  const rows = $derived(Math.ceil(all / cols));
  // Where the bad ones lie says nothing; they are spread so each is seen.
  const hit = $derived(new Set(Array.from({ length: Math.min(bad, all) }, (_, i) => Math.floor(((i + 0.62) / Math.max(1, Math.min(bad, all))) * all))));
  const at = (i: number) => [(i % cols) * P + P / 2, Math.floor(i / cols) * P + P / 2] as const;
  const path = $derived(Array.from({ length: all }, (_, i) => (hit.has(i) ? "" : `M${at(i).join(" ")}h.01`)).join(""));
</script>

<div class="f" bind:clientWidth={w} role="img" aria-label={label}>
  {#if w}<svg width={cols * P} height={rows * P}><path d={path} />{#each [...hit] as i (i)}<circle cx={at(i)[0]} cy={at(i)[1]} r="5" />{/each}</svg>{/if}
</div>

<style>
  .f {
    min-height: 8px;
  }
  svg {
    display: block;
    animation: wipe 1.1s 0.15s linear both;
  }
  path {
    fill: none;
    stroke: var(--mute);
    stroke-width: 3.5;
    stroke-linecap: round;
  }
  circle {
    fill: var(--bad);
  }
</style>
