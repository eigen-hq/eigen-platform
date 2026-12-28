<script lang="ts">
  import OpenIcon from "phosphor-svelte/lib/ArrowSquareOutIcon";
  import TilesIcon from "phosphor-svelte/lib/GridFourIcon";
  import RowsIcon from "phosphor-svelte/lib/RowsIcon";
  import { Button } from "$lib/components/ui/button";
  import { read } from "$lib/api/read.svelte";
  import { appStands, appTitle, logoNames, personName, reaches, type App } from "$lib/say";
  import { beside, holds, many, room, stamp, when } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import { view } from "../shell/view.svelte";
  import Choice from "../parts/Choice.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Raw from "../parts/Raw.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";
  import Tiles from "../parts/Tiles.svelte";

  const apps = read("/v0/apps"), groups = read("/v0/groups"), users = read("/v0/users");
  let find = $state("");

  const name = (a: App) => appTitle(apps.value, a.name);
  const who = (a: App) =>
    a.owner
      ? `Only ${personName(users.value, a.owner)}`
      : a.open
        ? "Anyone, without signing in"
        : a.groups.map((g) => groups.value?.find((x) => x.name === g)?.title ?? g).join(", ") || "Everyone";
  const all = $derived([...(apps.value ?? [])].sort((a, b) => name(a).localeCompare(name(b))));
  const shown = $derived(all.filter((a) => holds(find, name(a), a.usedFor, a.name)));
  const own = $derived(shown.filter((a) => a.owner));
  const parts = $derived([{ title: own.length ? "Company" : undefined, items: shown.filter((a) => !a.owner) }, { title: "Of one person", items: own }]);
  const open = $derived(all.find((a) => a.name === router.open));
  const look = $derived(all.filter((a) => appStands(a).tone).length);
  const said = $derived({ empty: find ? "No app found" : "No apps yet", emptyText: find ? "Try another word." : "What you install from the catalog shows up here." });
  /** Why it is not as it should be, as the platform's checks wrote it down. */
  const raw = (a: App) => a.trouble?.raw ?? (a.phase === "NeedsAttention" ? a.conditions.find((c) => c.type === "Ready" && c.status === "False")?.message : undefined);
</script>

{#snippet mark(a: App)}<Logo names={logoNames(a)} title={name(a)} />{/snippet}
{#snippet stand(a: App)}<Stand {...appStands(a)} />{/snippet}

<Page of={[apps, groups, users]} bind:find findLabel="Search apps" note={apps.value ? beside(many(all.length, "app"), look > 0 && `${look} to look at`) : ""}>
  {#snippet tools()}
    <Choice bind:value={view.apps} label="Show as" iconOnly options={[{ value: "tiles", label: "Tiles", icon: TilesIcon }, { value: "rows", label: "Rows", icon: RowsIcon }]} />
  {/snippet}
  {#if view.apps === "tiles"}
    <Tiles {parts} key={(a) => a.name} {...said}>
      {#snippet picture(a)}<Logo names={logoNames(a)} title={name(a)} large />{/snippet}
      {#snippet title(a)}
        {@const s = appStands(a)}
        <span class="truncate">{name(a)}</span>
        {#if s.say !== "Runs"}<span class="ml-auto shrink-0 text-xs text-muted-foreground"><Stand {...s} /></span>{/if}
      {/snippet}
    </Tiles>
  {:else}
    <Rows
      label="Name"
      {parts}
      {mark}
      key={(a) => a.name}
      {name}
      columns={[
        { label: "Used for", width: "w-40", from: "md", text: (a) => a.usedFor },
        { label: "Who opens it", width: "w-48", from: "lg", text: who },
        { label: "Version", width: "w-20", from: "xl", text: (a) => a.version },
        { label: "Last backup", width: "w-24", from: "xl", text: (a) => when(a.lastBackup?.at) || "None yet" },
        { label: "State", width: "w-28", cell: stand },
      ]}
      {...said}
    />
  {/if}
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
