<script lang="ts">
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import { holds, letter, under } from "$lib/words";
  import { Choice } from "../shell/look.svelte";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import SortBy from "../parts/SortBy.svelte";
  import Tiles from "../parts/Tiles.svelte";

  type Entry = components["schemas"]["CatalogEntry"];
  const catalog = read("/v0/catalog");
  let find = $state("");
  const all = $derived([...(catalog.value ?? [])].sort((a, b) => a.title.localeCompare(b.title)));
  const shown = $derived(all.filter((e) => holds(find, e.title, e.usedFor, e.category, e.description, ...e.capabilities.map((c) => c.title))));
  const order = new Choice("catalog-by", ["category", "name"] as const, "category");
  const orders = { category: "Category", name: "Name" };
  const parts = $derived(order.value === "name" ? under(shown, (e) => letter(e.title)) : under(shown, (e) => e.category).sort((a, b) => a.title.localeCompare(b.title)));
  const open = $derived(all.find((e) => e.name === router.open));
  const said = { empty: "No app found", emptyText: "Try another word, such as what you want to do with it." };
</script>

{#snippet mark(e: Entry)}<Logo names={[e.name]} title={e.title} />{/snippet}

<Page of={[catalog]} bind:find findLabel="Search the catalog">
  {#snippet tools()}<SortBy {order} names={orders} />{/snippet}
  <Tiles {parts} key={(e) => e.name} name={(e) => e.title} {...said}>
    {#snippet picture(e)}<Logo names={[e.name]} title={e.title} large />{/snippet}
    {#snippet line(e)}{e.usedFor}{/snippet}
  </Tiles>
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
