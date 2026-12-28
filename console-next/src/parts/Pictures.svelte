<script lang="ts">
  // Pictures to leaf through, as Eigen Office shows a file's pages in its panel: Embla,
  // as high (in whole rows), as round and with the same arrows; its plugin follows two
  // fingers on a trackpad. The next one looks in at the edge, so one sees that there is
  // more where nothing hovers.
  import type { EmblaCarouselType } from "embla-carousel";
  import emblaCarouselSvelte from "embla-carousel-svelte";
  import { WheelGesturesPlugin } from "embla-carousel-wheel-gestures";
  import BackIcon from "phosphor-svelte/lib/CaretLeftIcon";
  import OnIcon from "phosphor-svelte/lib/CaretRightIcon";
  import { Button } from "$lib/components/ui/button";
  import { time } from "../shell/slide";
  let { of, sources }: { /** Whose they are. */ of: string; sources: string[] } = $props();

  let embla: EmblaCarouselType | undefined;
  let before = $state(false), after = $state(false);
  const plugins = [WheelGesturesPlugin()];
  const still = !time();
  const look = () => {
    before = embla?.canScrollPrev() ?? false;
    after = embla?.canScrollNext() ?? false;
  };
  function init(e: CustomEvent<EmblaCarouselType>) {
    embla = e.detail;
    embla.on("select", look).on("reInit", look);
    // Embla knows no "less motion": let go, the picture is there at once.
    if (still) embla.on("pointerUp", (it) => it.scrollTo(it.selectedScrollSnap(), true));
    look();
  }
  function onkeydown(e: KeyboardEvent) {
    if (e.metaKey || e.altKey || e.ctrlKey || (e.key !== "ArrowLeft" && e.key !== "ArrowRight")) return;
    e.preventDefault();
    if (e.key === "ArrowLeft") embla?.scrollPrev(still);
    else embla?.scrollNext(still);
  }
  const step = "absolute inset-y-0 my-auto rounded-full opacity-0 group-hover:opacity-100 focus-visible:opacity-100 disabled:invisible pointer-coarse:hidden dark:bg-background dark:hover:bg-muted";
</script>

<section class="group @container relative">
  <!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
  <div use:emblaCarouselSvelte={{ options: { align: "start", watchDrag: sources.length > 1 }, plugins }} onemblaInit={init} {onkeydown} role="group" aria-label="Pictures of {of}" tabindex="0" class="overflow-hidden rounded-xl outline-none focus-visible:ring-2 focus-visible:ring-foreground">
    <div class="flex touch-pan-y touch-pinch-zoom gap-2">
      {#each sources as src, i (src)}
        <img {src} alt="Picture {i + 1} of {sources.length}" draggable="false" class="h-picture max-w-full shrink-0 rounded-xl bg-muted object-contain outline -outline-offset-1 outline-foreground/10 select-none [aspect-ratio:auto_16/10]" />
      {/each}
    </div>
  </div>
  {#if sources.length > 1}
    <Button variant="outline" size="icon-sm" class="{step} left-2" disabled={!before} onclick={() => embla?.scrollPrev(still)} aria-label="Previous picture" title="Previous picture"><BackIcon /></Button>
    <Button variant="outline" size="icon-sm" class="{step} right-2" disabled={!after} onclick={() => embla?.scrollNext(still)} aria-label="Next picture" title="Next picture"><OnIcon /></Button>
  {/if}
</section>
