<script lang="ts">
  // A line between two things, alive as on the Map (E-584, E-587): light runs
  // through it where it works, it stands still where nothing runs, it is red
  // where it is broken, and the pointer plucks it. It fills the place it is
  // given and never moves what is around it.
  import Strands from "./Strands.svelte";
  import type { Strand } from "./strings";
  import { hue as byPlace } from "./Wires.svelte";

  let { state: is = "works", both = false, dashed = false, back = false, down = false, color, size = 28 }: {
    /** works: light runs; rest: it is there, nothing runs; cut: it does not work. */
    state?: "works" | "rest" | "cut";
    /** It is asked and answered. */
    both?: boolean;
    /** It leaves the cell. */
    dashed?: boolean;
    /** The light runs from right to left, or upward. */
    back?: boolean;
    /** From top to bottom instead of left to right. */
    down?: boolean;
    /** Its own color, at rest too; without one it takes one between green and blue, by its place on the page, while light runs. */
    color?: string;
    /** How much room it has to swing, in pixels. */
    size?: number;
  } = $props();
  let w = $state(0), h = $state(0), host = $state<HTMLElement>();
  const d = $derived.by(() => {
    const [a, b] = down ? [`${w / 2} 2`, `${w / 2} ${h - 2}`] : [`2 ${h / 2}`, `${w - 2} ${h / 2}`];
    return back ? `M${b}L${a}` : `M${a}L${b}`;
  });
  const hue = $derived(color ?? (host && w ? byPlace((host.getBoundingClientRect().left + w / 2) / innerWidth) : undefined));
  const strands = $derived<Strand[]>(w > 4 && h > 4 ? [{ id: "a", d, both, dashed, color: hue, flow: is === "works" ? 0.5 : 0, look: is === "cut" ? "cut" : is === "works" || color ? "lit" : undefined }] : []);
</script>

<span class="th" class:down bind:this={host} bind:clientWidth={w} bind:clientHeight={h} style:--size="{size}px" aria-hidden="true">{#if w}<Strands {strands} width={w} area={host} />{/if}</span>

<style>
  .th {
    position: relative;
    display: block;
    flex: 1 1 0;
    align-self: center;
    min-width: 16px;
    height: var(--size);
    margin-block: calc(var(--size) / -2);
  }
  .down {
    align-self: stretch;
    width: var(--size);
    min-width: 0;
    height: auto;
    min-height: 16px;
    margin-block: 0;
    margin-inline: calc(var(--size) / -2);
  }
</style>
