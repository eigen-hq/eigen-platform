<script lang="ts">
  import PlaceIcon from "phosphor-svelte/lib/ArchiveIcon";
  import { read } from "$lib/api/read.svelte";
  import { personName } from "$lib/say";
  import { size, stamp, when } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { router } from "../shell/router.svelte";
  import DeleteIcon from "phosphor-svelte/lib/TrashIcon";
  import { carry, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { ask } from "../shell/asked.svelte";
  import Tool from "../parts/Tool.svelte";
  import Fact from "../parts/Fact.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Raw from "../parts/Raw.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";

  type Row = { key: string; name: string; role: string; where: string; at?: string; bytes?: number; stands: Standing; since?: string; by?: string; raw?: string };
  const target = read("/v0/backup-target"), users = read("/v0/users");
  const rows = $derived.by((): Row[] => {
    const t = target.value;
    if (!t?.configured) return [];
    const last = t.recheck ?? t.check;
    return [
      {
        key: "first",
        name: "Main place",
        role: "Every backup goes here first",
        where: t.where ?? "",
        at: last?.at,
        by: t.check?.by,
        stands: last?.state === "failed" ? { say: "Not reachable", tone: "bad" } : { say: "Works" },
        raw: last?.state === "failed" ? last.message : undefined,
      },
      ...(t.places ?? []).map((p): Row => ({
        key: p.name,
        name: p.title ?? p.name,
        role: p.local ? "A copy of every backup, in your own network" : "A copy of every backup",
        where: p.where,
        at: p.copy?.copied,
        bytes: p.copy?.bytes,
        since: p.added,
        by: p.by,
        stands: p.copy?.state === "failed" ? { say: "Last copy failed", tone: "bad" } : p.late ? { say: "Behind", tone: "look" } : p.copy?.state === "copying" ? { say: "Copying" } : { say: "Works" },
        raw: p.copy?.message,
      })),
    ];
  });
  const me = read("/v0/whoami");
  const remove = (at: HTMLElement) => {
    const { key, name } = open!;
    ask(at, { title: `Send no backups to ${name} any more?`, text: "What lies there stays there, and only you can delete it. New backups lie in the main place alone, or in the other ones you have.", yes: "Send nothing there", bad: true, does: () => carry(() => send("delete", "/v0/backup-places/{name}", { at: { name: key } })) });
  };
  const open = $derived(rows.find((r) => r.key === router.open));
</script>

{#snippet mark(_: Row)}<PlaceIcon class="size-5" />{/snippet}
{#snippet stand(r: Row)}<Stand {...r.stands} />{/snippet}

<Page of={[target, users]}>
  <Rows
    label="Name"
    parts={[{ items: rows }]}
    {mark}
    key={(r) => r.key}
    name={(r) => r.name}
    columns={[
      { label: "What lies there", width: "w-80", from: "lg", text: (r) => r.role },
      { label: "Last done", width: "w-28", from: "md", text: (r) => when(r.at) },
      { label: "State", width: "w-36", cell: stand },
    ]}
    empty="Backups have no place yet"
    emptyText="Until they have one, nothing is backed up."
  />
  {#snippet panel()}
    {#if open}
      <Panel title={open.name}>
        {#snippet mark()}<PlaceIcon class="size-5" />{/snippet}
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="Holds" text={open.role} />
        <Fact label="Last done" text={stamp(open.at)} />
        <Fact label="Size" text={open.bytes ? size(open.bytes) : undefined} />
        <Fact label="Here since" text={stamp(open.since)} />
        <Fact label="Set up by" text={open.by ? personName(users.value, open.by) : undefined} />
        <Raw text={[open.where, open.raw].filter(Boolean).join("\n\n")} />
        {#snippet foot()}{#if open.key !== "first" && admin(me.value)}<Tool label="Send nothing there any more" icon={DeleteIcon} bad does={remove} />{/if}{/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>
