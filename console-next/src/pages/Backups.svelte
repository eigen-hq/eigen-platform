<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import { appTitle } from "$lib/say";
  import { beside, holds, many, stamp, when } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Line from "../parts/Line.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";

  type S = components["schemas"];
  type Row = { app: string; title: string; done: S["Backup"][]; gap?: S["BackupGap"] };
  const backups = read("/v0/backups"), gaps = read("/v0/backup-gaps"), apps = read("/v0/apps"), kept = read("/v0/backup-settings");
  let find = $state("");
  const rows = $derived.by(() => {
    const by = new Map<string, S["Backup"][]>();
    for (const b of backups.value ?? []) if (b.phase === "Completed") by.set(b.app, [...(by.get(b.app) ?? []), b]);
    return (apps.value ?? [])
      .map((a): Row => ({ app: a.name, title: appTitle(apps.value, a.name), done: (by.get(a.name) ?? []).sort((x, y) => y.createdAt.localeCompare(x.createdAt)), gap: gaps.value?.find((g) => g.app === a.name) }))
      .sort((a, b) => a.title.localeCompare(b.title));
  });
  const says: Record<S["BackupGap"]["state"], Standing> = {
    new: { say: "First one comes soon" },
    none: { say: "No backup", tone: "bad" },
    failed: { say: "Last one failed", tone: "bad" },
    late: { say: "Late", tone: "look" },
    incomplete: { say: "Not everything in it", tone: "look" },
  };
  const stands = (r: Row): Standing => (r.gap ? says[r.gap.state] : r.done.length ? { say: "Backed up" } : { say: "None yet" });
  const shown = $derived(rows.filter((r) => holds(find, r.title)));
  const parts = $derived([
    { title: "Needs a look", items: shown.filter((r) => stands(r).tone) },
    { title: "Backed up", items: shown.filter((r) => !stands(r).tone) },
  ]);
  const open = $derived(rows.find((r) => r.app === router.open));
  const holdsWord = { files: "files", database: "database", bucket: "stored files", keys: "passwords and keys" };
</script>

{#snippet mark(r: Row)}<Logo names={[r.app]} title={r.title} />{/snippet}
{#snippet stand(r: Row)}<Stand {...stands(r)} />{/snippet}

<Page of={[backups, gaps, apps, kept]} bind:find findLabel="Search apps">
  <Rows
    label="App"
    {parts}
    {mark}
    key={(r) => r.app}
    name={(r) => r.title}
    columns={[
      { label: "Newest", width: "w-28", from: "md", text: (r) => when(r.done[0]?.completedAt) },
      { label: "Kept", width: "w-14", from: "lg", end: true, text: (r) => String(r.done.length) },
      { label: "State", width: "w-44", cell: stand },
    ]}
    empty="No app found"
  />
  {#snippet panel()}
    {#if open}
      <Panel title={open.title}>
        {#snippet mark()}<Logo names={[open.app]} title={open.title} />{/snippet}
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="Kept for" text={kept.value && many(kept.value.retentionDays, "day")} />
        {#if open.gap?.message}<p class="px-1 pb-2 text-muted-foreground">{open.gap.message}</p>{/if}
        <Fact label="Newest" text={stamp(open.done[0]?.completedAt)} />
        <Fact label="Holds" text={open.done[0]?.holds?.map((h) => holdsWord[h]).join(", ")} />
        {#if open.done.length}
          <Part title="Goes back to" count={open.done.length}>
            {#each open.done as b}<Line text={stamp(b.completedAt)} more={beside(b.reason && b.reason !== "scheduled" && b.reason, b.keep && "kept for good")} />{/each}
          </Part>
        {/if}
      </Panel>
    {/if}
  {/snippet}
</Page>
