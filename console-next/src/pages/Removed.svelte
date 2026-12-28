<script lang="ts">
  // What removed apps left behind: their data stays until someone deletes it, so
  // the app can come back with it.
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { appCounts, appTitle } from "$lib/say";
  import { holds, size, stamp } from "$lib/words";
  import DeleteIcon from "phosphor-svelte/lib/TrashIcon";
  import { carry, make, said, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { ask } from "../shell/asked.svelte";
  import { go } from "../shell/router.svelte";
  import Go from "../parts/Go.svelte";
  import More from "../parts/More.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Notice from "../parts/Notice.svelte";
  import Sheet from "../parts/Sheet.svelte";
  import Split from "../parts/Split.svelte";
  import Overview from "./app/Overview.svelte";

  type Left = NonNullable<components["schemas"]["Storage"]["leftovers"]>[number];
  const storage = read("/v0/storage"), apps = read("/v0/apps"), catalog = read("/v0/catalog"), deploys = read("/v0/deploys"), me = read("/v0/whoami");
  let find = $state("");
  const name = (l: Left) => appTitle([catalog.value, apps.value].find((list) => list?.some((a) => a.name === l.app)), l.app);
  /** What one installs to have it back, with the data it left. */
  const entry = (l: Left) => catalog.value?.find((e) => e.name === l.app);
  const back = async (l: Left) => {
    if (await make(() => said(send("post", "/v0/apps", { body: { catalog: l.app, reason: "brought back with the data it left, from the console" } })))) go(`/apps?open=${encodeURIComponent(l.app)}`);
  };
  const remove = (at: HTMLElement, l: Left) =>
    ask(at, {
      title: `Delete the data of ${name(l)}?`,
      text: l.backup ? `It is deleted here for good. The backup of ${stamp(l.backup)} stays, and can bring it back.` : "No backup holds it, so it is gone for good. That cannot be undone.",
      yes: "Delete for good",
      bad: true,
      does: () => carry(() => said(send("delete", "/v0/leftovers/{name}", { at: { name: l.app } }))),
    });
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
    {#snippet tools()}
      <More deeds={[{ label: "Delete its data", icon: DeleteIcon, bad: true, does: (at) => remove(at, l) }]} />
      {#if entry(l)}<Go does={() => back(l)}>Bring it back</Go>{/if}
    {/snippet}
    <Sheet of={l.app} title={name(l)} tools={admin(me.value) ? tools : undefined}>
      {#snippet mark()}<Logo names={[l.app]} title={name(l)} />{/snippet}
      {#snippet children()}
        {#if !l.backup}<Notice title="No backup holds this data" text="Once it is deleted here, it is gone." />{/if}
        <Fact label="State" text="Removed, its data was kept" />
        <Fact label="Takes up" text={size(l.size)} />
        <Fact label="Last backup" text={stamp(l.backup)} />
      {/snippet}
    </Sheet>
  {/snippet}
  {#snippet overview()}<Overview />{/snippet}
</Split>
