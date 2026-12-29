<script lang="ts">
  // How full something is, in a row: a bar as everyone knows it (E-1690), in
  // the light of the gradient (E-587). It stands still, so a list of them is
  // calm. A mark says where it usually is.
  let { pct, bad = false, warn = false, mark, label }: { pct: number; bad?: boolean; warn?: boolean; /** Where it usually is, 0 to 100. */ mark?: number; label: string } = $props();
  const full = $derived(Math.min(100, Math.max(0, pct)));
</script>

<div class="vb" class:bad class:warn role={label ? "img" : undefined} aria-label={label || undefined} aria-hidden={label ? undefined : "true"}>
  <i style:--f="{full}%" class:none={full <= 0}></i>
  {#if mark !== undefined}<em style:left="{Math.min(100, Math.max(0, mark))}%"></em>{/if}
</div>

<style>
  .vb {
    --ramp: linear-gradient(90deg, var(--ink), var(--ink));
    --halo: transparent;
    position: relative;
    container-type: inline-size;
    width: 100%;
    height: 8px;
    border-radius: 4px;
    background: color-mix(in oklch, var(--ink) 10%, transparent);
  }
  i {
    position: absolute;
    inset: 0 auto 0 0;
    width: max(8px, var(--f));
    overflow: hidden;
    border-radius: 4px;
    box-shadow: 0 0 8px -1px var(--halo);
    animation: lit 0.9s 0.2s var(--ease) both;
  }
  i::before {
    content: "";
    position: absolute;
    inset: 0;
    background: var(--ramp) 0 0 / 100cqw 100%;
  }
  .none {
    display: none;
  }
  em {
    position: absolute;
    top: -3px;
    bottom: -3px;
    width: 2px;
    margin-left: -1px;
    border-radius: 1px;
    background: var(--ink);
  }
  :global(:root[data-lv]) .vb {
    --ramp: linear-gradient(90deg in oklch, var(--g1), var(--g2) 66%, color-mix(in oklch, var(--g2), var(--g3)));
    --halo: color-mix(in oklch, var(--g2) 45%, transparent);
  }
  :global(:root) .vb.warn {
    --ramp: linear-gradient(90deg, var(--warn), var(--warn));
    --halo: color-mix(in oklch, var(--warn) 45%, transparent);
  }
  :global(:root) .vb.bad {
    --ramp: linear-gradient(90deg, var(--bad), var(--bad));
    --halo: color-mix(in oklch, var(--bad) 45%, transparent);
  }
  @keyframes lit {
    from {
      width: 0;
    }
  }
</style>
