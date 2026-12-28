<script lang="ts">
  // The machines it all runs on: how they are and how full, and what runs on each.
  import MachineIcon from "phosphor-svelte/lib/HardDrivesIcon";
  import { read } from "$lib/api/read.svelte";
  import { admin } from "$lib/rights";
  import { beside, holds, many, under, upper } from "$lib/words";
  import { Choice } from "../shell/look.svelte";
  import More from "../parts/More.svelte";
  import Sheet from "../parts/Sheet.svelte";
  import SortBy from "../parts/SortBy.svelte";
  import Split from "../parts/Split.svelte";
  import About from "./machine/About.svelte";
  import All from "./machine/All.svelte";
  import Add from "./machine/Add.svelte";
  import Load from "./machine/Load.svelte";
  import Place from "./machine/Place.svelte";
  import Runs from "./machine/Runs.svelte";
  import { deeds, stands, views, type Machine } from "./machine/machines";

  const nodes = read("/v0/nodes"), apps = read("/v0/apps"), me = read("/v0/whoami");
  let find = $state("");
  const all = $derived(nodes.value ?? []);
  const order = new Choice("machines-by", ["name", "site", "apps", "cpu", "memory", "disk"] as const, "name");
  const orders = { name: "Name", site: "Place", apps: "Number of apps", cpu: "Processor in use", memory: "Memory in use", disk: "Disk in use" };
  /** How full it is, from 0 to 1; none where it does not say. */
  const full = (n: Machine, of: "cpu" | "memory" | "disk") => {
    const used = { cpu: n.cpuUsed, memory: n.memoryUsed, disk: n.diskUsed }[of];
    return used === undefined || !n[of] ? undefined : used / n[of];
  };
  const NOWHERE = "No place set";
  const parts = $derived.by(() => {
    const by = order.value;
    const shown = all.filter((n) => holds(find, n.name, n.site, n.address)).sort((a, b) => a.name.localeCompare(b.name, "en", { numeric: true }));
    if (by === "name") return [{ items: shown }];
    if (by === "site") return under(shown, (n) => (n.site ? upper(n.site) : NOWHERE)).sort((a, b) => Number(a.title === NOWHERE) - Number(b.title === NOWHERE) || a.title.localeCompare(b.title));
    const much = (n: Machine) => (by === "apps" ? n.apps.length : (full(n, by) ?? -1));
    return [{ items: shown.sort((a, b) => much(b) - much(a)) }];
  });
  /** What it is sorted by stands on it, else how many apps it runs. */
  const says = (n: Machine) => {
    const by = order.value;
    if (by !== "cpu" && by !== "memory" && by !== "disk") return many(n.apps.length, "app");
    const f = full(n, by);
    return f === undefined ? "Not measured" : `${Math.round(f * 100)} % ${{ cpu: "processor", memory: "memory", disk: "disk" }[by]}`;
  };
</script>

<Split of={[nodes, apps]} bind:find findLabel="Search machines" {parts} {all} key={(n) => n.name} name={(n) => n.name} empty="No machines yet" plain stands={(n) => (stands(n).well ? undefined : stands(n))}>
  {#snippet tools()}<SortBy {order} names={orders} small />{#if admin(me.value)}<Add />{/if}{/snippet}
  {#snippet picture()}<span class="flex size-6 items-center justify-center rounded-[25%] bg-foreground text-background"><MachineIcon class="size-3.5" /></span>{/snippet}
  {#snippet line(n)}{beside(n.site && upper(n.site), says(n))}{/snippet}
  {#snippet children(n)}
    {#snippet tools()}<More deeds={deeds(n)} />{/snippet}
    <Sheet of={n.name} title={n.name} views={views([n])} tools={admin(me.value) && deeds(n).length ? tools : undefined}>
      {#snippet mark()}<MachineIcon />{/snippet}
      {#snippet children(view)}
        {#if view === "about"}<About {n} />
        {:else if view === "apps"}<Runs of={[n]} />
        {:else if view === "load"}<Load of={[n]} />
        {:else}<Place {all} {n} />{/if}
      {/snippet}
    </Sheet>
  {/snippet}
  {#snippet overview()}
    <Sheet of="overview" title="Machines" here="Overview" views={views(all)}>
      {#snippet mark()}<MachineIcon />{/snippet}
      {#snippet children(view)}
        {#if view === "about"}<All {all} />
        {:else if view === "apps"}<Runs of={all} where />
        {:else if view === "load"}<Load of={all} />
        {:else}<Place {all} />{/if}
      {/snippet}
    </Sheet>
  {/snippet}
</Split>
