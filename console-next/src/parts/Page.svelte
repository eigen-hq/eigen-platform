<script lang="ts">
  // A page as Eigen Office lays it out, each part a row of 32px on the side
  // bar's grid: the path beside the mark, a free row, the title beside the first
  // place, the tabs and the search, then the list. What is open lies over it at the
  // right; the head's buttons give way to it, the list goes on under it.
  import { onMount, type Snippet } from "svelte";
  import BackIcon from "phosphor-svelte/lib/CaretLeftIcon";
  import OnIcon from "phosphor-svelte/lib/CaretRightIcon";
  import * as Sidebar from "$lib/components/ui/sidebar";
  import type { Failure } from "$lib/api/read.svelte";
  import CoverMenu from "../shell/CoverMenu.svelte";
  import { coverOf } from "../shell/covers.svelte";
  import { follow, router } from "../shell/router.svelte";
  import { placeOf } from "../shell/places";
  import { arrive, showPicked } from "../shell/slide";
  import There from "./There.svelte";
  import Search from "./Search.svelte";

  let {
    counts = {},
    find = $bindable(),
    findLabel = "Search",
    tools,
    of,
    children,
    panel,
  }: {
    /** How many there are behind a tab, by its address; none, and it says nothing. */
    counts?: Record<string, number>;
    /** What is searched for; left out, the page has no search. */
    find?: string;
    findLabel?: string;
    /** Beside the search, at its right. */
    tools?: Snippet;
    /** What the page shows: until all of it is there it says so, and what did not load. */
    of: { value: unknown; failure?: Failure; again: () => void }[];
    children: Snippet;
    panel?: Snippet;
  } = $props();

  const place = $derived(placeOf(router.path));
  /** The tab one is on, where it is not the place's own page. */
  const tab = $derived(place?.tabs?.find((t) => t.href === router.path && t.href !== place.href));
  const ready = $derived(of.every((r) => r.value !== undefined) || of.some((r) => r.value === undefined && r.failure));
  let searching = $state(false);
  /** What one reads on a picture of their own; on ours it is the page's. */
  const ink = $derived.by(() => {
    const cover = place && coverOf(place.href);
    return cover && "ink" in cover ? cover.ink : undefined;
  });

  let list: HTMLElement;
  let tabs = $state<HTMLElement>();
  let there = $state.raw(() => {});
  onMount(() => {
    there = arrive(router.path, list, tabs);
  });
  $effect(() => {
    if (ready) there();
  });
  // The counts and the font come later than the tabs, and make them wider.
  $effect(() => {
    const wider = new ResizeObserver(() => showPicked(tabs));
    for (const t of tabs?.children ?? []) wider.observe(t);
    return () => wider.disconnect();
  });

  const step = "flex size-8 items-center justify-center rounded-lg text-foreground outline-none enabled:cursor-pointer focus-visible:ring-3 focus-visible:ring-ring/50 disabled:opacity-50 [&_svg]:size-4";
</script>

<!-- Over the picture of its head (shell/Cover.svelte), so what stands there is in the full ink. -->
<div class="page relative flex h-svh min-w-0 flex-1 flex-col overflow-x-clip p-2 pb-0">
  <div data-ink={ink} class="gives-way flex h-8 shrink-0 items-center gap-2 pl-0.5 pointer-coarse:h-9">
    <Sidebar.Trigger size="icon" class="md:hidden" />
    <div role="group" aria-label="Where you were" class="flex shrink-0 max-md:hidden">
      <button type="button" class={step} disabled={!router.back} onclick={() => history.back()} aria-label="Back" title="Back"><BackIcon /></button>
      <button type="button" class={step} disabled={!router.forward} onclick={() => history.forward()} aria-label="Forward" title="Forward"><OnIcon /></button>
    </div>
    <nav aria-label="Path" class="min-w-0">
      <ol class="flex items-center gap-1.5 text-sm text-foreground">
        {#if place && tab}
          <li class="flex min-w-0 items-center gap-1"><a href={place.href} onclick={follow} class="truncate rounded-sm outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/50">{place.label}</a><OnIcon class="size-3.5 shrink-0" /></li>
        {/if}
        <li class="min-w-0 truncate" aria-current="page">{(tab ?? place)?.label}</li>
      </ol>
    </nav>
    {#if place}<CoverMenu place={place.href} />{/if}
  </div>

  <header class="gives-way mt-10 flex h-8 shrink-0 items-center pointer-coarse:h-9">
    <h1 class="min-w-0 truncate pl-2.5 text-2xl font-semibold tracking-tight">{place?.label}</h1>
  </header>

  <!-- There without tabs too, so every list begins in the same row. On a phone the open search takes it. -->
  <div class="gives-way mt-1 flex h-8 shrink-0 items-center gap-2 pointer-coarse:h-9">
    {#if place?.tabs}
      <nav bind:this={tabs} data-tabs aria-label={place.label} class={["line-tabs no-scrollbar min-w-0 overflow-x-auto overflow-y-hidden", searching && "max-sm:hidden"]}>
        {#each place.tabs as t (t.href)}
          {@const here = t.href === router.path}
          <a href={t.href} onclick={follow} aria-current={here ? "page" : undefined} data-picked={here ? "" : undefined} class="line-tab"><t.icon />{t.label}{#if counts[t.href]}<span class="font-mono tabular-nums">{counts[t.href]}</span>{/if}</a>
        {/each}
      </nav>
    {/if}
    <div class={["ml-auto flex h-full items-center gap-2", searching ? "min-w-0 max-sm:flex-1" : "shrink-0"]}>
      {#if find !== undefined}<Search bind:value={find} bind:open={searching} label={findLabel} />{/if}
      {@render tools?.()}
    </div>
  </div>

  <div class="relative mt-1 min-h-0 flex-1 overflow-x-clip">
    <div bind:this={list} data-list class="no-scrollbar @container relative h-full overflow-auto pb-8">
      <There {of} {children} />
      <div class="room"></div>
    </div>
  </div>
  {@render panel?.()}
</div>

<style>
  [data-ink="light"] {
    --foreground: oklch(0.985 0 0);
    color: var(--foreground);
  }
  [data-ink="dark"] {
    --foreground: oklch(0.145 0 0);
    color: var(--foreground);
  }
  .gives-way {
    transition: margin-right var(--motion-ms) cubic-bezier(0.4, 0, 0.2, 1);
  }
  /* Scrolled sideways, what lies under the panel comes out. */
  .room {
    position: absolute;
    top: 0;
    left: 100%;
    height: 1px;
  }
  @media (width >= 64rem) {
    :global(main:has([data-panel]:not([inert]))) .gives-way {
      margin-right: var(--spacing-panel);
    }
    :global(main:has([data-panel]:not([inert]))) .room {
      width: calc(var(--spacing-panel) + 1rem);
    }
  }
</style>
