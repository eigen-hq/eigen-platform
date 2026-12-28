<script lang="ts">
  // The apps of the company, or those that belong to one person each: all of them
  // beside the side bar, and the page of the one that is open. What belongs to an
  // app stands there: its data and database, its backups, what happened to it, and
  // what is wrong with it. An app that needs somebody stands first.
  import OpenIcon from "phosphor-svelte/lib/ArrowSquareOutIcon";
  import { Button } from "$lib/components/ui/button";
  import { read } from "$lib/api/read.svelte";
  import { appCounts, appTitle, logoNames, opensTo, personName, type App } from "$lib/say";
  import { holds, size, under, upper } from "$lib/words";
  import { Choice } from "../shell/look.svelte";
  import { router } from "../shell/router.svelte";
  import Logo from "../parts/Logo.svelte";
  import Sheet from "../parts/Sheet.svelte";
  import SortBy from "../parts/SortBy.svelte";
  import Split from "../parts/Split.svelte";
  import About from "./app/About.svelte";
  import Activity, { activity } from "./app/Activity.svelte";
  import Backups from "./app/Backups.svelte";
  import Data from "./app/Data.svelte";
  import Overview from "./app/Overview.svelte";
  import { sides } from "./app/sides";
  import { kind } from "./catalog/kinds";
  import { standing } from "./app/warned";
  import { deeds } from "./app/deeds";
  import More from "../parts/More.svelte";
  import { mayChange } from "$lib/rights";

  const apps = read("/v0/apps"), groups = read("/v0/groups"), users = read("/v0/users"), jobs = read("/v0/capabilities"), deploys = read("/v0/deploys"), me = read("/v0/whoami");
  const catalog = read("/v0/catalog"), storage = read("/v0/storage"), backups = read("/v0/backups");
  const changes = read("/v0/changes"), tasks = read("/v0/tasks"), inbox = read("/v0/inbox");
  // The page is made anew for each tab.
  const personal = router.path === "/apps/personal";
  const order = new Choice("my-apps-by", ["name", "category", "who", "state", "size"] as const, "name");
  const orders = { name: "Name", category: "Category", who: "Access", state: "State", size: "Size" };
  let find = $state("");

  const name = (a: App) => appTitle(apps.value, a.name);
  const who = (a: App) =>
    a.owner
      ? `Only ${personName(users.value, a.owner)}`
      : a.open
        ? "Anyone, without signing in"
        : opened(a) || "Everyone";
  const opened = (a: App) => {
    const to = opensTo(a, groups.value);
    return [...to.groups.map((g) => groups.value?.find((x) => x.name === g)?.title ?? upper(g)), ...to.people.map((p) => personName(users.value, p))].join(", ");
  };
  const all = $derived((apps.value ?? []).filter((a) => !!a.owner === personal).sort((a, b) => name(a).localeCompare(name(b))));
  const shown = $derived(all.filter((a) => holds(find, name(a), a.usedFor, a.name)));
  const OTHER = "Not filed yet";
  /** Where the catalog has it, or the first of its jobs is filed. */
  const category = (a: App) => {
    const entry = a.catalog && catalog.value?.find((e) => e.name === a.name);
    if (entry) return kind(entry.category).label;
    const job = jobs.value?.capabilities.find((c) => c.id === a.purpose?.capabilities[0]?.capability);
    const group = jobs.value?.groups.find((g) => g.id === job?.group)?.title;
    return group ? kind(group).label : OTHER;
  };
  const takes = (a: App) => storage.value?.apps.find((s) => s.app === a.name);
  const bytes = (a: App) => {
    const t = takes(a);
    return t ? t.files + t.database : 0;
  };
  const takenBy = (a: App) => (storage.value?.measured ? size(bytes(a)) : "Not measured");
  const stand = (a: App) => standing(inbox.value, a);
  const urgent = (a: App) => ({ bad: 0, look: 1, none: 2 })[stand(a).tone ?? "none"];
  const parts = $derived.by(() => {
    if (order.value === "name") return [{ items: [...shown].sort((a, b) => urgent(a) - urgent(b)) }];
    if (order.value === "size") return [{ items: [...shown].sort((a, b) => bytes(b) - bytes(a)) }];
    // First what needs a look, last what simply runs.
    if (order.value === "state") {
      return under([...shown].sort((a, b) => urgent(a) - urgent(b) || Number(!!stand(a).well) - Number(!!stand(b).well)), (a) => stand(a).say);
    }
    return under(shown, order.value === "category" ? category : who).sort((a, b) => Number(a.title === OTHER) - Number(b.title === OTHER) || a.title.localeCompare(b.title));
  });
  const activityOf = (a: App) => activity([a], name, changes.value, tasks.value, users.value);
</script>

<Split
  of={[apps, groups, users, jobs, storage, inbox]}
  counts={appCounts(apps.value, deploys.value, storage.value)}
  bind:find
  findLabel="Search apps"
  {parts}
  {all}
  key={(a) => a.name}
  {name}
  stands={(a) => (stand(a).well ? undefined : order.value === "size" ? { ...stand(a), say: takenBy(a) } : stand(a))}
  empty={personal ? "No personal apps" : "No apps yet"}
  emptyText={personal ? "An app that someone runs for themselves shows up here." : "What you install from the catalog shows up here."}
>
  {#snippet tools()}<SortBy {order} names={orders} small />{/snippet}
  {#snippet picture(a)}<Logo names={logoNames(a)} title={name(a)} large />{/snippet}
  {#snippet line(a)}{order.value === "size" ? takenBy(a) : category(a) === OTHER ? (a.usedFor ?? OTHER) : category(a)}{/snippet}

  {#snippet children(a)}
    <Sheet of={a.name} title={name(a)} views={sides([a], backups.value, activityOf(a).length)}>
      {#snippet mark()}<Logo names={logoNames(a)} title={name(a)} />{/snippet}
      {#snippet tools()}
        {#if mayChange(me.value, a)}<More deeds={deeds(a, name(a))} />{/if}
        {#if a.url && !a.paused && !a.cutOff}<Button href={a.url} target="_blank" rel="noreferrer" aria-label="Open {name(a)}" class="pointer-coarse:h-9">Open<OpenIcon data-icon="inline-end" /></Button>{/if}
      {/snippet}
      {#snippet children(view)}
        {#if view === "about"}
          <About {a} who={who(a)} />
        {:else if view === "data"}
          <Data {a} name={name(a)} />
        {:else if view === "backups"}
          <Backups {a} name={name(a)} />
        {:else}
          <Activity done={activityOf(a)} />
        {/if}
      {/snippet}
    </Sheet>
  {/snippet}
  {#snippet overview()}<Overview />{/snippet}
</Split>
