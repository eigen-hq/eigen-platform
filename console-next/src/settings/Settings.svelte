<script lang="ts">
  // The settings, beside the page one is on: there is no page of them. Its tabs
  // slide as a page's; all of them stay there, so what one began in one is kept.
  import { tick } from "svelte";
  import ResetIcon from "phosphor-svelte/lib/ArrowCounterClockwiseIcon";
  import * as Sidebar from "$lib/components/ui/sidebar";
  import Panel from "../parts/Panel.svelte";
  import { motion, theme, tiles } from "../shell/look.svelte";
  import { SETTINGS } from "../shell/places";
  import { follow, router, settingsAt } from "../shell/router.svelte";
  import { copy, swap } from "../shell/slide";
  import Appearance from "./Appearance.svelte";
  import Updates from "./Updates.svelte";
  import You from "./You.svelte";

  const views = { you: You, appearance: Appearance, updates: Updates };
  const ids: string[] = SETTINGS.map((s) => s.id);
  const tab = $derived(SETTINGS.find((s) => s.id === router.settings) ?? SETTINGS[0]!);
  const bar = Sidebar.useSidebar();

  let stage = $state<HTMLElement>();
  let was: string | undefined;
  $effect.pre(() => {
    const now = tab.id, before = was;
    was = now;
    if (!stage || !before || before === now) return;
    const list = stage, picture = copy(list), box = list.parentElement!.parentElement!, top = box.scrollTop;
    void tick().then(() => {
      box.scrollTop = 0;
      swap(list, picture, Math.sign(ids.indexOf(now) - ids.indexOf(before)), -top);
    });
  });

  const kept = [theme, tiles, motion];
  const asItCame = $derived(bar.open && kept.every((c) => c.value === c.standard));
  function reset() {
    kept.forEach((c) => c.reset());
    bar.setOpen(true);
  }
</script>

<Panel title="Settings">
  {#snippet tabs()}
    <nav aria-label="Settings" class="line-tabs no-scrollbar max-w-full overflow-x-auto overflow-y-hidden">
      {#each SETTINGS as s (s.id)}
        {@const here = s === tab}
        <a href={settingsAt(s.id)} onclick={follow} aria-current={here ? "page" : undefined} data-picked={here ? "" : undefined} class="line-tab"><s.icon />{s.label}</a>
      {/each}
    </nav>
  {/snippet}
  <!-- What goes and what comes lie over each other in here, both inside the panel's edge. -->
  <div class="relative">
    <div bind:this={stage}>
      {#each SETTINGS as s (s.id)}
        {@const View = views[s.id]}
        <div class={["flex flex-col gap-1", s !== tab && "hidden"]}><View /></div>
      {/each}
    </div>
  </div>
  {#snippet foot()}
    {#if tab.id === "appearance"}
      <button type="button" onclick={reset} disabled={asItCame} class="flex h-8 w-full items-center justify-between rounded-lg px-1 text-sm outline-none enabled:cursor-pointer enabled:hover:bg-foreground/8 focus-visible:ring-3 focus-visible:ring-ring/50 disabled:opacity-50 pointer-coarse:h-9">
        Reset to default<ResetIcon class="size-4 text-muted-foreground" />
      </button>
    {/if}
  {/snippet}
</Panel>
