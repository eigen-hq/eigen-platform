<script lang="ts">
  import TilesIcon from "phosphor-svelte/lib/GridFourIcon";
  import RowsIcon from "phosphor-svelte/lib/RowsIcon";
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import { holds, many } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import { view } from "../shell/view.svelte";
  import Choice from "../parts/Choice.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Rows from "../parts/Rows.svelte";
  import Tiles from "../parts/Tiles.svelte";

  type Entry = components["schemas"]["CatalogEntry"];
  const catalog = read("/v0/catalog");
  let find = $state("");
  const all = $derived([...(catalog.value ?? [])].sort((a, b) => a.title.localeCompare(b.title)));
  const parts = $derived([{ items: all.filter((e) => holds(find, e.title, e.usedFor, e.category, e.description, ...e.capabilities.map((c) => c.title))) }]);
  const open = $derived(all.find((e) => e.name === router.open));
  const said = { empty: "No app found", emptyText: "Try another word, such as what you want to do with it." };
</script>

{#snippet mark(e: Entry)}<Logo names={[e.name]} title={e.title} />{/snippet}

<Page of={[catalog]} bind:find findLabel="Search the catalog" note={catalog.value ? many(all.length, "app") : ""}>
  {#snippet tools()}
    <Choice bind:value={view.apps} label="Show as" iconOnly options={[{ value: "tiles", label: "Tiles", icon: TilesIcon }, { value: "rows", label: "Rows", icon: RowsIcon }]} />
  {/snippet}
  {#if view.apps === "tiles"}
    <Tiles {parts} key={(e) => e.name} {...said}>
      {#snippet picture(e)}<Logo names={[e.name]} title={e.title} large />{/snippet}
      {#snippet title(e)}<span class="truncate">{e.title}</span><span class="ml-auto min-w-0 truncate text-xs text-muted-foreground">{e.usedFor}</span>{/snippet}
    </Tiles>
  {:else}
    <Rows
      label="Name"
      {parts}
      {mark}
      key={(e) => e.name}
      name={(e) => e.title}
      columns={[
        { label: "Used for", width: "w-44", text: (e) => e.usedFor },
        { label: "What it does", width: "w-[45%]", from: "lg", text: (e) => e.description },
      ]}
      {...said}
    />
  {/if}
  {#snippet panel()}
    {#if open}
      <Panel title={open.title}>
        {#snippet mark()}<Logo names={[open.name]} title={open.title} />{/snippet}
        <p class="px-1 pt-1.5 pb-3">{open.description}</p>
        <Fact label="Used for" text={open.usedFor} />
        <Fact label="Can do" text={open.capabilities.map((c) => c.title).join(", ")} />
        <Fact label="Kind" text={open.category} />
        <Fact label="Sign-in" text={open.auth === "none" ? "With accounts of its own" : "With the account people have here"} />
        <Fact label="For whom" text={open.perPerson ? "Each person has their own" : undefined} />
        <Fact label="Version" text={open.version} />
        <Fact label="Also for" text={[...new Set(open.downloads.map((d) => d.name))].join(", ")} />
      </Panel>
    {/if}
  {/snippet}
</Page>
