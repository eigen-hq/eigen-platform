<script lang="ts">
  import MachineIcon from "phosphor-svelte/lib/HardDrivesIcon";
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { appTitle } from "$lib/say";
  import { holds, size, stamp, upper, when } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Line from "../parts/Line.svelte";
  import Logo from "../parts/Logo.svelte";
  import Meter from "../parts/Meter.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";

  type Machine = components["schemas"]["Node"];
  const nodes = read("/v0/nodes"), apps = read("/v0/apps");
  let find = $state("");
  const all = $derived(nodes.value ?? []);
  const parts = $derived([{ items: all.filter((n) => holds(find, n.name, n.site, n.address)) }]);
  const open = $derived(all.find((n) => n.name === router.open));
  const share = (used: number | undefined, of: number) => (used === undefined ? undefined : used / of);
  const stands = (n: Machine): Standing => (!n.ready ? { say: "Not reachable", tone: "bad" } : n.leaving ? { say: "Being emptied" } : { say: "Runs" });
</script>

{#snippet mark(_: Machine)}<MachineIcon class="size-5" />{/snippet}
{#snippet stand(n: Machine)}<Stand {...stands(n)} />{/snippet}
{#snippet cpu(n: Machine)}<Meter of={share(n.cpuUsed, n.cpu)} label="Processor" />{/snippet}
{#snippet memory(n: Machine)}<Meter of={share(n.memoryUsed, n.memory)} label="Memory" />{/snippet}
{#snippet disk(n: Machine)}<Meter of={share(n.diskUsed, n.disk)} label="Disk" />{/snippet}

<Page of={[nodes, apps]} bind:find findLabel="Search machines">
  <Rows
    label="Name"
    {parts}
    {mark}
    key={(n) => n.name}
    name={(n) => n.name}
    columns={[
      { label: "Place", width: "w-24", from: "lg", text: (n) => (n.site ? upper(n.site) : undefined) },
      { label: "Processor", width: "w-32", from: "lg", cell: cpu },
      { label: "Memory", width: "w-32", from: "md", cell: memory },
      { label: "Disk", width: "w-32", from: "md", cell: disk },
      { label: "Apps", width: "w-10", from: "xl", end: true, text: (n) => String(n.apps.length) },
      { label: "State", width: "w-32", cell: stand },
    ]}
    empty="No machine found"
  />
  {#snippet panel()}
    {#if open}
      <Panel title={open.name}>
        {#snippet mark()}<MachineIcon class="size-5" />{/snippet}
        <Fact label="State">{@render stand(open)}<span class="block text-muted-foreground">Since {when(open.since)}</span></Fact>
        <Fact label="Place" text={open.site ? upper(open.site) : undefined} />
        <Fact label="Processor">
          <span class="flex h-5 items-center">{@render cpu(open)}</span>
          <span class="text-muted-foreground">{open.cpu} cores</span>
        </Fact>
        <Fact label="Memory">
          <span class="flex h-5 items-center">{@render memory(open)}</span>
          <span class="text-muted-foreground">{open.memoryUsed === undefined ? "" : `${size(open.memoryUsed)} of `}{size(open.memory)}</span>
        </Fact>
        <Fact label="Disk">
          <span class="flex h-5 items-center">{@render disk(open)}</span>
          <span class="text-muted-foreground">{open.diskUsed === undefined ? "" : `${size(open.diskUsed)} of `}{size(open.disk)}</span>
        </Fact>
        <Fact label="System" text={open.os} />
        <Fact label="Address" text={[open.address, open.address6].filter(Boolean).join("\n")} />
        <Fact label="Here since" text={stamp(open.joined)} />
        {#if open.apps.length}
          <Part title="Apps on it" count={open.apps.length}>
            {#each open.apps as a}<Line text={appTitle(apps.value, a)}>{#snippet mark()}<Logo names={[a]} title={appTitle(apps.value, a)} />{/snippet}</Line>{/each}
          </Part>
        {/if}
      </Panel>
    {/if}
  {/snippet}
</Page>
