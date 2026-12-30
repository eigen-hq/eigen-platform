<script lang="ts">
  // A pile of letters (E-1792): one letter stands for `per` mails, the last
  // one lies on top as an envelope. What was sorted out lies under the rest,
  // gray.
  let { n, gray = 0, per = 4, width = 30, thin = width < 24, out = false, draw = true }: { /** How many mails, without the gray ones. */ n: number; gray?: number; per?: number; width?: number; /** Lower letters, where there is little room. */ thin?: boolean; /** Letters that go out: in our blue; those that come in are green. */ out?: boolean; /** Let them fall into place. */ draw?: boolean } = $props();
  const T = $derived(thin ? 4 : 6), FACE = $derived(Math.round(Math.min(15, width * 0.45)));
  const count = (v: number) => (v > 0 ? Math.max(1, Math.round(v / per)) : 0);
  const all = $derived([...Array.from({ length: count(gray) }, () => true), ...Array.from({ length: count(n) }, () => false)]);
  // Nobody stacks letters straight, and the same pile always lies the same.
  const off = (i: number) => (Math.abs(Math.sin(i * 12.9898 + 4) * 43758.5453) % 1) * 3 - 1.5;
  const h = $derived(all.length * T + FACE);
  const w = $derived(width + 4);
</script>

{#if all.length}
  <svg class:out class:draw width={w} height={h} viewBox="0 0 {w} {h}" aria-hidden="true">
    {#each all as g, i (i)}
      {@const y = h - (i + 1) * T}
      <g class:g style:--i={i} transform="translate({(2 + off(i)).toFixed(2)} {y})">
        <rect width={width} height={T - 1} rx="1.5" />
        {#if i === all.length - 1}
          <path class="face" d="M0 0.4 L4 {-FACE + 1.5} Q4.2 {-FACE + 0.8} 5 {-FACE + 0.8} H{width - 5} Q{width - 4.2} {-FACE + 0.8} {width - 4} {-FACE + 1.5} L{width} 0.4Z" />
          <path class="flap" d="M4.6 {-FACE + 1.4} L{width / 2} -4 L{width - 4.6} {-FACE + 1.4}" />
        {/if}
      </g>
    {/each}
  </svg>
{/if}

<style>
  svg {
    --p: color-mix(in oklch, var(--g1) 62%, white);
    display: block;
    overflow: visible;
  }
  .out {
    --p: color-mix(in oklch, var(--g2) 78%, white);
  }
  rect {
    fill: color-mix(in oklch, var(--p) 80%, black);
  }
  g:nth-child(3n + 1) rect {
    fill: color-mix(in oklch, var(--p) 88%, black);
  }
  .face {
    fill: var(--p);
  }
  .flap {
    fill: none;
    stroke: color-mix(in oklch, var(--p) 62%, black);
    stroke-width: 1;
    stroke-linejoin: round;
  }
  .g {
    --p: oklch(0.6 0.004 265);
  }
  :global(:root[data-tone="paper"]) rect {
    fill: color-mix(in oklch, var(--p) 84%, black);
  }
  @media (prefers-reduced-motion: no-preference) {
    .draw rect,
    .draw path {
      animation: land 0.35s calc(var(--i) * 12ms) var(--ease) backwards;
    }
  }
  @keyframes land {
    from {
      opacity: 0;
      translate: 0 -14px;
    }
  }
</style>
