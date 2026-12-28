<script lang="ts">
  // The machines it all runs on: how they are and how full, and what runs on each.
  import AppsIcon from "phosphor-svelte/lib/SquaresFourIcon";
  import AboutIcon from "phosphor-svelte/lib/InfoIcon";
  import MachineIcon from "phosphor-svelte/lib/HardDrivesIcon";
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { appAt, appTitle } from "$lib/say";
  import { beside, holds, many, size, stamp, upper, when } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import Fact from "../parts/Fact.svelte";
  import Halves from "../parts/Halves.svelte";
  import Line from "../parts/Line.svelte";
  import Logo from "../parts/Logo.svelte";
  import Meter from "../parts/Meter.svelte";
  import Part from "../parts/Part.svelte";
  import Sheet from "../parts/Sheet.svelte";
  import Split from "../parts/Split.svelte";
  import Stand from "../parts/Stand.svelte";

  type Machine = components["schemas"]["Node"];
  const nodes = read("/v0/nodes"), apps = read("/v0/apps"), storage = read("/v0/storage");
  let find = $state("");
  const all = $derived(nodes.value ?? []);
  const parts = $derived([{ items: all.filter((n) => holds(find, n.name, n.site, n.address)) }]);
  const share = (used: number | undefined, of: number) => (used === undefined ? undefined : used / of);
  const stands = (n: Machine): Standing => (!n.ready ? { say: "Not reachable", tone: "bad" } : n.leaving ? { say: "Being emptied" } : { say: "Runs" });
  const views = (n: Machine) => [
    { id: "about", label: "Overview", icon: AboutIcon },
    { id: "apps", label: "Apps", icon: AppsIcon, count: n.apps.length },
  ];
  const bytes = (app: string) => {
    const t = storage.value?.measured ? storage.value.apps.find((s) => s.app === app) : undefined;
    return t && t.files + t.database;
  };
  const used = (n: number | undefined, of: number) => `${n === undefined ? "" : `${size(n)} of `}${size(of)}`;
</script>

{#snippet full(label: string, part: number | undefined, says: string)}
  <Fact {label}>
    <span class="flex h-5 items-center"><Meter of={part} {label} /></span>
    <span class="text-muted-foreground">{says}</span>
  </Fact>
{/snippet}

<Split of={[nodes, apps]} bind:find findLabel="Search machines" {parts} {all} key={(n) => n.name} name={(n) => n.name} empty="No machines yet">
  {#snippet picture()}<span class="flex size-(--tile-logo) shrink-0 items-center justify-center rounded-[25%] bg-foreground/8"><MachineIcon class="size-1/2" /></span>{/snippet}
  {#snippet line(n)}{@const s = stands(n)}{#if s.say === "Runs"}{beside(n.site && upper(n.site), many(n.apps.length, "app"))}{:else}<Stand {...s} />{/if}{/snippet}
  {#snippet children(n)}
    <Sheet of={n.name} title={n.name} views={views(n)}>
      {#snippet mark()}<MachineIcon />{/snippet}
      {#snippet children(view)}
        {#if view === "about"}
          <Halves>
            <Fact label="State"><Stand {...stands(n)} /></Fact>
            <Fact label="Since" text={when(n.since)} />
            <Fact label="Place" text={n.site ? upper(n.site) : undefined} />
            <Fact label="System" text={n.os} />
            <Fact label="Address" text={[n.address, n.address6].filter(Boolean).join(" | ")} />
            <Fact label="Here since" text={stamp(n.joined)} />
            {#snippet more()}
              <Part title="How full it is">
                {@render full("Processor", share(n.cpuUsed, n.cpu), many(n.cpu, "core"))}
                {@render full("Memory", share(n.memoryUsed, n.memory), used(n.memoryUsed, n.memory))}
                {@render full("Disk", share(n.diskUsed, n.disk), used(n.diskUsed, n.disk))}
              </Part>
            {/snippet}
          </Halves>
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
