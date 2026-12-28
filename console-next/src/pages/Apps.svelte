<script lang="ts">
  // The apps of the company, or those that belong to one person each.
  import OpenIcon from "phosphor-svelte/lib/ArrowSquareOutIcon";
  import { Button } from "$lib/components/ui/button";
  import { read } from "$lib/api/read.svelte";
  import { appCounts, appStands, appTitle, logoNames, personName, reaches, type App } from "$lib/say";
  import { beside, holds, letter, room, stamp, under } from "$lib/words";
  import { Choice } from "../shell/look.svelte";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Raw from "../parts/Raw.svelte";
  import SortBy from "../parts/SortBy.svelte";
  import Stand from "../parts/Stand.svelte";
  import Tiles from "../parts/Tiles.svelte";

  const apps = read("/v0/apps"), groups = read("/v0/groups"), users = read("/v0/users"), jobs = read("/v0/capabilities"), deploys = read("/v0/deploys");
  // The page is made anew for each tab.
  const personal = router.path === "/apps/personal";
  const order = new Choice("my-apps-by", ["category", "name", "who", "state"] as const, "category");
  const orders = { category: "Category", name: "Name", who: "Who opens it", state: "State" };
  let find = $state("");

  const name = (a: App) => appTitle(apps.value, a.name);
  const who = (a: App) =>
    a.owner
      ? `Only ${personName(users.value, a.owner)}`
      : a.open
        ? "Anyone, without signing in"
        : a.groups.map((g) => groups.value?.find((x) => x.name === g)?.title ?? g).join(", ") || "Everyone";
  const all = $derived((apps.value ?? []).filter((a) => !!a.owner === personal).sort((a, b) => name(a).localeCompare(name(b))));
  const shown = $derived(all.filter((a) => holds(find, name(a), a.usedFor, a.name)));
  /** Where the first of its jobs is filed. */
  const category = (a: App) => {
    const job = jobs.value?.capabilities.find((j) => j.id === a.purpose?.capabilities[0]?.capability);
    return jobs.value?.groups.find((g) => g.id === job?.group)?.title ?? OTHER;
  };
  const OTHER = "Not filed yet";
  const parts = $derived.by(() => {
    if (order.value === "name") return under(shown, (a) => letter(name(a)));
    // First what needs a look, last what simply runs.
    if (order.value === "state") {
      const urgent = (a: App) => ({ bad: 0, look: 1, none: appStands(a).say === "Runs" ? 3 : 2 })[appStands(a).tone ?? "none"];
      return under([...shown].sort((a, b) => urgent(a) - urgent(b)), (a) => appStands(a).say);
    }
    return under(shown, order.value === "category" ? category : who).sort((a, b) => Number(a.title === OTHER) - Number(b.title === OTHER) || a.title.localeCompare(b.title));
  });
  const open = $derived(all.find((a) => a.name === router.open));
  const said = $derived({ empty: find ? "No app found" : personal ? "No personal apps" : "No apps yet", emptyText: find ? "Try another word." : personal ? "An app that someone runs for themselves shows up here." : "What you install from the catalog shows up here." });
  /** Why it is not as it should be, as the platform's checks wrote it down. */
  const raw = (a: App) => a.trouble?.raw ?? (a.phase === "NeedsAttention" ? a.conditions.find((c) => c.type === "Ready" && c.status === "False")?.message : undefined);
</script>

{#snippet stand(a: App)}<Stand {...appStands(a)} />{/snippet}

<Page of={[apps, groups, users, jobs]} counts={appCounts(apps.value, deploys.value)} bind:find findLabel="Search apps">
  {#snippet tools()}<SortBy {order} names={orders} />{/snippet}
  <Tiles {parts} key={(a) => a.name} {name} {...said}>
    {#snippet picture(a)}<Logo names={logoNames(a)} title={name(a)} large />{/snippet}
    {#snippet line(a)}{@const s = appStands(a)}{#if s.say === "Runs"}{a.usedFor ?? who(a)}{:else}<Stand {...s} />{/if}{/snippet}
  </Tiles>
  {#snippet panel()}
    {#if open}
      <Panel title={name(open)}>
        {#snippet mark()}<Logo names={logoNames(open)} title={name(open)} />{/snippet}
        {#if open.trouble}
          <p class="px-1 py-1.5 font-medium">{open.trouble.error}</p>
          <p class="px-1 pb-2 text-muted-foreground">{open.trouble.detail}</p>
        {/if}
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="Used for" text={open.usedFor} />
        <Fact label="Who opens it" text={who(open)} />
        <Fact label="From where" text={reaches[open.reach]} />
        <Fact label="Address" text={open.url?.replace(/^https:\/\//, "")} />
        <Fact label="Version" text={beside(open.version, open.catalog?.newer && `${open.catalog.version} is out`)} />
        <Fact label="Last backup" text={stamp(open.lastBackup?.at) || "None yet"} />
        <Fact label="Restore tested" text={open.restoreTest ? beside(stamp(open.restoreTest.at), !open.restoreTest.passed && "did not work") : undefined} />
        <Fact label="Data" text={room(open.data?.size)} />
        <Fact label="Removed on" text={open.expiresAt ? `${stamp(open.expiresAt)}, unless its owner opens it` : undefined} />
        <Fact label="Paused" text={open.paused?.reason} />
        <Raw text={raw(open)} />
        {#if open.without.length}
          <Part title="What it goes without" count={open.without.length}>
            {#each open.without as w}<p class="px-1 py-1.5">{w.message}</p>{/each}
          </Part>
        {/if}
        {#if open.downloads.length}
          <Part title="For computers and phones" count={open.downloads.length}>
            {#each open.downloads as d}
              <a href={d.url} target="_blank" rel="noreferrer" class="flex h-8 items-center gap-3 rounded-md px-1 outline-none hover:bg-muted focus-visible:bg-muted">
                <span class="min-w-0 flex-1 truncate">{d.name}</span><span class="text-xs text-muted-foreground capitalize">{d.platform}</span><OpenIcon class="size-4 text-muted-foreground" />
              </a>
            {/each}
          </Part>
        {/if}
        {#snippet foot()}
          {#if open.url}<Button href={open.url} target="_blank" rel="noreferrer"><OpenIcon data-icon="inline-start" />Open {name(open)}</Button>{/if}
        {/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>
