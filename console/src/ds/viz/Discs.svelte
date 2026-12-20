<script lang="ts">
  // One database as a stack of lit discs (E-587): the more it holds, the
  // more discs lie on it, and what came lately lies bright on top. It opens
  // under the pointer. It is as wide as its place.
  let { n, fresh = false, hollow = false, flat = false, p = 0 }: { /** How many discs. */ n: number; /** Something came on top lately. */ fresh?: boolean; /** Nobody read its size. */ hollow?: boolean; /** Large: thinner discs, more of them. */ flat?: boolean; /** Its place along the gradient, 0 to 1. */ p?: number } = $props();
</script>

<span class="ds" class:hollow class:flat style:--p={p.toFixed(3)} style:--n={n + (fresh ? 1 : 0)} aria-hidden="true">{#each { length: n } as _, j (j)}<i style:--j={j}></i>{/each}{#if fresh}<i class="new" style:--j={n}></i>{/if}</span>

<style>
  .ds {
    --c: var(--ink);
    --deep: 43;
    --step: 25;
    --edge: 9;
    --side: 34%;
    position: relative;
    display: block;
    container-type: inline-size;
    width: 100%;
    aspect-ratio: 100 / calc(var(--deep) + var(--edge) + var(--step) * (var(--n) - 1));
  }
  i {
    position: absolute;
    left: 0;
    right: 0;
    bottom: calc((var(--j) * var(--step) + var(--edge)) * 1cqw);
    height: calc(var(--deep) * 1cqw);
    border-radius: 50%;
    background: radial-gradient(60% 60% at 50% 30%, color-mix(in oklab, var(--c) 70%, var(--white)), color-mix(in oklab, var(--c) 62%, var(--surface)) 70%);
    box-shadow: 0 calc(var(--edge) * 1cqw) 0 color-mix(in oklab, var(--c) var(--side), var(--surface)), 0 14cqw 19cqw -5cqw rgb(0 0 0 / 0.35);
    animation: drop 0.5s calc(0.15s + var(--p) * 0.3s + var(--j) * 0.045s) var(--ease) both;
    transition: translate var(--d2) var(--ease);
  }
  /* The stack opens under the pointer. */
  .ds:hover i,
  :global(:is(a, button):is(:hover, :focus-visible)) .ds i {
    translate: 0 calc(var(--j) * -4cqw);
  }
  .flat:hover i,
  :global(:is(a, button):is(:hover, :focus-visible)) .flat i {
    translate: 0 calc(var(--j) * -1.2cqw);
  }
  :global(:root[data-lv]) .ds {
    --c: color-mix(in oklch, var(--g1) calc((1 - var(--p)) * 100%), var(--g2));
  }
  .flat {
    --deep: 27;
    --step: 12;
    --edge: 7;
    --side: 44%;
  }
  .new {
    background: radial-gradient(60% 60% at 50% 30%, var(--white), color-mix(in oklab, var(--c) 45%, var(--white)) 80%);
    filter: drop-shadow(0 0 5cqw color-mix(in oklab, var(--c) 60%, transparent));
  }
  .hollow i {
    background: none;
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--ink) 35%, transparent);
  }
  @keyframes drop {
    from {
      opacity: 0;
      transform: translateY(-26px);
    }
  }
</style>
