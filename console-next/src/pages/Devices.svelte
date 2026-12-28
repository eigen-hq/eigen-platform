<script lang="ts">
  import DeviceIcon from "phosphor-svelte/lib/LaptopIcon";
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import { personName } from "$lib/say";
  import type { Standing } from "../parts/Stand.svelte";
  import { beside, holds, size, stamp, when } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Line from "../parts/Line.svelte";
  import Meter from "../parts/Meter.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";

  type Device = components["schemas"]["Device"];
  const devices = read("/v0/devices"), users = read("/v0/users");
  let find = $state("");
  const all = $derived(devices.value?.devices ?? []);
  const owner = (d: Device) => personName(users.value, d.person);
  const model = (d: Device) => [d.vendor?.replace(/ Inc\.$/, ""), d.model].filter(Boolean).join(" ");
  const parts = $derived([{ items: all.filter((d) => holds(find, d.name, owner(d), model(d), d.os)) }]);
  const open = $derived(all.find((d) => d.id === router.open));
  const states: Record<Device["state"], Standing> = {
    good: { say: "All good" },
    attention: { say: "Needs a look", tone: "look" },
    unknown: { say: "Not known yet" },
    quiet: { say: "Not heard of lately", tone: "look" },
    waiting: { say: "Waits to join" },
    closed: { say: "Company apps closed", tone: "bad" },
    lost: { say: "Reported lost", tone: "bad" },
    left: { say: "Its person left", tone: "look" },
    erased: { say: "Erased" },
  };
</script>

{#snippet mark(_: Device)}<DeviceIcon class="size-5" />{/snippet}
{#snippet stand(d: Device)}<Stand {...states[d.state]} />{/snippet}

<Page of={[devices, users]} bind:find findLabel="Search devices">
  <Rows
    label="Name"
    {parts}
    {mark}
    key={(d) => d.id}
    name={(d) => d.name ?? model(d)}
    columns={[
      { label: "Person", width: "w-32", from: "md", text: owner },
      { label: "Computer", width: "w-60", from: "xl", text: model },
      { label: "System", width: "w-32", from: "lg", text: (d) => d.os },
      { label: "Last heard of", width: "w-28", from: "lg", text: (d) => when(d.seen) },
      { label: "State", width: "w-44", cell: stand },
    ]}
    empty={find ? "No device found" : "No devices yet"}
    emptyText={find ? "Try another name." : undefined}
  />
  {#snippet panel()}
    {#if open}
      <Panel title={open.name ?? model(open)}>
        {#snippet mark()}<DeviceIcon class="size-5" />{/snippet}
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="Person" text={owner(open)} />
        <Fact label="Computer" text={model(open)} />
        <Fact label="System" text={beside(open.os, open.version)} />
        <Fact label="Last updated" text={stamp(open.updated)} />
        <Fact label="Encrypted" text={open.encrypted === undefined ? "Not known" : open.encrypted ? "Yes" : "No"} />
        {#if open.size && open.free !== undefined}
          <Fact label="Disk">
            <span class="flex h-5 items-center"><Meter of={1 - open.free / open.size} label="Disk in use" /></span>
            <span class="text-muted-foreground">{size(open.free)} of {size(open.size)} free</span>
          </Fact>
        {/if}
        <Fact label="Apps close" text={open.closes ? `${stamp(open.closes)}, unless it is made safe` : undefined} />
        <Fact label="Lost since" text={stamp(open.lost)} />
        {#if open.issues.length}
          <Part title="What to do on it" count={open.issues.length}>
            {#each open.issues as i}<p class="px-1 py-1.5">{i.say}<span class="block text-muted-foreground">{i.do}</span></p>{/each}
          </Part>
        {/if}
        {#if open.apps.length}
          <Part title="Company apps on it" count={open.apps.length}>
            {#each open.apps as a}<Line text={a.name} more={a.state === "there" ? "" : a.state === "coming" ? "Comes" : "Did not install"} />{/each}
          </Part>
        {/if}
      </Panel>
    {/if}
  {/snippet}
</Page>
