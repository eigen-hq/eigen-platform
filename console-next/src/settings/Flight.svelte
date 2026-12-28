<script lang="ts">
  // How long a movement takes, to look at: a paper plane in one's own colour crosses
  // the row in that time whenever another one is picked, its trail behind it.
  import PlaneIcon from "phosphor-svelte/lib/PaperPlaneRightIcon";
  import { EASE, time } from "../shell/slide";
  import { motion } from "../shell/look.svelte";

  const WAVES = 1.5 * 2 * Math.PI;
  const at = Array.from({ length: 61 }, (_, i) => i / 60);
  const height = (part: number) => 20 * Math.sin(part * WAVES);
  const trail = `M${at.map((p) => `${p * 100} ${(50 - height(p)).toFixed(2)}`).join("L")}`;
  const flight = at.map((p) => ({ transform: `translateX(${p * 100}%) translateY(${-height(p)}%) rotate(${-14 * Math.cos(p * WAVES)}deg)` }));

  let way: HTMLElement, plane: HTMLElement, behind: SVGElement;
  let flown = motion.value;
  $effect(() => {
    if (motion.value === flown) return;
    flown = motion.value;
    // The curve of all movements over the whole way, not from wave to wave.
    const timing = { duration: time(), easing: EASE };
    way.getAnimations({ subtree: true }).forEach((a) => a.cancel());
    plane.animate(flight, timing);
    behind.animate([{ clipPath: "inset(0 100% 0 0)" }, { clipPath: "inset(0 0% 0 0)" }], timing);
  });
</script>

<div bind:this={way} aria-hidden="true" class="pointer-events-none relative h-8 basis-full pr-5 pointer-coarse:h-9">
  <div class="relative size-full">
    <svg bind:this={behind} viewBox="0 0 100 100" preserveAspectRatio="none" class="absolute inset-0 size-full text-muted-foreground">
      <path d={trail} fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-dasharray="1 6" vector-effect="non-scaling-stroke" />
    </svg>
    <!-- As wide as the way, so its percents are of the way; the plane sits at its start. -->
    <div bind:this={plane} class="plane absolute inset-0"><span class="flex h-full w-5 items-center"><PlaneIcon weight="fill" class="size-5 text-(--own)" /></span></div>
  </div>
</div>

<style>
  .plane {
    transform: translateX(100%) rotate(14deg);
    transform-origin: 0.625rem 50%;
  }
</style>
