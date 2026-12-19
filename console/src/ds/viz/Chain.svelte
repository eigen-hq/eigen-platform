<script lang="ts" module>
  /** works: light runs; rest: nothing runs yet; warn: still, behind something to look at; cut: broken. */
  export type Link = "works" | "rest" | "warn" | "cut";
</script>

<script lang="ts">
  // The threads between stops that stand at equal distances (E-587): light
  // runs as far as the way works. It fills a box from the middle of the first
  // stop to the middle of the last, and leaves the stops free.
  import Strands from "./Strands.svelte";
  import type { Strand } from "./strings";
  import { hue } from "./Wires.svelte";

  let { links, gap, down = false }: { links: Link[]; /** From a stop's middle to where its thread starts, in pixels. */ gap: number; /** From top to bottom. */ down?: boolean } = $props();
  let w = $state(0), h = $state(0), host = $state<HTMLElement>();
  const strands = $derived.by((): Strand[] => {
    const step = (down ? h : w) / links.length, mid = (down ? w : h) / 2;
    if (step - gap * 2 < 4) return [];
    return links.map((l, i) => {
      const [a, b] = [i * step + gap, (i + 1) * step - gap];
      return { id: `${i}`, d: down ? `M${mid} ${a}L${mid} ${b}` : `M${a} ${mid}L${b} ${mid}`, flow: l === "works" ? 0.5 : 0, look: l === "cut" ? "cut" : l === "rest" ? undefined : "lit", dashed: l === "rest" || l === "warn", color: l === "warn" ? "var(--warn)" : hue(i / links.length) };
    });
  });
</script>

<span bind:this={host} bind:clientWidth={w} bind:clientHeight={h} aria-hidden="true">{#if w}<Strands {strands} width={w} area={host?.parentElement?.parentElement ?? undefined} />{/if}</span>

<style>
  span {
    position: absolute;
    inset: 0;
    display: block;
    pointer-events: none;
  }
</style>
