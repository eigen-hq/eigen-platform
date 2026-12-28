<script lang="ts" module>
  import type { components } from "$lib/api/schema";

  type Entry = components["schemas"]["CatalogEntry"];
  /** What is searched for, from tab to tab. */
  let find = $state("");
</script>

<script lang="ts">
  // What one can install here: all of it, and a tab for each category.
  import AllIcon from "phosphor-svelte/lib/SquaresFourIcon";
  import { read } from "$lib/api/read.svelte";
  import { holds } from "$lib/words";
  import { make, said, send } from "$lib/api/write";
  import { admin, works } from "$lib/rights";
  import { appAt } from "$lib/say";
  import Entries from "../parts/Entries.svelte";
  import Get from "../parts/Get.svelte";
  import Nothing from "../parts/Nothing.svelte";
  import Pictures from "../parts/Pictures.svelte";
  import { placeOf } from "../shell/places";
  import { opened, router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Own from "./app/Own.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import { kind } from "./catalog/kinds";
  import { pictures } from "./catalog/pictures";

  const catalog = read("/v0/catalog"), apps = read("/v0/apps"), me = read("/v0/whoami"), changes = read("/v0/changes");
  /** Whether it is here already, or on its way. */
  const here = (e: Entry) => apps.value?.find((a) => a.name === e.name && !a.owner && !a.copyOf);
  const comes = (e: Entry) => changes.value?.some((c) => c.app === e.name && c.action === "install" && ["Pending", "Running", "WaitingForApproval"].includes(c.phase));
  const may = (e: Entry) => admin(me.value) && !e.perPerson;
  const install = (e: Entry) => make(() => said(send("post", "/v0/apps", { body: { catalog: e.name, reason: "installed from the catalog in the console" } })));
  // Whoever comes back later finds all of it again.
  $effect(() => () => {
    // As it goes, the router still answers with the address it had.
    if (placeOf(location.pathname)?.href !== "/catalog") find = "";
  });
  const all = $derived([...(catalog.value ?? [])].sort((a, b) => a.title.localeCompare(b.title)));
  const hits = $derived(all.filter((e) => holds(find, e.title, e.usedFor, e.category, kind(e.category).label, e.description, ...e.capabilities.map((c) => c.title))));
  /** All of it first; behind each tab as many as the search leaves there. */
  const tabs = $derived([
    { href: "/catalog", label: "All", icon: AllIcon, count: hits.length },
    ...[...new Map(all.map((e) => [kind(e.category).href, kind(e.category)])).values()]
      .sort((a, b) => a.label.localeCompare(b.label))
      .map((k) => ({ ...k, count: hits.filter((e) => kind(e.category).href === k.href).length })),
  ]);
  const shown = $derived(router.path === "/catalog" ? hits : hits.filter((e) => kind(e.category).href === router.path));
  const open = $derived(all.find((e) => e.name === router.open));
</script>

{#snippet get(e: Entry, wide = false)}<Get small={!wide} {wide} name={e.title} href={here(e) && appAt(apps.value, e.name)} comes={comes(e)} does={may(e) ? () => install(e) : undefined} />{/snippet}

<Page of={[catalog]} {tabs} bind:find findLabel="Search the catalog">
  {#snippet tools()}{#if works(me.value)}<Own />{/if}{/snippet}
  <Entries items={shown} key={(e) => e.name} name={(e) => e.title} line={(e) => e.usedFor ?? e.description} empty="No app found" emptyText={hits.length ? "There are some under All." : "Try another word, such as what you want to do with it."}>
    {#snippet picture(e)}<Logo names={[e.name]} title={e.title} large />{/snippet}
    {#snippet side(e)}{@render get(e)}{/snippet}
  </Entries>
  {#snippet panel()}
    {#if open}
      {@const shots = pictures(open.name)}
      {@const sides = [
        { id: "about", href: opened(open.name), label: "Description" },
        { id: "facts", href: opened(open.name, "facts"), label: "Info" },
        { id: "reviews", href: opened(open.name, "reviews"), label: "Reviews" },
      ]}
      {@const side = sides.find((s) => s.id === router.view)?.id ?? "about"}
      <Panel title={open.title} line={kind(open.category).label} tabs={sides} tab={side}>
        {#snippet mark()}<Logo names={[open.name]} title={open.title} large />{/snippet}
        {#snippet head()}
          {@render get(open, true)}
          <!-- Where a phone lies on its side, what one reads needs the room. -->
          {#if shots.length}{#key open.name}<div class="[@media(max-height:34rem)]:hidden"><Pictures of={open.title} sources={shots} /></div>{/key}{/if}
        {/snippet}
        {#if side === "about"}
          <p class="px-1 py-1.5">{open.description}</p>
        {:else if side === "facts"}
          {#if open.perPerson}<Fact label="For whom" text="Each person switches on their own" />{/if}
          <Fact label="Used for" text={open.usedFor} />
          <Fact label="Can do" text={open.capabilities.map((c) => c.title).join(", ")} />
          <Fact label="Sign-in" text={open.auth === "none" ? "With accounts of its own" : "With the account people have here"} />
          <Fact label="Version" text={open.version} />
          <Fact label="Also for" text={[...new Set(open.downloads.map((d) => d.name))].join(", ")} />
        {:else}
          <Nothing title="No reviews yet" text="Nobody has written about {open.title} so far." />
        {/if}
      </Panel>
    {/if}
  {/snippet}
</Page>
