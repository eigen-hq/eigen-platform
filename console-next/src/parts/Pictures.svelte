<script lang="ts">
  // Pictures to leaf through, as Eigen Office shows a file's pages in its panel: as
  // high (in whole rows), as round and with the same arrows. The next one looks in at the edge, so one
  // sees that there is more where nothing hovers.
  import BackIcon from "phosphor-svelte/lib/CaretLeftIcon";
  import OnIcon from "phosphor-svelte/lib/CaretRightIcon";
  import { sideways } from "$lib/sideways";
  import { Button } from "$lib/components/ui/button";
  import { time } from "../shell/slide";
  let { of, sources }: { /** Whose they are. */ of: string; sources: string[] } = $props();

  let strip = $state<HTMLElement>();
  let before = $state(false), after = $state(false);
  const look = () => {
    if (!strip) return;
    before = strip.scrollLeft > 1;
    after = strip.scrollLeft < strip.scrollWidth - strip.clientWidth - 1;
  };
  // They get their width once they are there.
  $effect(() => {
    if (!strip) return;
    const room = new ResizeObserver(look);
    for (const e of [strip, ...strip.children]) room.observe(e);
    return () => room.disconnect();
  });
  function turn(by: 1 | -1) {
    if (!strip) return;
    const starts = [...strip.children].map((e) => (e as HTMLElement).offsetLeft);
    const now = strip.scrollLeft;
    const to = by > 0 ? starts.find((x) => x > now + 1) : starts.findLast((x) => x < now - 1);
    strip.scrollTo({ left: to ?? now, behavior: time() ? "smooth" : "instant" });
  }
  const step = "absolute inset-y-0 my-auto rounded-full opacity-0 group-hover:opacity-100 focus-visible:opacity-100 disabled:invisible pointer-coarse:hidden dark:bg-background dark:hover:bg-muted";
</script>

<section aria-label="Pictures of {of}" class="group @container relative overflow-hidden rounded-xl">
  <div bind:this={strip} {@attach sideways} onscroll={look} class="no-scrollbar relative flex snap-x snap-mandatory gap-2 overflow-x-auto overflow-y-hidden overscroll-x-contain">
    {#each sources as src, i (src)}
      <img {src} alt="Picture {i + 1} of {sources.length}" draggable="false" class="h-[calc(round(min(40dvh,57cqw)+0.25rem,var(--line))-0.25rem)] max-w-full shrink-0 snap-start rounded-xl bg-muted object-contain outline -outline-offset-1 outline-foreground/10 [aspect-ratio:auto_16/10]" />
    {/each}
  </div>
  {#if sources.length > 1}
    <Button variant="outline" size="icon-sm" class="{step} left-2" disabled={!before} onclick={() => turn(-1)} aria-label="Previous picture" title="Previous picture"><BackIcon /></Button>
    <Button variant="outline" size="icon-sm" class="{step} right-2" disabled={!after} onclick={() => turn(1)} aria-label="Next picture" title="Next picture"><OnIcon /></Button>
  {/if}
</section>
