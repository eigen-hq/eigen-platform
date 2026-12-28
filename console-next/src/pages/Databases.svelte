<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { holds, size, stamp, when } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Rows from "../parts/Rows.svelte";

  type Database = components["schemas"]["Database"];
  const databases = read("/v0/databases");
  let find = $state("");
  const engines: Record<Database["engine"], string> = { postgres: "PostgreSQL", mariadb: "MariaDB", mysql: "MySQL" };
  const all = $derived([...(databases.value ?? [])].sort((a, b) => (b.size ?? 0) - (a.size ?? 0)));
  const parts = $derived([{ items: all.filter((d) => holds(find, d.title, engines[d.engine])) }]);
  const open = $derived(all.find((d) => d.app === router.open));
  const grew = (d: Database) => (d.growth === null ? undefined : `${d.growth < 0 ? "-" : "+"}${size(Math.abs(d.growth))}`);
  const back = (d: Database) => d.restore[0]?.from;
</script>

{#snippet mark(d: Database)}<Logo names={[d.app]} title={d.title} />{/snippet}

<Page of={[databases]} bind:find findLabel="Search databases">
  <Rows
    label="App"
    {parts}
    {mark}
    key={(d) => d.app}
    name={(d) => d.title}
    columns={[
      { label: "Runs on", width: "w-28", from: "md", text: (d) => engines[d.engine] },
      { label: "Goes back to", width: "w-28", from: "lg", text: (d) => when(back(d)) },
      { label: "Growth", width: "w-24", from: "lg", end: true, text: grew },
      { label: "Size", width: "w-24", end: true, text: (d) => (d.size === null ? "Not measured" : size(d.size)) },
    ]}
    empty={find ? "No database found" : "No databases yet"}
  />
  {#snippet panel()}
    {#if open}
      <Panel title={open.title}>
        {#snippet mark()}<Logo names={[open.app]} title={open.title} />{/snippet}
        <Fact label="Runs on" text={engines[open.engine]} />
        <Fact label="Size" text={open.size === null ? "Not measured" : size(open.size)} />
        <Fact label="Growth" text={grew(open) && `${grew(open)} since ${stamp(open.growthSince)}`} />
        {#each open.restore as r}
          <Fact label="Goes back to" text={`Any moment from ${stamp(r.from)} until ${r.now ? "now" : stamp(r.to)}`} />
        {:else}
          <Fact label="Goes back to" text="Its last backup" />
        {/each}
      </Panel>
    {/if}
  {/snippet}
</Page>
