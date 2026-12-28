<script lang="ts">
  // The head of a page, over its picture (shell/Cover.svelte): the way back and
  // forward and the path beside the mark, a free row, the title beside the first place.
  import type { Snippet } from "svelte";
  import BackIcon from "phosphor-svelte/lib/CaretLeftIcon";
  import OnIcon from "phosphor-svelte/lib/CaretRightIcon";
  import * as Sidebar from "$lib/components/ui/sidebar";
  import CoverMenu from "../shell/CoverMenu.svelte";
  import { coverOf } from "../shell/covers.svelte";
  import { placeOf } from "../shell/places";
  import { follow, router } from "../shell/router.svelte";

  let { title, here = title, above, mark }: { title: string; /** What it is called in the path. */ here?: string; /** What it belongs to. */ above?: { label: string; href: string }; mark?: Snippet } = $props();

  const place = $derived(placeOf(router.path));
  /** What one reads on a picture of their own; on ours it is the page's. */
  const ink = $derived.by(() => {
    const cover = place && coverOf(place.href);
    return cover && "ink" in cover ? cover.ink : undefined;
  });
  const step = "keyed flex size-8 items-center justify-center rounded-lg text-foreground enabled:cursor-pointer disabled:opacity-50 [&_svg]:size-4";
</script>

<div data-ink={ink} class="page-head gives-way flex h-8 shrink-0 items-center gap-2 pl-0.5 pointer-coarse:h-9">
  <Sidebar.Trigger size="icon" class="md:hidden" />
  <div role="group" aria-label="Where you were" class="flex shrink-0 max-md:hidden">
    <button type="button" class={step} disabled={!router.back} onclick={() => history.back()} aria-label="Back" title="Back"><BackIcon /></button>
    <button type="button" class={step} disabled={!router.forward} onclick={() => history.forward()} aria-label="Forward" title="Forward"><OnIcon /></button>
  </div>
  <nav aria-label="Path" class="min-w-0">
    <ol class="flex items-center gap-1.5 text-sm text-foreground">
      {#if above}
        <li class="flex shrink-0 items-center gap-1"><a href={above.href} onclick={follow} class="keyed rounded-sm hover:underline">{above.label}</a><OnIcon class="size-3.5 shrink-0" /></li>
      {/if}
      <li class="min-w-0 truncate" aria-current="page">{here}</li>
    </ol>
  </nav>
  {#if place}<CoverMenu place={place.href} />{/if}
</div>

<header class="gives-way mt-10 flex h-8 shrink-0 items-center gap-3 pl-2.5 pointer-coarse:h-9">
  {#if mark}<span class="flex shrink-0 [&>*]:size-7">{@render mark()}</span>{/if}
  <h1 class="min-w-0 truncate text-2xl font-semibold tracking-tight" {title}>{title}</h1>
</header>

<style>
  [data-ink="light"] {
    --foreground: oklch(0.985 0 0);
    color: var(--foreground);
  }
  [data-ink="dark"] {
    --foreground: oklch(0.145 0 0);
    color: var(--foreground);
  }
</style>
