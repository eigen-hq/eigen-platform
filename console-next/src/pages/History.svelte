<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { appTitle, holdsWord } from "$lib/say";
  import { holds, stamp, upper, when } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import { admin } from "$lib/rights";
  import BackupTools from "./app/BackupTools.svelte";
  import Notice from "../parts/Notice.svelte";
  import ToApp from "../parts/ToApp.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";

  type Backup = components["schemas"]["Backup"];
  const backups = read("/v0/backups"), apps = read("/v0/apps");
  let find = $state("");
  const day = new Intl.DateTimeFormat("en-GB", { weekday: "long", day: "numeric", month: "long" });
  const all = $derived([...(backups.value ?? [])].sort((a, b) => b.createdAt.localeCompare(a.createdAt)));
  const title = (b: Backup) => appTitle(apps.value, b.app);
  const parts = $derived.by(() => {
    const days = new Map<string, Backup[]>();
    for (const b of all) {
      if (!holds(find, title(b))) continue;
      const d = day.format(new Date(b.createdAt));
      const of = days.get(d);
      if (of) of.push(b);
      else days.set(d, [b]);
    }
    return [...days].map(([d, items]) => ({ title: d, items }));
  });
  const me = read("/v0/whoami");
  /** It is still here, so it can go back. */
  const a = $derived(apps.value?.find((x) => x.name === open?.app));
  const open = $derived(all.find((b) => b.name === router.open));
  const why = (b: Backup) => (b.reason === "scheduled" || !b.reason ? "Every night" : b.reason === "retry" ? "Tried again" : upper(b.reason));
  const stands = (b: Backup): Standing => (b.phase === "Completed" ? { say: "Done" } : b.phase === "Failed" ? { say: "Did not work", tone: "bad" } : { say: "Under way" });
</script>

{#snippet mark(b: Backup)}<Logo names={[b.app]} title={title(b)} />{/snippet}
{#snippet stand(b: Backup)}<Stand {...stands(b)} />{/snippet}

<Page of={[backups, apps]} bind:find findLabel="Search by app">
  <Rows
    label="App"
    {parts}
    {mark}
    key={(b) => b.name}
    name={title}
    columns={[
      { label: "Why", width: "w-52", from: "lg", text: why },
      { label: "When", width: "w-24", from: "md", text: (b) => when(b.createdAt) },
      { label: "State", width: "w-32", cell: stand },
    ]}
    empty={find ? "No backup found" : "No backups yet"}
  />
  {#snippet panel()}
    {#if open}
      <Panel title={title(open)}>
        {#snippet mark()}<Logo names={[open.app]} title={title(open)} />{/snippet}
        {#if open.message}<Notice text={open.message} bad={open.phase === "Failed"} />{/if}
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="Started" text={stamp(open.createdAt)} />
        <Fact label="Done" text={stamp(open.completedAt)} />
        <Fact label="Why" text={why(open)} />
        <Fact label="Holds" text={upper(open.holds?.map((h) => holdsWord[h]).join(", ") ?? "")} />
        <Fact label="Kept" text={open.keep ? "For good" : undefined} />
        {#snippet foot()}
          {#if open.phase === "Completed" && a && admin(me.value)}<BackupTools b={open} name={title(open)} />{/if}
          <ToApp apps={apps.value} app={open.app} />
        {/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>
