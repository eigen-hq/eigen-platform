<script lang="ts">
  // How full something is.
  let { pct, bad = false, label }: { pct: number; bad?: boolean; label: string } = $props();
</script>

<div class="vb" class:bad role="img" aria-label={label}><i style:width="{Math.min(100, Math.max(0, pct))}%"></i></div>

<style>
  .vb {
    height: 8px;
    width: 100%;
    border-radius: var(--r-xs);
    background: var(--tint2);
    overflow: hidden;
  }
  i {
    display: block;
    height: 100%;
    border-radius: var(--r-xs);
    background: var(--viz);
    transform-origin: 0 50%;
    animation: growx 0.8s 0.25s var(--ease) both;
  }
  .bad i {
    background: var(--bad);
  }
  :global(:root[data-lv]) .vb:not(.bad) i {
    background: var(--vizg);
  }
</style>
