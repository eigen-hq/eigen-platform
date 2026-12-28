<script lang="ts">
  // The settings, beside the page one is on: there is no page of them. Its tabs
  // slide as a page's; all of them stay there, so what one began in one is kept.
  import { grid } from "$lib/grid";
  import ResetIcon from "phosphor-svelte/lib/ArrowCounterClockwiseIcon";
  import OutIcon from "phosphor-svelte/lib/SignOutIcon";
  import * as Sidebar from "$lib/components/ui/sidebar";
  import Panel from "../parts/Panel.svelte";
  import { motion, theme, tiles } from "../shell/look.svelte";
  import { SETTINGS } from "../shell/places";
  import { router, settingsAt } from "../shell/router.svelte";
  import { leave } from "../shell/session.svelte";
  import Appearance from "./Appearance.svelte";
  import Updates from "./Updates.svelte";
  import Does from "./Does.svelte";
  import You from "./You.svelte";

  const views = { you: You, appearance: Appearance, updates: Updates };
  const tab = $derived(SETTINGS.find((s) => s.id === router.settings) ?? SETTINGS[0]!);
  const bar = Sidebar.useSidebar();

  const kept = [theme, tiles, motion];
  const asItCame = $derived(bar.open && kept.every((c) => c.value === c.standard));
  function reset() {
    kept.forEach((c) => c.reset());
    bar.setOpen(true);
  }
</script>

<Panel title="Settings" tab={tab.id} tabs={SETTINGS.map((s) => ({ ...s, href: settingsAt(s.id) }))}>
  {#each SETTINGS as s (s.id)}
    {@const View = views[s.id]}
    <div {@attach grid} class={["flex flex-col gap-1", s !== tab && "hidden"]}><View /></div>
  {/each}
  {#snippet foot()}
    {#if tab.id === "appearance"}
      <Does label="Reset to default" icon={ResetIcon} off={asItCame} does={reset} />
    {:else if tab.id === "you"}
      <Does label="Sign out" icon={OutIcon} does={leave} />
    {/if}
  {/snippet}
</Panel>
