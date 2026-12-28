<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import { appTitle } from "$lib/say";
  import { holds, size, stamp, when } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Rows from "../parts/Rows.svelte";

  type Row = { app: string; title: string; all: number; files?: number; database?: number; left?: { backup?: string } };
  const storage = read("/v0/storage"), apps = read("/v0/apps");
  let find = $state("");
  const here = $derived((storage.value?.apps ?? []).map((a): Row => ({ ...a, title: appTitle(apps.value, a.app), all: a.files + a.database })).sort((a, b) => b.all - a.all));
  const left = $derived((storage.value?.leftovers ?? []).map((l): Row => ({ app: l.app, title: appTitle(apps.value, l.app), all: l.size, left: { backup: l.backup } })));
  const found = (r: Row) => holds(find, r.title);
  const parts = $derived([
    { title: "Apps", items: here.filter(found) },
    { title: "Left by removed apps", items: left.filter(found) },
  ]);
  const open = $derived([...here, ...left].find((r) => r.app === router.open));
  const sum = $derived([...here, ...left].reduce((n, r) => n + r.all, 0));
  const most = $derived(Math.max(1, ...here.map((r) => r.all)));
</script>

{#snippet mark(r: Row)}<Logo names={[r.app]} title={r.title} />{/snippet}
{#snippet bar(r: Row)}
  <svg viewBox="0 0 100 4" preserveAspectRatio="none" class="h-1 w-full overflow-hidden rounded-full" aria-hidden="true"><rect width={Math.max(1, (r.all / most) * 100)} height="4" class="fill-foreground/70" /></svg>
{/snippet}

<Page of={[storage, apps]} bind:find findLabel="Search apps" note={storage.value?.measured ? `${size(sum)} on the disks, every copy counted` : ""}>
  {#if storage.value?.measured}
    <Rows
      label="App"
      {parts}
      {mark}
      key={(r) => r.app}
      name={(r) => r.title}
      columns={[
        { label: "Compared", width: "w-48", from: "md", cell: bar },
        { label: "Files", width: "w-20", from: "lg", end: true, text: (r) => (r.files === undefined ? "" : size(r.files)) },
        { label: "Database", width: "w-20", from: "lg", end: true, text: (r) => (r.database ? size(r.database) : "") },
        { label: "All", width: "w-20", end: true, text: (r) => size(r.all) },
      ]}
      empty={find ? "No app found" : "Nothing stored yet"}
    />
  {:else}
    <Rows label="App" parts={[]} key={String} name={String} empty="Not measured here" emptyText="This cell does not measure what each app takes." />
  {/if}
  {#snippet panel()}
    {#if open}
      <Panel title={open.title}>
        {#snippet mark()}<Logo names={[open.app]} title={open.title} />{/snippet}
        <Fact label="All" text={size(open.all)} />
        <Fact label="Files" text={open.files === undefined ? undefined : size(open.files)} />
        <Fact label="Database" text={open.database ? size(open.database) : undefined} />
        {#if open.left}
          <Fact label="Why it is here" text="The app was removed and its data was kept." />
          <Fact label="Last backup" text={open.left.backup ? `${stamp(open.left.backup)}, ${when(open.left.backup)}` : "None"} />
        {/if}
      </Panel>
    {/if}
  {/snippet}
</Page>
