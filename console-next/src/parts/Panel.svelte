<script lang="ts">
  // What is open, over the page at its right, laid out as Eigen Office's: first its
  // own name and the way to close it, then its tabs where it has any, then what
  // there is to say: its facts, then parts under a line that names them. At the foot
  // what one does with it, as icons (`Tool`). On a small screen it is a sheet.
  import { grid } from "$lib/grid";
  import type { Snippet } from "svelte";
  import CloseIcon from "phosphor-svelte/lib/XIcon";
  import { Button } from "$lib/components/ui/button";
  import { closed, follow, go, router } from "../shell/router.svelte";
  import { panelIn, panelOut } from "../shell/slide";
  import Stage from "./Stage.svelte";
  import Tabs, { type Tab } from "./Tabs.svelte";

  let { title, mark, tabs = [], tab = "", children, foot }: { title: string; mark?: Snippet; tabs?: Tab[]; tab?: string; children: Snippet; foot?: Snippet } = $props();
</script>

<svelte:window
  onkeydown={(e) => {
    if (e.key === "Escape" && !e.defaultPrevented) go(closed());
  }}
/>

<aside
  aria-label={title}
  data-panel
  in:panelIn
  out:panelOut
  class="panel-glass fixed inset-x-0 bottom-0 z-40 flex max-h-[85dvh] flex-col overflow-hidden rounded-t-3xl pt-2 pb-2 md:inset-y-0 md:right-0 md:left-auto md:max-h-none md:w-panel md:rounded-l-3xl md:rounded-r-none"
>
  <!-- A title of two lines takes two rows. -->
  <div {@attach grid} class="shrink-0">
    <header class="flex items-start gap-2 pr-3 pl-4">
      {#if mark}<span class="flex h-8 w-6 shrink-0 items-center justify-center pointer-coarse:h-9">{@render mark()}</span>{/if}
      <!-- In full: a sentence that asks for a yes has to be read to its end. -->
      <h2 class="min-w-0 flex-1 py-1 text-lg leading-6 font-semibold wrap-anywhere pointer-coarse:py-1.5">{title}</h2>
      <Button variant="ghost" size="icon" class="pointer-coarse:size-9" href={closed()} onclick={follow as never} aria-label="Close" title="Close (Esc)"><CloseIcon /></Button>
    </header>
  </div>
  {#if tabs.length}<div class="mt-1 h-8 shrink-0 px-3 pointer-coarse:h-9"><Tabs {tabs} at={tab} label={title} /></div>{/if}
  <Stage of={router.open ?? ""} at={tabs.findIndex((t) => t.id === tab)} class="mt-1 px-3 pb-3">{@render children()}</Stage>
  {#if foot}<footer class="flex shrink-0 items-center gap-1 px-3">{@render foot()}</footer>{/if}
</aside>
