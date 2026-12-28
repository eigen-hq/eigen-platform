<script lang="ts">
  // What is open, beside the list: its name and the way to close it, then
  // what there is to say, in rows of the same grid. On a small screen it
  // lies over the page.
  import type { Snippet } from "svelte";
  import CloseIcon from "phosphor-svelte/lib/XIcon";
  import { Button } from "$lib/components/ui/button";
  import { follow, go, opened } from "../shell/router.svelte";
  import { panelIn, panelOut } from "../shell/slide";

  let { title, mark, tabs, children, foot }: { title: string; mark?: Snippet; tabs?: Snippet; children: Snippet; foot?: Snippet } = $props();
</script>

<svelte:window
  onkeydown={(e) => {
    if (e.key === "Escape" && !e.defaultPrevented) go(opened());
  }}
/>

<aside
  aria-label={title}
  data-panel
  in:panelIn
  out:panelOut
  class="panel-glass fixed inset-x-0 bottom-0 z-40 flex max-h-[85dvh] flex-col overflow-hidden rounded-t-3xl pt-2 pb-2 md:inset-y-0 md:right-0 md:left-auto md:max-h-none md:w-panel md:rounded-l-3xl md:rounded-r-none"
>
  <header class="flex h-8 shrink-0 items-center gap-3 pr-3 pl-4 pointer-coarse:h-9">
    {#if mark}<span class="flex w-6 shrink-0 items-center justify-center">{@render mark()}</span>{/if}
    <h2 class="min-w-0 flex-1 truncate text-lg font-semibold" {title}>{title}</h2>
    <Button variant="ghost" size="icon" href={opened()} onclick={follow as never} aria-label="Close" title="Close (Esc)"><CloseIcon /></Button>
  </header>
  {#if tabs}<div class="mt-1 h-8 shrink-0 px-3 pointer-coarse:h-9">{@render tabs()}</div>{/if}
  <div class="no-scrollbar relative mt-1 flex min-h-0 flex-1 flex-col gap-1 overflow-x-hidden overflow-y-auto px-3 pb-3 text-sm *:shrink-0">
    {@render children()}
  </div>
  {#if foot}<footer class="flex shrink-0 items-center gap-2 px-3">{@render foot()}</footer>{/if}
</aside>
