<script lang="ts">
  // The living lines of a picture (E-584), on a canvas under its nodes.
  import { strings, type Strand } from "./strings";
  let { strands, width, area, reach, onnear }: { strands: Strand[]; width: number; area?: HTMLElement; reach?: number; onnear?: (id: string) => void } = $props();
  let cv = $state<HTMLCanvasElement>();
  let lines = $state.raw<ReturnType<typeof strings>>();
  $effect(() => {
    if (!cv) return;
    const s = strings(cv, { width, area, reach, near: (id) => onnear?.(id) });
    lines = s;
    return s.stop;
  });
  $effect(() => lines?.set(strands));
</script>

<canvas bind:this={cv} aria-hidden="true"></canvas>

<style>
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
    pointer-events: none;
  }
</style>
