<script lang="ts">
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import { holds, letter, under } from "$lib/words";
  import { Choice } from "../shell/look.svelte";
  import { make, said, send } from "$lib/api/write";
  import { admin, works } from "$lib/rights";
  import { appAt } from "$lib/say";
  import { Button } from "$lib/components/ui/button";
  import Get from "../parts/Get.svelte";
  import Go from "../parts/Go.svelte";
  import Part from "../parts/Part.svelte";
  import { follow, go, router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Own from "./app/Own.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import SortBy from "../parts/SortBy.svelte";
  import Tiles from "../parts/Tiles.svelte";

  type Entry = components["schemas"]["CatalogEntry"];
  const catalog = read("/v0/catalog"), apps = read("/v0/apps"), me = read("/v0/whoami"), changes = read("/v0/changes");
  /** Whether it is here already, or on its way. */
  const here = (e: Entry) => apps.value?.find((a) => a.name === e.name && !a.owner && !a.copyOf);
  const comes = (e: Entry) => changes.value?.some((c) => c.app === e.name && c.action === "install" && ["Pending", "Running", "WaitingForApproval"].includes(c.phase));
  const may = (e: Entry) => admin(me.value) && !e.perPerson;
  const install = (e: Entry) => make(() => said(send("post", "/v0/apps", { body: { catalog: e.name, reason: "installed from the catalog in the console" } })));
  let find = $state("");
  const all = $derived([...(catalog.value ?? [])].sort((a, b) => a.title.localeCompare(b.title)));
  const shown = $derived(all.filter((e) => holds(find, e.title, e.usedFor, e.category, e.description, ...e.capabilities.map((c) => c.title))));
  const order = new Choice("catalog-by", ["category", "name"] as const, "category");
  const orders = { category: "Category", name: "Name" };
  const parts = $derived(order.value === "name" ? under(shown, (e) => letter(e.title)) : under(shown, (e) => e.category).sort((a, b) => a.title.localeCompare(b.title)));
  const open = $derived(all.find((e) => e.name === router.open));
  const none = { empty: "No app found", emptyText: "Try another word, such as what you want to do with it." };
</script>

{#snippet mark(e: Entry)}<Logo names={[e.name]} title={e.title} />{/snippet}

<Page of={[catalog]} bind:find findLabel="Search the catalog">
  {#snippet tools()}<SortBy {order} names={orders} />{#if works(me.value)}<Own />{/if}{/snippet}
  <Tiles {parts} key={(e) => e.name} name={(e) => e.title} {...none}>
    {#snippet picture(e)}<Logo names={[e.name]} title={e.title} large />{/snippet}
    {#snippet line(e)}{e.usedFor}{/snippet}
    {#snippet side(e)}<Get name={e.title} href={here(e) && appAt(apps.value, e.name)} comes={comes(e)} does={may(e) ? () => install(e) : undefined} />{/snippet}
  </Tiles>
  {#snippet panel()}
    {#if open}
      <Panel title={open.title}>
        {#snippet mark()}<Logo names={[open.name]} title={open.title} />{/snippet}
        {#if open.perPerson}<Fact label="For whom" text="Each person switches on their own" />{/if}
        <Fact label="Used for" text={open.usedFor} />
        <Fact label="Can do" text={open.capabilities.map((c) => c.title).join(", ")} />
        <Fact label="Kind" text={open.category} />
        <Fact label="Sign-in" text={open.auth === "none" ? "With accounts of its own" : "With the account people have here"} />
        <Fact label="Version" text={open.version} />
        <Fact label="Also for" text={[...new Set(open.downloads.map((d) => d.name))].join(", ")} />
        <Part title="What it does"><p class="px-1 py-1.5">{open.description}</p></Part>
        <div class="px-1 pt-3">
          {#if here(open)}
            <Button variant="outline" class="pointer-coarse:h-9" href={appAt(apps.value, open.name)} onclick={follow as never}>It is here. Show it</Button>
          {:else if may(open)}
            <Go disabled={comes(open)} does={async () => (await install(open)) && go(`/apps?open=${encodeURIComponent(open.name)}`)}>{comes(open) ? "Being installed" : "Install"}</Go>
          {/if}
        </div>
      </Panel>
    {/if}
  {/snippet}
</Page>
