<script lang="ts">
  // The layers of protection in small: the shells of the Security page.
  import { onMount } from "svelte";
  import { shield, type Frame } from "./shield";

  let { layers }: { layers: { label: string; done: boolean; note: string }[] } = $props();
  const said = $derived(`${layers.length} layers of protection, ${layers.filter((l) => l.done).length} complete`);

  const F: Frame = { w: 132, h: 66, out: 60, in: 14, base: 62, pad: 6, thick: 1.5, dense: 2.4, small: true };
  let cv = $state<HTMLCanvasElement>(), light: ReturnType<typeof shield> | undefined;
  // The outermost comes first there, last here.
  const now = $derived({ shells: layers.map((l) => ({ done: l.done, tone: "warn" as const })).reverse(), on: -1, caught: 0 });
  $effect(() => (void now, light?.kick()));
  onMount(() => ((light = shield(cv!, () => now, F)), () => light?.stop()));
</script>

<div class="va" role="img" aria-label={said} title={layers.map((l) => `${l.label}: ${l.note}`).join("\n")} style:width="{F.w}px" style:height="{F.h}px">
  <canvas bind:this={cv} aria-hidden="true" style:inset="-{F.pad}px" style:width="calc(100% + {F.pad * 2}px)" style:height="calc(100% + {F.pad * 2}px)"></canvas>
</div>

<style>
  .va {
    position: relative;
  }
  canvas {
    position: absolute;
    pointer-events: none;
  }
</style>
