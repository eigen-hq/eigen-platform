<script lang="ts" module>
  export type Mood = "ok" | "warn" | "bad";
</script>

<script lang="ts">
  // Light behind the headline (E-552): soft spots that drift slowly. Cool
  // when all runs, warmer while the agent works, red first when someone is
  // needed. When the mood changes, the old light fades out and the new in.
  // Only with liveliness on; Calm shows none.
  let { mood = "ok" }: { mood?: Mood } = $props();

  // color (1-4 of the gradient), left %, strength, seconds per drift
  const SPOTS: Record<Mood, [number, number, number, number][]> = {
    ok: [[1, -12, 1, 19], [2, 14, 0.95, 23], [3, 43, 0.7, 29], [4, 70, 0.55, 31]],
    warn: [[1, -12, 1, 13], [2, 14, 1, 15], [3, 43, 0.85, 19], [4, 70, 0.7, 23]],
    bad: [[4, -12, 1, 19], [3, 15, 0.95, 23], [2, 45, 0.55, 29], [1, 71, 0.45, 31]],
  };
  const LOW: [number, number, number][] = [[2, 48, 36], [1, -8, 62], [3, 56, 88]];

  let shown = $state<{ mood: Mood; key: number }[]>([]);
  let n = 0;
  $effect(() => {
    const m = mood;
    if (shown.at(-1)?.mood === m) return;
    shown = [...shown.slice(-1), { mood: m, key: ++n }];
    const t = setTimeout(() => (shown = shown.slice(-1)), 1400);
    return () => clearTimeout(t);
  });
</script>

{#each shown as s, i (s.key)}
  <div class="aur" class:out={i < shown.length - 1} aria-hidden="true">
    {#each SPOTS[s.mood] as [c, x, o, t], j (j)}<i style="--c:var(--a{c});--x:{x}%;--o:{o};--t:{t}s"></i>{/each}
    {#each LOW as [c, x, y], j (j)}<i class="lo" style="--c:var(--a{c});--x:{x}%;--y:{y}%;--o:.8;--t:{27 + j * 4}s"></i>{/each}
  </div>
{/each}

<style>
  .aur {
    display: none;
    position: absolute;
    z-index: -1;
    left: 0;
    right: 0;
    top: 0;
    height: 440px;
    overflow: hidden;
    pointer-events: none;
    border-radius: var(--r-screen) 0 0 0;
    mask-image: linear-gradient(#000 0, #000 24%, transparent);
    animation: fadein 1.4s ease both;
  }
  .aur.out {
    animation: fadeout 1.4s ease both;
  }
  :global(:root[data-lv]) .aur {
    display: block;
  }
  i {
    position: absolute;
    border-radius: 50%;
    opacity: var(--o, 1);
    left: var(--x);
    top: calc(var(--y, 0px) - 320px);
    width: max(48%, 360px);
    height: 680px;
    --al: var(--aur, 0%);
    background: radial-gradient(
      closest-side,
      color-mix(in oklch, var(--c) var(--al), transparent),
      color-mix(in oklch, var(--c) calc(var(--al) * 0.86), transparent) 22%,
      color-mix(in oklch, var(--c) calc(var(--al) * 0.5), transparent) 48%,
      color-mix(in oklch, var(--c) calc(var(--al) * 0.16), transparent) 74%,
      transparent
    );
    animation: drift var(--t, 23s) ease-in-out infinite alternate;
    animation-play-state: var(--gplay, running);
    will-change: transform;
  }
  i.lo {
    display: none;
  }
  :global(:root[data-tone="night"]) i:nth-child(3) {
    opacity: calc(var(--o, 1) * 0.5);
  }
  /* Vivid: the light lies under the whole sheet. */
  :global(:root[data-live="2"]) .aur {
    height: auto;
    bottom: 0;
    border-radius: var(--r-screen) 0 0 var(--r-screen);
    mask-image: linear-gradient(#000 0, #000 90px, rgba(0, 0, 0, 0.5) 480px, rgba(0, 0, 0, 0.5));
  }
  :global(:root[data-live="2"]) i.lo {
    display: block;
  }
  @media (max-width: 720px) {
    .aur {
      height: 360px;
      border-radius: var(--r-screen) var(--r-screen) 0 0;
    }
  }
</style>
