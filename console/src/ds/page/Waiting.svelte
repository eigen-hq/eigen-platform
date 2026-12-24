<script lang="ts">
  // A page that still reads (E-584): its sign, made of light, and what it
  // does in a few words. It shows only when the cell takes a moment, and
  // flies apart when the page is there. Beside a heading that already
  // stands (Start), it comes without its own.
  import { onMount } from "svelte";
  import { signOf } from "../../shell/nav";
  import { icons, type IconName } from "@cell/ui/icons";
  import { moves } from "../alive";
  import { gather } from "../viz/gather";

  let { title = "", icon, height = 420 }: { title?: string; icon?: IconName; height?: number } = $props();

  let cv = $state<HTMLCanvasElement>(), box = $state<HTMLElement>();
  let light: ReturnType<typeof gather> | undefined;
  const born = performance.now();
  onMount(() => {
    light = gather(cv!, { d: icons[icon ?? signOf(location.pathname)], box: 256 });
    return () => light?.stop();
  });
  // Leaves the place to the page at once and flies apart over it; one that never showed just goes.
  function leave(node: HTMLElement) {
    if (!moves() || performance.now() - born < SHOWS + 80) return { duration: 0 };
    const r = node.getBoundingClientRect(), p = node.offsetParent?.getBoundingClientRect();
    node.style.cssText += `;position:absolute;z-index:2;pointer-events:none;left:${r.left - (p?.left ?? 0)}px;top:${r.top - (p?.top ?? 0)}px;width:${r.width}px`;
    light?.release();
    return { duration: 480 };
  }
  const SHOWS = 160;
</script>

<div class="wt" bind:this={box} data-waiting aria-busy="true" role="status" out:leave>
  {#if title}<h1 class="h1 agentv">{title}</h1>{:else}<span class="vh">Reading</span>{/if}
  <canvas bind:this={cv} aria-hidden="true" style:height="{height}px"></canvas>
</div>

<style>
  .wt {
    animation: fadein 0.35s 0.16s ease backwards;
  }
  .h1 {
    display: inline-block;
    margin: 0;
    padding: calc(var(--s8) + var(--s4)) var(--pad) 0.1em;
    font-size: var(--t-hero);
    font-weight: 700;
    letter-spacing: var(--tr-d);
    line-height: 1.05;
  }
  canvas {
    display: block;
    width: 100%;
  }
  @media (max-width: 720px) {
    .h1 {
      padding: var(--s6) var(--s4) 0.1em;
    }
  }
</style>
