<script lang="ts">
  // An app's serious known holes as a string of lights (E-587, E-606): one
  // per critical (large) or high hole, lit where a newer package fixes it,
  // dim where nobody can yet. Lit ones turn orange only when their fix
  // waits for a person. Past `max` the rest is a number.
  let { critical = 0, high = 0, fixCritical = 0, fixHigh = 0, act = false, max = 48, label }: { critical?: number; high?: number; fixCritical?: number; fixHigh?: number; act?: boolean; max?: number; label: string } = $props();

  type Light = { big: boolean; lit: boolean };
  const lights = $derived.by(() => {
    const out: Light[] = [];
    // Critical first, the ones with a fix first within each.
    for (const [n, fix, big] of [[critical, fixCritical, true], [high, fixHigh, false]] as const)
      for (let i = 0; i < n && out.length < max; i++) out.push({ big, lit: i < fix });
    return out;
  });
  const rest = $derived(Math.max(0, critical + high - lights.length));
</script>

<div class="hl" class:act role="img" aria-label={label}>
  {#each lights as l, i (i)}<i class:big={l.big} class:lit={l.lit} style:--i={i}></i>{/each}
  {#if rest}<span>+{rest.toLocaleString("en")}</span>{/if}
  {#if !lights.length}<em></em>{/if}
</div>

<style>
  .hl {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 5px 4px;
    min-height: 14px;
  }
  i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 22%, transparent);
  }
  i.big {
    width: 12px;
    height: 12px;
  }
  i.lit {
    background: var(--ink);
  }
  :global(:root[data-lv]) i.lit {
    background: radial-gradient(circle at 40% 35%, var(--g1), var(--g2));
    box-shadow: 0 0 6px color-mix(in oklch, var(--g2) 55%, transparent);
  }
  :global(:root) .act i.lit {
    background: var(--warn);
    box-shadow: 0 0 6px color-mix(in oklch, var(--warn) 55%, transparent);
  }
  span {
    margin-left: 4px;
    font-size: var(--t-cap);
    color: var(--mute);
    font-variant-numeric: tabular-nums;
  }
  /* None at all: one quiet line where the lights would be. */
  em {
    width: 48px;
    height: 2px;
    border-radius: 1px;
    background: color-mix(in oklch, var(--ok) 60%, transparent);
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) i {
      animation: on 0.5s calc(var(--i) * 18ms) var(--ease) both;
    }
  }
  @keyframes on {
    from {
      opacity: 0;
      transform: scale(0.3);
    }
  }
</style>
