<script lang="ts">
  // The apps of the company, or those that belong to one person each: all of them
  // beside the side bar, and the page of the one that is open. What belongs to an
  // app stands there: its data and database, its backups, what happened to it.
  import OpenIcon from "phosphor-svelte/lib/ArrowSquareOutIcon";
  import BackupsIcon from "phosphor-svelte/lib/ClockCounterClockwiseIcon";
  import DataIcon from "phosphor-svelte/lib/DatabaseIcon";
  import ChangeIcon from "phosphor-svelte/lib/GitCommitIcon";
  import AboutIcon from "phosphor-svelte/lib/InfoIcon";
  import TaskIcon from "phosphor-svelte/lib/ListChecksIcon";
  import ActivityIcon from "phosphor-svelte/lib/PulseIcon";
  import { Button } from "$lib/components/ui/button";
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { appCounts, appStands, appTitle, byWhom, changeStands, changeTitle, holdsWord, logoNames, ofBackup, personName, reaches, taskStands, taskTitle, type App } from "$lib/say";
  import { beside, holds, many, room, size, stamp, under, upper, when } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { Choice } from "../shell/look.svelte";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Halves from "../parts/Halves.svelte";
  import Line from "../parts/Line.svelte";
  import Logo from "../parts/Logo.svelte";
  import Notice from "../parts/Notice.svelte";
  import Part from "../parts/Part.svelte";
  import Raw from "../parts/Raw.svelte";
  import Sheet from "../parts/Sheet.svelte";
  import SortBy from "../parts/SortBy.svelte";
  import Split from "../parts/Split.svelte";
  import Stand from "../parts/Stand.svelte";
  import There from "../parts/There.svelte";

  type Database = components["schemas"]["Database"];
  const apps = read("/v0/apps"), groups = read("/v0/groups"), users = read("/v0/users"), jobs = read("/v0/capabilities"), deploys = read("/v0/deploys"), nodes = read("/v0/nodes");
  const storage = read("/v0/storage"), databases = read("/v0/databases");
  const backups = read("/v0/backups"), gaps = read("/v0/backup-gaps"), kept = read("/v0/backup-settings");
  const changes = read("/v0/changes"), tasks = read("/v0/tasks");
  // The page is made anew for each tab.
  const personal = router.path === "/apps/personal";
  const order = new Choice("my-apps-by", ["name", "category", "who", "state", "size"] as const, "name");
  const orders = { name: "Name", category: "Category", who: "Who opens it", state: "State", size: "Size" };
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
  const parts = $derived.by(() => {
    if (order.value === "name") return [{ items: shown }];
    if (order.value === "size") return [{ items: [...shown].sort((a, b) => bytes(b) - bytes(a)) }];
    // First what needs a look, last what simply runs.
    if (order.value === "state") {
      const urgent = (a: App) => ({ bad: 0, look: 1, none: appStands(a).say === "Runs" ? 3 : 2 })[appStands(a).tone ?? "none"];
      return under([...shown].sort((a, b) => urgent(a) - urgent(b)), (a) => appStands(a).say);
    }
    return under(shown, order.value === "category" ? category : who).sort((a, b) => Number(a.title === OTHER) - Number(b.title === OTHER) || a.title.localeCompare(b.title));
  });
  /** Why it is not as it should be, as the platform's checks wrote it down. */
  const raw = (a: App) => a.trouble?.raw ?? (a.phase === "NeedsAttention" ? a.conditions.find((c) => c.type === "Ready" && c.status === "False")?.message : undefined);

  const platforms = { desktop: "Computer", ios: "iPhone and iPad", android: "Android" };
  const engines: Record<Database["engine"], string> = { postgres: "PostgreSQL", mariadb: "MariaDB", mysql: "MySQL" };
  const databaseOf = (a: App) => databases.value?.find((d) => d.app === a.name);
  const grew = (d: Database) => (d.growth === null ? undefined : `${d.growth < 0 ? "-" : "+"}${size(Math.abs(d.growth))} since ${stamp(d.growthSince)}`);
  const backupsOf = (a: App) => (backups.value ?? []).filter((b) => b.app === a.name && b.phase === "Completed").sort((x, y) => y.createdAt.localeCompare(x.createdAt));
  const machinesOf = (a: App) => (nodes.value ?? []).filter((n) => n.apps.includes(a.name)).map((n) => n.name).join(", ");

  /** What was changed in it and what agents did for it, the newest first. */
  type Done = { key: string; at: string; title: string; by: string; stands: Standing; href: string; task: boolean };
  const activityOf = (a: App): Done[] =>
    [
      ...(changes.value ?? []).filter((c) => c.app === a.name).map((c): Done => ({ key: `change-${c.name}`, at: c.createdAt, title: changeTitle(c, name(a)), by: byWhom(users.value, c.requester), stands: changeStands(c), href: `/security/changes?open=${encodeURIComponent(c.name)}`, task: false })),
      ...(tasks.value ?? []).filter((t) => t.app === a.name).map((t): Done => ({ key: `task-${t.name}`, at: t.createdAt, title: taskTitle(t, name(a), users.value), by: byWhom(users.value, t.requester), stands: taskStands(t), href: `/ai?open=${encodeURIComponent(t.name)}`, task: true })),
    ].sort((x, y) => y.at.localeCompare(x.at));
  const views = (a: App) => [
    { id: "about", label: "Overview", icon: AboutIcon },
    { id: "data", label: "Data", icon: DataIcon },
    { id: "backups", label: "Backups", icon: BackupsIcon, count: backupsOf(a).length },
    { id: "activity", label: "Activity", icon: ActivityIcon, count: activityOf(a).length },
  ];
</script>

<Split
  of={[apps, groups, users, jobs, storage]}
  counts={appCounts(apps.value, deploys.value, storage.value)}
  bind:find
  findLabel="Search apps"
  {parts}
  {all}
  key={(a) => a.name}
  {name}
  empty={personal ? "No personal apps" : "No apps yet"}
  emptyText={personal ? "An app that someone runs for themselves shows up here." : "What you install from the catalog shows up here."}
>
  {#snippet tools()}<SortBy {order} names={orders} small />{/snippet}
  {#snippet picture(a)}<Logo names={logoNames(a)} title={name(a)} large />{/snippet}
  {#snippet line(a)}{@const s = appStands(a)}{#if order.value === "size"}{storage.value?.measured ? size(bytes(a)) : "Not measured"}{:else if s.say === "Runs"}{a.usedFor ?? who(a)}{:else}<Stand {...s} />{/if}{/snippet}

  {#snippet children(a)}
    <Sheet of={a.name} title={name(a)} views={views(a)}>
      {#snippet mark()}<Logo names={logoNames(a)} title={name(a)} />{/snippet}
      {#snippet tools()}
        {#if a.url}<Button href={a.url} target="_blank" rel="noreferrer" aria-label="Open {name(a)}" class="pointer-coarse:h-9">Open<OpenIcon data-icon="inline-end" /></Button>{/if}
      {/snippet}
      {#snippet children(view)}
        {#if view === "about"}
          <Halves>
            {#if a.trouble}<Notice title={a.trouble.error} text={a.trouble.detail} bad />{/if}
            <Fact label="State"><Stand {...appStands(a)} /></Fact>
            <Fact label="Used for" text={a.usedFor} />
            <Fact label="Who opens it" text={who(a)} />
            <Fact label="From where" text={reaches[a.reach]} />
            <Fact label="Address" text={a.url?.replace(/^https:\/\//, "")} />
            <Fact label="Version" text={beside(a.version, a.catalog?.newer && `${a.catalog.version} is out`)} />
            <Fact label="Runs on" text={machinesOf(a)} />
            <Fact label="Removed on" text={a.expiresAt ? `${stamp(a.expiresAt)}, unless its owner opens it` : undefined} />
            <Fact label="Paused" text={a.paused?.reason} />
            <Raw text={raw(a)} />
            {#snippet more()}
              {#if a.without.length}
                <Part title="What it goes without" count={a.without.length}>
                  {#each a.without as w}<p class="px-1 py-1.5">{w.message}</p>{/each}
                </Part>
              {/if}
              {#if a.downloads.length}
                <Part title="For computers and phones" count={a.downloads.length}>
                  {#each a.downloads as d}<Line text={d.name} more={platforms[d.platform]} href={d.url} />{/each}
                </Part>
              {/if}
            {/snippet}
          </Halves>
        {:else if view === "data"}
          {@const t = takes(a)}
          {@const d = databaseOf(a)}
          <There of={[databases]}>
            <Halves>
              {#if t && storage.value?.measured}
                <Fact label="All" text={size(t.files + t.database)} />
                <Fact label="Files" text={size(t.files)} />
                <Fact label="Database" text={t.database ? size(t.database) : d?.size ? size(d.size) : d ? "Not measured" : "None"} />
              {:else}
                <Fact label="All" text="Not measured here" />
              {/if}
              <Fact label="Room set aside" text={room(a.data?.size)} />
              {#snippet more()}
                {#if d}
                  <Part title="Its database">
                    <Fact label="Runs on" text={engines[d.engine]} />
                    <Fact label="Size" text={d.size === null ? "Not measured" : size(d.size)} />
                    <Fact label="Growth" text={grew(d)} />
                    {#each d.restore as r}
                      <Fact label="Goes back to" text={`Any moment from ${stamp(r.from)} until ${r.now ? "now" : stamp(r.to)}`} />
                    {:else}
                      <Fact label="Goes back to" text="Its last backup" />
                    {/each}
                  </Part>
                {/if}
              {/snippet}
            </Halves>
          </There>
        {:else if view === "backups"}
          {@const done = backupsOf(a)}
          {@const gap = gaps.value?.find((g) => g.app === a.name)}
          <There of={[backups, gaps, kept]}>
            <Halves>
              {#if gap?.message}<Notice text={gap.message} bad={gap.state === "none" || gap.state === "failed"} />{/if}
              <Fact label="Newest" text={stamp(done[0]?.completedAt) || "None yet"} />
              <Fact label="Holds" text={upper(done[0]?.holds?.map((h) => holdsWord[h]).join(", ") ?? "")} />
              <Fact label="Restore tested" text={a.restoreTest ? beside(stamp(a.restoreTest.at), !a.restoreTest.passed && "Did not work") : undefined} />
              <Fact label="Kept for" text={kept.value && many(kept.value.retentionDays, "day")} />
              {#snippet more()}
                {#if done.length}
                  <Part title="Goes back to" count={done.length}>
                    {#each done as b (b.name)}<Line text={stamp(b.completedAt)} more={ofBackup(b)} />{/each}
                  </Part>
                {/if}
              {/snippet}
            </Halves>
          </There>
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
