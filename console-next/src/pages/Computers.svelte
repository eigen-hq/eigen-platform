<script lang="ts">
  // What company computers can get, from the store they install from. The search
  // asks the store; without one it names what most offices put on first.
  import { Read, read } from "$lib/api/read.svelte";
  import type { paths } from "$lib/api/schema";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Raw from "../parts/Raw.svelte";
  import Tiles from "../parts/Tiles.svelte";
  import Part from "../parts/Part.svelte";

  type Store = paths["/v0/device-apps"]["get"]["responses"][200]["content"]["application/json"];
  type Offer = Store["apps"][number];
  const first: Read<Store> = read("/v0/device-apps"), devices = read("/v0/devices"), groups = read("/v0/groups");
  let find = $state("");
  let found = $state.raw<Read<Store>>(first);
  $effect(() => {
    const q = find.trim();
    if (!q) return void (found = first);
    let over = false;
    // Once they stop typing; until the store answered, what was there stays.
    const asks = setTimeout(async () => {
      const r = new Read<Store>(`/v0/device-apps?q=${encodeURIComponent(q)}`);
      await r.again();
      if (!over) found = r;
    }, 250);
    return () => {
      over = true;
      clearTimeout(asks);
    };
  });

  const offers = $derived(found.value?.apps ?? []);
  const parts = $derived(offers.length ? [{ title: found === first ? "What most offices put on first" : "In the store", items: offers }] : []);
  const open = $derived([...offers, ...(first.value?.apps ?? [])].find((o) => o.id === router.open));
  const given = (o: Offer) => devices.value?.settings.apps.find((a) => a.id === o.id);
  const who = (o: Offer) => {
    const g = given(o);
    return g && (g.groups.map((n) => groups.value?.find((x) => x.name === n)?.title ?? n).join(", ") || "Every company computer");
  };
  const logos = (o: Offer) => [o.name.toLowerCase(), o.id.split(".").at(-1)?.toLowerCase()];
</script>

<Page of={[found, devices, groups]} bind:find findLabel="Search the store">
  <Tiles {parts} key={(o) => o.id} name={(o) => o.name} empty="No app found" emptyText="Try another word, such as what you want to do with it.">
    {#snippet picture(o)}<Logo names={logos(o)} title={o.name} large />{/snippet}
    {#snippet line(o)}{o.what}{/snippet}
  </Tiles>
  {#snippet panel()}
    {#if open}
      <Panel title={open.name}>
        {#snippet mark()}<Logo names={logos(open)} title={open.name} />{/snippet}
        <Fact label="Who has it" text={who(open) ?? "No company computer yet"} />
        {#if open.what}<Part title="What it does"><p class="px-1 py-1.5">{open.what}</p></Part>{/if}
        <Raw text={open.id} />
      </Panel>
    {/if}
  {/snippet}
</Page>
