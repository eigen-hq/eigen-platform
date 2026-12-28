<script lang="ts">
  // What company computers can get, from the store they install from. The search
  // asks the store; without one it names what most offices put on first.
  import DeleteIcon from "phosphor-svelte/lib/TrashIcon";
  import { Read, read } from "$lib/api/read.svelte";
  import type { paths } from "$lib/api/schema";
  import { carry, make, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { ask } from "../shell/asked.svelte";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Get from "../parts/Get.svelte";
  import Go from "../parts/Go.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Raw from "../parts/Raw.svelte";
  import Ticks from "../parts/Ticks.svelte";
  import Tiles from "../parts/Tiles.svelte";
  import Tool from "../parts/Tool.svelte";
  import Part from "../parts/Part.svelte";

  type Store = paths["/v0/device-apps"]["get"]["responses"][200]["content"]["application/json"];
  type Offer = Store["apps"][number];
  const first: Read<Store> = read("/v0/device-apps"), devices = read("/v0/devices"), groups = read("/v0/groups"), me = read("/v0/whoami");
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
  // On everyone's computers, unless somebody picks the groups whose people get it.
  const EVERYONE = "*";
  const put = (o: Offer, to: string[] = []) => send("put", "/v0/device-apps/{app}", { at: { app: o.id }, body: { name: o.name, groups: to.includes(EVERYONE) ? [] : to } });
  const install = (o: Offer, at: HTMLElement) =>
    ask(at, { title: `Install ${o.name}?`, text: "It comes to every company computer within minutes. Afterwards you can pick who has it.", yes: "Install", does: () => carry(() => put(o)) });
  const take = (o: Offer, at: HTMLElement) =>
    ask(at, { title: `Remove ${o.name} from the computers?`, text: "Where somebody installed it themselves, it stays. So do everyone's files.", yes: "Remove", bad: true, does: () => carry(() => send("delete", "/v0/device-apps/{app}", { at: { app: o.id } })) });
  const logos = (o: Offer) => [o.name.toLowerCase(), o.id.split(".").at(-1)?.toLowerCase()];
</script>

<Page of={[found, devices, groups]} bind:find findLabel="Search the store">
  <Tiles {parts} key={(o) => o.id} name={(o) => o.name} empty="No app found" emptyText="Try another word, such as what you want to do with it.">
    {#snippet picture(o)}<Logo names={logos(o)} title={o.name} large />{/snippet}
    {#snippet line(o)}{o.what}{/snippet}
    {#snippet side(o)}<Get name={o.name} here={who(o)} does={admin(me.value) ? (at) => install(o, at) : undefined} />{/snippet}
  </Tiles>
  {#snippet panel()}
    {#if open}
      {@const g = given(open)}
      <Panel title={open.name}>
        {#snippet mark()}<Logo names={logos(open)} title={open.name} />{/snippet}
        <Fact label="Who has it">
          {#snippet control()}
            {#if g && admin(me.value)}
              <Ticks label="Who has it" says={who(open)} least="Pick at least one." picked={g.groups.length ? g.groups : [EVERYONE]} parts={[[{ value: EVERYONE, label: "Every company computer" }], (groups.value ?? []).map((x) => ({ value: x.name, label: x.title }))]} onset={(to) => make(() => put(open, to))} />
            {:else}<span class="py-1.5">{who(open) ?? "No company computer yet"}</span>{/if}
          {/snippet}
        </Fact>
        {#if open.what}<Part title="What it does"><p class="px-1 py-1.5">{open.what}</p></Part>{/if}
        <Raw text={open.id} />
        {#if !g && admin(me.value)}<div class="px-1 pt-3"><Go does={(at) => install(open, at)}>Install</Go></div>{/if}
        {#snippet foot()}{#if g && admin(me.value)}<Tool label="Remove from the computers" icon={DeleteIcon} bad does={(at) => take(open, at)} />{/if}{/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>
