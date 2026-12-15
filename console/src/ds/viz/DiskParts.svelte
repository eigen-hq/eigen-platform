<script lang="ts">
  // What fills a disk (E-564): one bar of parts and the free room after
  // them, a key with each part's share under it. The last part may be the
  // quiet rest.
  type Part = { key: string; name: string; bytes: number; text: string; rest?: boolean };
  let { parts, size, label }: { parts: Part[]; size: number; label: string } = $props();
  const used = $derived(parts.reduce((s, p) => s + p.bytes, 0));
  const free = $derived(Math.max(0, size - used));
  // Each part's share of what is used, as the design's key shows it; the size on hover.
  const share = (b: number) => {
    const v = used ? (100 * b) / used : 0;
    return v > 0 && v < 1 ? "<1 %" : `${Math.round(v)} %`;
  };
</script>

<div class="sbar" role="img" aria-label={label}>
  {#each parts as p, i (p.key)}<i class="c{i % 3}" class:rest={p.rest} style:flex={p.bytes}></i>{/each}
  <i class="free" style:flex={free}></i>
</div>
<div class="sleg">
  {#each parts as p, i (p.key)}<span><b class="c{i % 3}" class:rest={p.rest}></b>{p.name} <em title={p.text}>{share(p.bytes)}</em></span>{/each}
</div>

<style>
  .sbar {
    display: flex;
    gap: 2px;
    height: 14px;
    margin: var(--s4) 0 var(--s2);
    border-radius: var(--r-xs);
    background: var(--raised);
    overflow: hidden;
  }
  i {
    display: block;
    min-width: 2px;
  }
  i.free {
    min-width: 0;
  }
  .c0 {
    background: var(--accent);
  }
  .c1 {
    background: var(--accent-hi);
  }
  .c2 {
    background: var(--accent-lo);
  }
  .rest {
    background: var(--mute);
  }
  .sleg {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
    font-size: var(--t-cap);
    color: var(--t2);
  }
  .sleg span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .sleg b {
    width: 8px;
    height: 8px;
    border-radius: 2px;
  }
  em {
    font-style: normal;
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
</style>
