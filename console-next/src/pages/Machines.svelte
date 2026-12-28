<script lang="ts">
  // The machines it all runs on: how they are and how full, and what runs on each.
  import AppsIcon from "phosphor-svelte/lib/SquaresFourIcon";
  import AboutIcon from "phosphor-svelte/lib/InfoIcon";
  import MachineIcon from "phosphor-svelte/lib/HardDrivesIcon";
  import { read } from "$lib/api/read.svelte";
  import { admin } from "$lib/rights";
  import { appAt, appTitle } from "$lib/say";
  import { beside, holds, many, size, upper } from "$lib/words";
  import Line from "../parts/Line.svelte";
  import Logo from "../parts/Logo.svelte";
  import More from "../parts/More.svelte";
  import Sheet from "../parts/Sheet.svelte";
  import Split from "../parts/Split.svelte";
  import Stand from "../parts/Stand.svelte";
  import About from "./machine/About.svelte";
  import Add from "./machine/Add.svelte";
  import { deeds, stands, type Machine } from "./machine/machines";

  const nodes = read("/v0/nodes"), apps = read("/v0/apps"), storage = read("/v0/storage"), me = read("/v0/whoami");
  let find = $state("");
  const all = $derived(nodes.value ?? []);
  const parts = $derived([{ items: all.filter((n) => holds(find, n.name, n.site, n.address)) }]);
  const views = (n: Machine) => [
    { id: "about", label: "Overview", icon: AboutIcon },
    { id: "apps", label: "Apps", icon: AppsIcon, count: n.apps.length },
  ];
  const bytes = (app: string) => {
    const t = storage.value?.measured ? storage.value.apps.find((s) => s.app === app) : undefined;
    return t && t.files + t.database;
  };
</script>

<Split of={[nodes, apps]} bind:find findLabel="Search machines" {parts} {all} key={(n) => n.name} name={(n) => n.name} empty="No machines yet">
  {#snippet tools()}{#if admin(me.value)}<Add />{/if}{/snippet}
  {#snippet picture()}<span class="flex size-(--tile-logo) shrink-0 items-center justify-center rounded-[25%] bg-foreground/8"><MachineIcon class="size-1/2" /></span>{/snippet}
  {#snippet line(n)}{@const s = stands(n)}{#if s.say === "Runs"}{beside(n.site && upper(n.site), many(n.apps.length, "app"))}{:else}<Stand {...s} />{/if}{/snippet}
  {#snippet children(n)}
    {#snippet tools()}<More deeds={deeds(n)} />{/snippet}
    <Sheet of={n.name} title={n.name} views={views(n)} tools={admin(me.value) && deeds(n).length ? tools : undefined}>
      {#snippet mark()}<MachineIcon />{/snippet}
      {#snippet children(view)}
        {#if view === "about"}
          <About {n} />
        {:else}
          {#each [...n.apps].sort((a, b) => (bytes(b) ?? 0) - (bytes(a) ?? 0)) as a (a)}
            {@const b = bytes(a)}
            <Line text={appTitle(apps.value, a)} more={b === undefined ? "" : size(b)} href={appAt(apps.value, a)}>{#snippet mark()}<Logo names={[a]} title={appTitle(apps.value, a)} />{/snippet}</Line>
          {:else}
            <p class="flex min-h-8 items-center px-1 text-muted-foreground">No app runs on it.</p>
          {/each}
        {/if}
      {/snippet}
    </Sheet>
  {/snippet}
</Split>
