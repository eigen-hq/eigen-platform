<script lang="ts">
  // The apps of the company, or those that belong to one person each: all of them
  // beside the side bar, and the page of the one that is open. What belongs to an
  // app stands there: its data and database, its backups, what happened to it, and
  // what is wrong with it. An app that needs somebody stands first.
  import OpenIcon from "phosphor-svelte/lib/ArrowSquareOutIcon";
  import BackupsIcon from "phosphor-svelte/lib/ClockCounterClockwiseIcon";
  import DataIcon from "phosphor-svelte/lib/DatabaseIcon";
  import ChangeIcon from "phosphor-svelte/lib/GitCommitIcon";
  import AboutIcon from "phosphor-svelte/lib/InfoIcon";
  import TaskIcon from "phosphor-svelte/lib/ListChecksIcon";
  import ActivityIcon from "phosphor-svelte/lib/PulseIcon";
  import { Button } from "$lib/components/ui/button";
  import { read } from "$lib/api/read.svelte";
  import { appCounts, appTitle, byWhom, changeStands, changeTitle, logoNames, opensTo, personName, taskStands, taskTitle, type App } from "$lib/say";
  import { beside, holds, size, under, upper, when } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { Choice } from "../shell/look.svelte";
  import { router } from "../shell/router.svelte";
  import Line from "../parts/Line.svelte";
  import Logo from "../parts/Logo.svelte";
  import Sheet from "../parts/Sheet.svelte";
  import SortBy from "../parts/SortBy.svelte";
  import Split from "../parts/Split.svelte";
  import There from "../parts/There.svelte";
  import About from "./app/About.svelte";
  import Backups from "./app/Backups.svelte";
  import Data from "./app/Data.svelte";
  import { standing } from "./app/warned";
  import { deeds } from "./app/deeds";
  import More from "../parts/More.svelte";
  import { mayChange } from "$lib/rights";

  const apps = read("/v0/apps"), groups = read("/v0/groups"), users = read("/v0/users"), jobs = read("/v0/capabilities"), deploys = read("/v0/deploys"), me = read("/v0/whoami");
  const storage = read("/v0/storage"), backups = read("/v0/backups");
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
  /** Where the first of its jobs is filed. */
  const category = (a: App) => {
    const job = jobs.value?.capabilities.find((c) => c.id === a.purpose?.capabilities[0]?.capability);
    return jobs.value?.groups.find((g) => g.id === job?.group)?.title ?? OTHER;
  };
  const takes = (a: App) => storage.value?.apps.find((s) => s.app === a.name);
  const bytes = (a: App) => {
    const t = takes(a);
    return t ? t.files + t.database : 0;
  };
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
  const backupsOf = (a: App) => (backups.value ?? []).filter((b) => b.app === a.name && b.phase === "Completed");

  /** What was changed in it and what agents did for it, the newest first. */
  type Done = { key: string; at: string; title: string; by: string; stands: Standing; href: string; task: boolean };
  const activityOf = (a: App): Done[] =>
    [
      ...(changes.value ?? []).filter((c) => c.app === a.name).map((c): Done => ({ key: `change-${c.name}`, at: c.createdAt, title: changeTitle(c, name(a)), by: byWhom(users.value, c.requester), stands: changeStands(c), href: `/records/changes?open=${encodeURIComponent(c.name)}`, task: false })),
      ...(tasks.value ?? []).filter((t) => t.app === a.name).map((t): Done => ({ key: `task-${t.name}`, at: t.createdAt, title: taskTitle(t, name(a), users.value), by: byWhom(users.value, t.requester), stands: taskStands(t), href: `/agents?open=${encodeURIComponent(t.name)}`, task: true })),
    ].sort((x, y) => y.at.localeCompare(x.at));
  const views = (a: App) => [
    { id: "about", label: "Overview", icon: AboutIcon },
    { id: "data", label: "Data", icon: DataIcon },
    { id: "backups", label: "Backups", icon: BackupsIcon, count: backupsOf(a).length },
    { id: "activity", label: "Activity", icon: ActivityIcon, count: activityOf(a).length },
  ];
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
  stands={(a) => (stand(a).well ? undefined : stand(a))}
  empty={personal ? "No personal apps" : "No apps yet"}
  emptyText={personal ? "An app that someone runs for themselves shows up here." : "What you install from the catalog shows up here."}
>
  {#snippet tools()}<SortBy {order} names={orders} small />{/snippet}
  {#snippet picture(a)}<Logo names={logoNames(a)} title={name(a)} large />{/snippet}
  {#snippet line(a)}{#if order.value === "size"}{storage.value?.measured ? size(bytes(a)) : "Not measured"}{:else}{a.usedFor ?? who(a)}{/if}{/snippet}

  {#snippet children(a)}
    <Sheet of={a.name} title={name(a)} views={views(a)}>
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
          <There of={[changes, tasks]}>
            {#each activityOf(a) as d (d.key)}
              <Line text={d.title} stands={d.stands} more={beside(d.by, when(d.at))} href={d.href}>
                {#snippet mark()}{#if d.task}<TaskIcon class="size-5 text-muted-foreground" />{:else}<ChangeIcon class="size-5 text-muted-foreground" />{/if}{/snippet}
              </Line>
            {:else}
              <p class="flex min-h-8 items-center px-1 text-muted-foreground">Nothing happened to it yet.</p>
            {/each}
          </There>
        {/if}
      {/snippet}
    </Sheet>
  {/snippet}
</Split>
