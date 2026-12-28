<script lang="ts">
  // The side bar, laid out as Eigen Office's: the mark, the places, and at the
  // foot what folds it to its icons and the settings. Its parts are shadcn's.
  //
  // It folds as Office's does: only its edge moves. What is in it stays laid out
  // at the open width and is covered as the edge comes, uncovered as it goes; the
  // ground of the picked place ends where the bar does. The look of the folded
  // bar (a row as wide as its icon) comes once the edge has arrived (`late`).
  import SettingsIcon from "phosphor-svelte/lib/GearSixIcon";
  import LanguageIcon from "phosphor-svelte/lib/TranslateIcon";
  import { LANG, LANGUAGES, speak, type Language } from "$lib/language";
  import { Button } from "$lib/components/ui/button";
  import * as Menu from "$lib/components/ui/dropdown-menu";
  import * as Sidebar from "$lib/components/ui/sidebar";
  import Dot from "../parts/Dot.svelte";
  import Mark from "./Mark.svelte";
  import { GROUPS, SETTINGS, placeOf, comingAt, type Place } from "./places";
  import { closed, follow, router, settingsAt } from "./router.svelte";

  const bar = Sidebar.useSidebar();
  const late = "duration-0 group-data-[collapsible=icon]:delay-(--fold-ms)";
  const here = $derived(placeOf(router.path));
  // Where the ground of the picked place lies, in px from the first row's top.
  let rows = $state<HTMLElement>();
  let down = $state<number>();
  $effect(() => {
    const picked = here && rows?.querySelector<HTMLElement>("[aria-current]");
    down = picked && rows ? picked.getBoundingClientRect().top - rows.getBoundingClientRect().top : undefined;
  });
  const go = (e: MouseEvent & { currentTarget: EventTarget & HTMLAnchorElement }) => {
    follow(e);
    bar.setOpenMobile(false);
  };
</script>

<!-- The dot stands at the row's end; folded, at the icon's corner. -->
{#snippet inside(p: Place)}<p.icon /><Dot of={comingAt(p)} class="{late} absolute top-[13px] right-2.5 transition-[top,right] group-data-[collapsible=icon]:top-1 group-data-[collapsible=icon]:right-1" /><span>{p.label}</span>{/snippet}

<!-- The places; a second time in the ground's own ink, only to look at (`lit`). -->
{#snippet places(lit: boolean)}
  {#each GROUPS as group (group.places[0]!.href)}
    <!-- A group's name takes one row like a place: the bar and the page beside it stand on the same lines. -->
    <Sidebar.Group class="gap-1 px-2 py-0">
      <!-- Folded, its name goes and its room stays: no row moves up or down. -->
      {#if group.label}<Sidebar.GroupLabel class="{late} group-data-[collapsible=icon]:mt-0">{group.label}</Sidebar.GroupLabel>{/if}
      <Sidebar.Menu class="gap-1">
        {#each group.places as p (p.href)}
          <Sidebar.MenuItem>
            <Sidebar.MenuButton
              tooltipContent={lit ? undefined : p.label}
              class={["relative", late, lit ? "text-primary-foreground" : "text-muted-foreground [&_svg]:text-foreground"].join(" ")}
            >
              {#snippet child({ props })}
                {#if lit}
                  <div {...props}>{@render inside(p)}</div>
                {:else}
                  <a {...props} type={undefined} href={p.href} aria-current={p === here ? "page" : undefined} onclick={go}>{@render inside(p)}</a>
                {/if}
              {/snippet}
            </Sidebar.MenuButton>
          </Sidebar.MenuItem>
        {/each}
      </Sidebar.Menu>
    </Sidebar.Group>
  {/each}
{/snippet}

<Sidebar.Root collapsible="icon" class="overflow-x-clip border-none">
  <!-- Under the mark a row stays free, as in Office: the places begin in the third. Folded, it is no
       wider than the bar: Safari gives a trackpad's gestures to what lies over the page, even where
       that is clipped, so the tabs beside the bar would not go sideways. -->
  <Sidebar.Header class="min-w-(--sidebar-width) pb-8 transition-[min-width] {late} group-data-[collapsible=icon]:min-w-0">
    <Sidebar.MenuButton class="{late} hover:bg-transparent active:bg-transparent">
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

  <Sidebar.Content class="@container relative isolate overflow-x-hidden group-data-[collapsible=icon]:overflow-y-auto">
    <nav bind:this={rows} aria-label="Main" class="flex min-w-(--sidebar-width) flex-col gap-1 py-2">{@render places(false)}</nav>
    <!-- The ground of the place one is on: one for all rows, so it glides to the next. In it lie
         the same rows in light ink, in the same spot: words turn light only where it is just now. -->
    {#if down !== undefined}
      <div class="ground" style:--down="{down}px" inert aria-hidden="true">
        <div class="lit flex flex-col gap-1 py-2">{@render places(true)}</div>
      </div>
    {/if}
  </Sidebar.Content>

  <!-- Folded, the settings and the language go up over the fold button, along with the edge. -->
  <Sidebar.Footer class="relative group-data-[collapsible=icon]:pt-20">
    {#if !bar.isMobile}
      <Sidebar.Trigger
        size="icon"
        class="text-muted-foreground aria-expanded:not-hover:not-focus-visible:bg-transparent aria-expanded:not-hover:text-muted-foreground"
        aria-expanded={bar.open}
        title={bar.open ? "Fold the side bar" : "Unfold the side bar"}
      />
    {/if}
    <Button
      size="icon"
      variant={router.settings ? "default" : "ghost"}
      class={["settings", router.settings ? "" : "text-muted-foreground"].join(" ")}
      href={router.settings ? closed() : settingsAt(SETTINGS[0]!.id)}
      title="Settings"
      aria-label="Settings"
      aria-expanded={!!router.settings}
      onclick={go as never}
    >
      <SettingsIcon />
      <Dot of={{ lacks: SETTINGS.flatMap((s) => s.soon ?? s.lacks ?? []) }} class="absolute top-1 right-1" />
    </Button>
    <Menu.Root>
      <Menu.Trigger>
        {#snippet child({ props })}<Button {...props} size="icon" variant="ghost" class="language text-muted-foreground" title="Language" aria-label="Language"><LanguageIcon /></Button>{/snippet}
      </Menu.Trigger>
      <Menu.Content side="top" align="start" class="w-auto">
        <Menu.RadioGroup bind:value={() => LANG as string, (v) => void speak(v as Language)} aria-label="Language">
          {#each LANGUAGES as l (l.value)}<Menu.RadioItem value={l.value} closeOnSelect class="cursor-pointer pointer-coarse:min-h-9"><span lang={l.value}>{l.label}</span></Menu.RadioItem>{/each}
        </Menu.RadioGroup>
      </Menu.Content>
    </Menu.Root>
  </Sidebar.Footer>
</Sidebar.Root>

<style>
  :global {
    .settings,
    .language {
      position: absolute;
      bottom: 0.5rem;
      left: 2.75rem;
      transition:
        left var(--fold-ms) linear,
        bottom var(--fold-ms) linear;
    }
    .language {
      left: 5rem;
    }
    [data-collapsible="icon"] .settings {
      bottom: 2.75rem;
      left: 0.5rem;
    }
    [data-collapsible="icon"] .language {
      bottom: 5rem;
      left: 0.5rem;
    }
    [data-mobile="true"] .settings {
      left: 0.5rem;
    }
    [data-mobile="true"] .language {
      left: 2.75rem;
    }
    /* A length, so the ground and the rows in it move by it as one. */
    @property --down {
      syntax: "<length>";
      inherits: true;
      initial-value: 0px;
    }
  }
  /* As high as a row, as wide as the bar. */
  .ground {
    position: absolute;
    top: var(--down);
    left: 0.5rem;
    width: calc(100cqw - 1rem);
    height: 2rem;
    overflow: clip;
    pointer-events: none;
    border-radius: var(--radius-md);
    background: var(--primary);
    transition: --down var(--motion-ms) cubic-bezier(0.4, 0, 0.2, 1);
  }
  .lit {
    position: absolute;
    top: calc(-1 * var(--down));
    left: -0.5rem;
    width: max-content;
    min-width: var(--sidebar-width);
  }
  :global(nav:has([aria-current]:focus-visible)) + .ground {
    background: color-mix(in oklab, var(--primary) 85%, var(--background));
  }
</style>
