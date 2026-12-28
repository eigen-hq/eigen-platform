<script lang="ts">
  // The side bar, laid out as Eigen Office's: the mark, the places, and at the
  // foot what folds it to its icons and the settings. Its parts are shadcn's.
  import { Button } from "$lib/components/ui/button";
  import * as Sidebar from "$lib/components/ui/sidebar";
  import Mark from "./Mark.svelte";
  import { GROUPS, SETTINGS, placeOf, type Place } from "./places";
  import { follow, router } from "./router.svelte";

  const bar = Sidebar.useSidebar();
  const here = $derived(placeOf(router.path));
  const go = (e: MouseEvent & { currentTarget: EventTarget & HTMLAnchorElement }) => {
    follow(e);
    bar.setOpenMobile(false);
  };
</script>

{#snippet row(p: Place)}
  {@const picked = p === here}
  <Sidebar.MenuItem>
    <Sidebar.MenuButton
      isActive={picked}
      tooltipContent={p.label}
      class={["ring-inset", picked ? "picked" : "text-muted-foreground [&_svg]:text-foreground"].join(" ")}
    >
      {#snippet child({ props })}
        <a {...props} type={undefined} href={p.href} aria-current={picked ? "page" : undefined} onclick={go}>
          <p.icon />
          <span>{p.label}</span>
        </a>
      {/snippet}
    </Sidebar.MenuButton>
  </Sidebar.MenuItem>
{/snippet}

<Sidebar.Root collapsible="icon" class="border-none">
  <!-- Under the mark a row stays free, as in Office: the places begin in the third. -->
  <Sidebar.Header class="pb-8">
    <Sidebar.MenuButton class="hover:bg-transparent active:bg-transparent">
      {#snippet child({ props })}
        <a {...props} href="/" aria-label="Eigen Console, start" onclick={go}>
          <Mark />
          <span class="flex items-center gap-3 pl-1 text-lg">
            <span class="font-semibold tracking-tight">Eigen</span>
            <span class="border-l pl-3 text-muted-foreground">Console</span>
          </span>
        </a>
      {/snippet}
    </Sidebar.MenuButton>
  </Sidebar.Header>

  <Sidebar.Content class="relative isolate">
    <nav aria-label="Main">
      {#each GROUPS as group (group.places[0]!.href)}
        <Sidebar.Group>
          <!-- Folded, its name goes and its room stays: no row moves up or down. -->
          {#if group.label}<Sidebar.GroupLabel class="group-data-[collapsible=icon]:mt-0">{group.label}</Sidebar.GroupLabel>{/if}
          <Sidebar.Menu class="gap-1">
            {#each group.places as p (p.href)}{@render row(p)}{/each}
          </Sidebar.Menu>
        </Sidebar.Group>
      {/each}
    </nav>
    {#if here && here !== SETTINGS}<div class="ground"></div>{/if}
  </Sidebar.Content>

  <Sidebar.Footer class="flex-row gap-1 group-data-[collapsible=icon]:flex-col-reverse">
    {#if !bar.isMobile}
      <Sidebar.Trigger
        size="icon"
        class="text-muted-foreground aria-expanded:not-hover:bg-transparent aria-expanded:not-hover:text-muted-foreground"
        aria-expanded={bar.open}
        title={bar.open ? "Fold the side bar" : "Unfold the side bar"}
      />
    {/if}
    <Button
      size="icon"
      variant={here === SETTINGS ? "default" : "ghost"}
      class={here === SETTINGS ? "" : "text-muted-foreground group-data-[collapsible=icon]:text-foreground"}
      href={SETTINGS.href}
      title={SETTINGS.label}
      aria-label={SETTINGS.label}
      aria-current={here === SETTINGS ? "page" : undefined}
      onclick={go as never}
    >
      <SETTINGS.icon />
    </Button>
  </Sidebar.Footer>
</Sidebar.Root>

<style>
  /* The ground of the place one is on: one for all rows, so it glides to the next. */
  :global([data-sidebar="menu-button"].picked) {
    anchor-name: --picked;
    &,
    &:hover,
    &:active {
      background: var(--primary);
      color: var(--primary-foreground);
    }
  }
  .ground {
    display: none;
  }
  @supports (anchor-name: --picked) {
    :global([data-sidebar="menu-button"].picked) {
      &,
      &:hover,
      &:active {
        background: transparent;
      }
    }
    .ground {
      display: block;
      position: absolute;
      position-anchor: --picked;
      inset: anchor(top) anchor(right) anchor(bottom) anchor(left);
      z-index: -1;
      border-radius: var(--radius-md);
      background: var(--primary);
      transition:
        top 200ms ease-out,
        bottom 200ms ease-out;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .ground {
      transition: none;
    }
  }
</style>
