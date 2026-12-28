<script lang="ts">
  // What removed apps left behind: their data stays until someone deletes it, so
  // the app can come back with it.
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { appCounts, appTitle } from "$lib/say";
  import { holds, size, stamp } from "$lib/words";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Notice from "../parts/Notice.svelte";
  import Sheet from "../parts/Sheet.svelte";
  import Split from "../parts/Split.svelte";

  type Left = NonNullable<components["schemas"]["Storage"]["leftovers"]>[number];
  const storage = read("/v0/storage"), apps = read("/v0/apps"), catalog = read("/v0/catalog"), deploys = read("/v0/deploys");
  let find = $state("");
  const name = (l: Left) => appTitle([catalog.value, apps.value].find((list) => list?.some((a) => a.name === l.app)), l.app);
  const all = $derived([...(storage.value?.leftovers ?? [])].sort((a, b) => b.size - a.size));
  const parts = $derived([{ items: all.filter((l) => holds(find, name(l), l.app)) }]);
</script>

<Split
  of={[storage, apps, catalog]}
  counts={appCounts(apps.value, deploys.value, storage.value)}
  bind:find
  findLabel="Search apps"
  {parts}
  {all}
  key={(l) => l.app}
  {name}
  empty="Nothing left behind"
  emptyText="The data of an app you remove shows up here, if you keep it."
>
  {#snippet picture(l)}<Logo names={[l.app]} title={name(l)} large />{/snippet}
  {#snippet line(l)}{size(l.size)}{/snippet}
  {#snippet children(l)}
    <Sheet of={l.app} title={name(l)}>
      {#snippet mark()}<Logo names={[l.app]} title={name(l)} />{/snippet}
      {#snippet children()}
        {#if !l.backup}<Notice title="No backup holds this data" text="Once it is deleted here, it is gone." />{/if}
        <Fact label="State" text="Removed, its data was kept" />
        <Fact label="Takes up" text={size(l.size)} />
        <Fact label="Last backup" text={stamp(l.backup)} />
      {/snippet}
    </Sheet>
  {/snippet}
</Split>
