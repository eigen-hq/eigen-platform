<script lang="ts">
  import * as Sidebar from "$lib/components/ui/sidebar";
  import SideBar from "./shell/SideBar.svelte";
  import { placeOf } from "./shell/places";
  import { router } from "./shell/router.svelte";

  const here = $derived(placeOf(router.path));
  const title = $derived(here?.label ?? "Page not found");
  // Folded or open as they left it (the bar writes this down itself).
  const open = !document.cookie.includes("sidebar_state=false");
</script>

<svelte:head><title>{title} | Console</title></svelte:head>

<!-- As wide as Office's bar: rows of 16rem. -->
<Sidebar.Provider {open} style="--sidebar-width: 17rem">
  <SideBar />
  <main class="min-w-0 flex-1 p-2">
    <Sidebar.Trigger size="icon" class="md:hidden" />
    <!-- Each page is empty for now. -->
    <h1 class={here ? "sr-only" : "p-2 text-sm"}>{title}</h1>
  </main>
</Sidebar.Provider>
