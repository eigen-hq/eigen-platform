<script lang="ts">
  // What is open, beside the list: its name and the way to close it, then
  // what there is to say, in rows of the same grid. On a small screen it
  // lies over the page.
  import type { Snippet } from "svelte";
  import CloseIcon from "phosphor-svelte/lib/XIcon";
  import { Button } from "$lib/components/ui/button";
  import { follow, go, opened } from "../shell/router.svelte";

  let { title, mark, children, foot }: { title: string; mark?: Snippet; children: Snippet; foot?: Snippet } = $props();
</script>

<svelte:window
  onkeydown={(e) => {
    if (e.key === "Escape" && !e.defaultPrevented) go(opened());
  }}
/>

<aside aria-label={title} class="panel flex w-96 shrink-0 flex-col rounded-l-3xl bg-background pt-2 pb-2 shadow-[0_0_2rem_rgb(0_0_0/0.08)] ring-1 ring-foreground/8 max-lg:fixed max-lg:inset-y-0 max-lg:right-0 max-lg:z-20 max-lg:max-w-full dark:bg-card">
  <header class="flex h-8 shrink-0 items-center gap-3 pr-3 pl-4 pointer-coarse:h-9">
    {#if mark}<span class="flex w-6 shrink-0 items-center justify-center">{@render mark()}</span>{/if}
    <h2 class="min-w-0 flex-1 truncate text-lg font-semibold" {title}>{title}</h2>
    <Button variant="ghost" size="icon" href={opened()} onclick={follow as never} aria-label="Close" title="Close (Esc)"><CloseIcon /></Button>
  </header>
  <div class="no-scrollbar mt-1 flex min-h-0 flex-1 flex-col gap-1 overflow-y-auto px-3 pb-3 text-sm *:shrink-0">
    {@render children()}
  </div>
  {#if foot}<footer class="flex shrink-0 items-center gap-2 px-3 pb-1">{@render foot()}</footer>{/if}
</aside>

<style>
  .panel {
    animation: in 300ms cubic-bezier(0.4, 0, 0.2, 1);
  }
  @keyframes in {
    from {
      transform: translateX(100%);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .panel {
      animation: none;
    }
  }
</style>
