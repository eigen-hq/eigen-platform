<script lang="ts">
  import RecordIcon from "phosphor-svelte/lib/GlobeIcon";
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import type { Standing } from "../parts/Stand.svelte";
  import { holds, stamp, upper } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";
  import Tool from "../parts/Tool.svelte";

  type Row = components["schemas"]["DNSStep"];
  const dns = read("/v0/dns");
  let find = $state("");
  const all = $derived(dns.value?.records ?? []);
  const key = (r: Row) => `${r.type}-${r.name}`;
  const shown = $derived(all.filter((r) => holds(find, r.name, r.for, r.value)));
  const states: Record<Row["state"], Standing> = {
    set: { say: "Set" },
    add: { say: "Missing", tone: "look" },
    change: { say: "To be changed", tone: "look" },
    hand: { say: "Set it at your host", tone: "look" },
    spare: { say: "No longer needed" },
    unknown: { say: "Not known" },
  };
  const parts = $derived([
    { title: "Still to do", items: shown.filter((r) => states[r.state].tone) },
    { title: "In place", items: shown.filter((r) => !states[r.state].tone) },
  ]);
  const open = $derived(all.find((r) => key(r) === router.open));
  const zone = $derived(dns.value?.zones.find((z) => z.zone === open?.zone));
</script>

{#snippet mark(_: Row)}<RecordIcon class="size-5" />{/snippet}
{#snippet stand(r: Row)}<Stand {...states[r.state]} />{/snippet}

<Page of={[dns]} bind:find findLabel="Search records">
  <Rows
    label="What it is for"
    {parts}
    {mark}
    {key}
    name={(r) => upper(r.for)}
    columns={[
      { label: "Name", width: "w-60", from: "md", text: (r) => r.name },
      { label: "Type", width: "w-14", from: "lg", text: (r) => r.type },
      { label: "State", width: "w-40", cell: stand },
    ]}
    empty={find ? "No record found" : "No records yet"}
  />
  {#snippet panel()}
    {#if open}
      <Panel title={open.name}>
        {#snippet mark()}<RecordIcon class="size-5" />{/snippet}
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="For" text={upper(open.for)} />
        <Fact label="Type" text={open.type} />
        <Fact label="Kept by" text={open.managed ? "The platform keeps it in line" : "You"} />
        <Fact label="Domain" text={open.zone} />
        <Fact label="Connected" text={stamp(zone?.connected)} />
        <Part title="What it holds"><p class="px-1 py-1.5 font-mono text-xs leading-5 break-all">{open.value}</p></Part>
        {#if open.now?.length}
          <Part title="What it holds now">{#each open.now as n}<p class="px-1 py-1.5 font-mono text-xs leading-5 break-all">{n}</p>{/each}</Part>
        {/if}
        {#snippet foot()}<Tool label="Copy what it holds" copies={open.value} />{/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>
