<script lang="ts">
  import type { Component } from "svelte";
  import * as Sidebar from "$lib/components/ui/sidebar";
  import Agents from "./pages/Agents.svelte";
  import Apps from "./pages/Apps.svelte";
  import Arriving from "./pages/Arriving.svelte";
  import Backups from "./pages/Backups.svelte";
  import BackupRules from "./pages/BackupRules.svelte";
  import Catalog from "./pages/Catalog.svelte";
  import Certificates from "./pages/Certificates.svelte";
  import Changes from "./pages/Changes.svelte";
  import Coming from "./pages/Coming.svelte";
  import Computers from "./pages/Computers.svelte";
  import Devices from "./pages/Devices.svelte";
  import Groups from "./pages/Groups.svelte";
  import History from "./pages/History.svelte";
  import Machines from "./pages/Machines.svelte";
  import Mailboxes from "./pages/Mailboxes.svelte";
  import Costs from "./pages/Costs.svelte";
  import Models from "./pages/Models.svelte";
  import NeedsYou from "./pages/NeedsYou.svelte";
  import People from "./pages/People.svelte";
  import Places from "./pages/Places.svelte";
  import Domains from "./pages/Domains.svelte";
  import SecurityRules from "./pages/SecurityRules.svelte";
  import SignIn from "./pages/SignIn.svelte";
  import Removed from "./pages/Removed.svelte";
  import Tasks from "./pages/Tasks.svelte";
  import Breaches from "./pages/Breaches.svelte";
  import Vulnerabilities from "./pages/Vulnerabilities.svelte";
  import Nothing from "./parts/Nothing.svelte";
  import Settings from "./settings/Settings.svelte";
  import Question from "./shell/Question.svelte";
  import Cover from "./shell/Cover.svelte";
  import SideBar from "./shell/SideBar.svelte";
  import OnceMore from "./shell/OnceMore.svelte";
  import { placeOf } from "./shell/places";
  import { router } from "./shell/router.svelte";
  import { leave } from "./shell/slide";

  // The page behind each address of places.ts.
  const pages: Record<string, Component> = {
    "/": NeedsYou,
    "/urgent": NeedsYou,
    "/approvals": NeedsYou,
    "/to-do": NeedsYou,
    "/later": NeedsYou,
    "/apps": Apps,
    "/apps/personal": Apps,
    "/apps/on-the-way": Arriving,
    "/apps/removed": Removed,
    "/catalog": Catalog,
    "/catalog/computers": Computers,
    "/organization": People,
    "/organization/groups": Groups,
    "/organization/devices": Devices,
    "/mail": Mailboxes,
    "/mail/domains": Domains,
    "/mail/certificates": Certificates,
    "/agents": Tasks,
    "/agents/team": Agents,
    "/ai": Models,
    "/ai/costs": Costs,
    "/machines": Machines,
    "/backups": Backups,
    "/backups/history": History,
    "/backups/places": Places,
    "/backups/rules": BackupRules,
    "/security": SignIn,
    "/security/vulnerabilities": Vulnerabilities,
    "/security/rules": SecurityRules,
    "/records": Breaches,
    "/records/changes": Changes,
  };
  const path = $derived(router.path);
  // Told before the page of a path goes, while it still stands as it was.
  $effect.pre(() => {
    const p = path;
    return () => leave(p);
  });
  /** One of places.ts without a page says what comes there. */
  const View = $derived(pages[path] ?? (placeOf(path) && Coming));
  const title = $derived(placeOf(router.path)?.label ?? "Page not found");
  // Folded or open as they left it (the bar writes this down itself).
  const open = !document.cookie.includes("sidebar_state=false");
</script>

<svelte:head><title>{title} | Console</title></svelte:head>

<!-- As wide as Office's bar: rows of 16rem. -->
<Sidebar.Provider {open} style="--sidebar-width: 17rem">
  <SideBar />
  <main class="relative flex min-w-0 flex-1">
    <Cover />
    {#if View}
      <!-- Anew for each address: several of them have one page behind them. -->
      {#key path}<View />{/key}
    {:else}
      <div class="flex-1 p-2">
        <Sidebar.Trigger size="icon" class="md:hidden" />
        <Nothing title="There is no page here" text="The address may be old. Every page is in the side bar." />
      </div>
    {/if}
    {#if router.settings}<Settings />{/if}
  </main>
</Sidebar.Provider>
<Question />
<OnceMore />
