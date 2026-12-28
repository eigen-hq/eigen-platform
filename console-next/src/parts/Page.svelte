<script lang="ts">
  // A page as Eigen Office lays it out, each part a row of 32px on the side
  // bar's grid: the title beside the mark, a free row, the tabs beside the
  // first place, the list under them. What is open stands at the right.
  import type { Snippet } from "svelte";
  import FindIcon from "phosphor-svelte/lib/MagnifyingGlassIcon";
  import { Input } from "$lib/components/ui/input";
  import * as Sidebar from "$lib/components/ui/sidebar";
  import type { Failure } from "$lib/api/read.svelte";
  import { follow, router } from "../shell/router.svelte";
  import { placeOf } from "../shell/places";
  import Nothing from "./Nothing.svelte";

  let {
    note = "",
    find = $bindable(),
    findLabel = "Search",
    of,
    tools,
    children,
    panel,
  }: {
    /** Beside the title: how things stand, in a few words. */
    note?: string;
    /** What is searched for; left out, the page has no search. */
    find?: string;
    findLabel?: string;
    /** What the page shows: until all of it is there it says so, and what did not load. */
    of: { value: unknown; failure?: Failure; again: () => void }[];
    tools?: Snippet;
    children: Snippet;
    panel?: Snippet;
  } = $props();

  const place = $derived(placeOf(router.path));
  const missing = $derived(of.filter((r) => r.value === undefined));
  const failed = $derived(missing.find((r) => r.failure));
</script>

{#snippet search()}
  {#if find !== undefined}
    <label class="relative flex items-center">
      <FindIcon class="pointer-events-none absolute left-2.5 size-4 text-muted-foreground" />
      <Input type="search" bind:value={find} placeholder={findLabel} aria-label={findLabel} class="h-8 border-none bg-input/50 pl-8.5 shadow-none sm:w-52 pointer-coarse:h-9 dark:bg-input/30" />
    </label>
  {/if}
{/snippet}

<div class="flex h-svh min-w-0 flex-1 overflow-x-clip">
  <div class="flex min-w-0 flex-1 flex-col p-2 pb-0">
    <header class="flex h-8 shrink-0 items-center gap-3 pointer-coarse:h-9">
      <Sidebar.Trigger size="icon" class="-mr-1 md:hidden" />
      <h1 class="shrink-0 text-2xl font-semibold tracking-tight md:pl-2.5">{place?.label}</h1>
      <p class="min-w-0 truncate pt-1 text-sm text-muted-foreground">{note}</p>
    </header>
    <div class="mt-10 flex h-8 shrink-0 items-center gap-2 pointer-coarse:h-9">
      {#if place?.tabs}
        <nav aria-label={place.label} class="no-scrollbar tabs relative flex h-full min-w-0 items-center gap-1 overflow-x-auto">
          {#each place.tabs as t (t.href)}
            {@const here = t.href === router.path}
            <a
              href={t.href}
              onclick={follow}
              aria-current={here ? "page" : undefined}
              class={["tab flex h-full shrink-0 items-center gap-1.5 rounded-md px-2.5 text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:ring-inset", here ? "text-foreground" : "text-foreground/60 hover:text-foreground"]}
            >
              <t.icon class="size-4 shrink-0" />
              {t.label}
            </a>
          {/each}
          <div class="line"></div>
        </nav>
      {/if}
      <div class="ml-auto flex shrink-0 items-center gap-2">
        <div class="max-sm:hidden">{@render search()}</div>
        {@render tools?.()}
      </div>
    </div>
    <!-- A phone has no room for it beside the tabs. -->
    <div class="mt-1 sm:hidden">{@render search()}</div>
    <div class="no-scrollbar @container mt-1 min-h-0 flex-1 overflow-y-auto pb-8">
      {#if failed?.failure}
        <Nothing title={failed.failure.error} text={failed.failure.detail} again={() => missing.forEach((r) => r.again())} />
      {:else if !missing.length}
        {@render children()}
      {/if}
    </div>
  </div>
  {@render panel?.()}
</div>

<style>
  .tab[aria-current] {
    anchor-name: --tab;
  }
  /* The picked tab's line, one for all of them, so it glides to the next. */
  .line {
    position: absolute;
    position-anchor: --tab;
    bottom: 0;
    left: anchor(left);
    width: anchor-size(width);
    height: 2px;
    background: var(--foreground);
    transition:
      left 200ms ease-out,
      width 200ms ease-out;
  }
  @media (prefers-reduced-motion: reduce) {
    .line {
      transition: none;
    }
  }
</style>
