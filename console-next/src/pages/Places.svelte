<script lang="ts">
  // Where the backups lie: the main place, and those that hold a copy. One that was
  // asked for is tried first, and stands here with how that went.
  import PlaceIcon from "phosphor-svelte/lib/ArchiveIcon";
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import MoveIcon from "phosphor-svelte/lib/ArrowsLeftRightIcon";
  import { kindOf } from "$lib/backup";
  import { read, until } from "$lib/api/read.svelte";
  import { personName } from "$lib/say";
  import { size, stamp, when } from "$lib/words";
  import type { Standing } from "../parts/Stand.svelte";
  import { go, opened, router } from "../shell/router.svelte";
  import DeleteIcon from "phosphor-svelte/lib/TrashIcon";
  import { carry, make, save, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { ask } from "../shell/asked.svelte";
  import Tool from "../parts/Tool.svelte";
  import Fact from "../parts/Fact.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Go from "../parts/Go.svelte";
  import More from "../parts/More.svelte";
  import Notice from "../parts/Notice.svelte";
  import Choose from "./places/Choose.svelte";
  import Raw from "../parts/Raw.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";

  type Row = { key: string; name: string; role: string; where: string; at?: string; bytes?: number; stands: Standing; since?: string; by?: string; raw?: string; /** It was asked for, and is none yet. */ tried?: "here" | "failed" };
  const target = read("/v0/backup-target"), users = read("/v0/users");
  const rows = $derived.by((): Row[] => {
    const t = target.value;
    if (!t) return [];
    // The last one asked for, as long as it did not become one.
    const tries = ([["trying", t.check], ["trying-more", t.placeCheck]] as const).flatMap(([key, c]): Row[] =>
      !c || c.state === "passed" || (key === "trying" ? c.target === t.where : t.places?.some((p) => p.name === c.place))
        ? []
        : [{ key, name: key === "trying" ? "New main place" : "One more place", role: c.state === "checking" ? "Nothing yet, it is being tried" : "Nothing, it did not work", where: c.target, at: c.at, by: c.by, stands: c.state === "checking" ? { say: "Being tried" } : { say: "Did not work", tone: "look" }, raw: c.message, tried: c.state === "checking" ? "here" : "failed" }],
    );
    if (!t.configured) return tries;
    // How a place that was asked for went says nothing about this one.
    const last = t.recheck ?? (t.check?.target === t.where ? t.check : undefined);
    return [
      ...tries,
      {
        key: "first",
        name: "Main place",
        role: "Every backup goes here first",
        where: t.where ?? "",
        at: last?.at,
        by: t.check?.target === t.where ? t.check?.by : undefined,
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
  const may = $derived(admin(me.value));
  const busy = $derived(!!target.value && [target.value.check, target.value.placeCheck].some((c) => c?.state === "checking"));
  until(target, () => busy || !!target.value?.places?.some((p) => p.copy?.state === "copying"));
  // What was tried and works stands open as what it is now.
  $effect(() => {
    const t = target.value;
    if (router.open === "trying" && t?.check?.state === "passed") go(opened("first"));
    if (router.open === "trying-more" && t?.placeCheck?.state === "passed" && t.placeCheck.place) go(opened(t.placeCheck.place));
  });
  let choose = $state<Choose>();
  const begin = (at: HTMLElement, more: boolean) => choose?.begin(at, target.value!, more);
  /** The one page that brings everything back when the machines are gone. */
  const sheet = () => make(() => save("/v0/emergency-sheet", "emergency-sheet.html"));
</script>

{#snippet mark(_: Row)}<PlaceIcon class="size-5" />{/snippet}
{#snippet stand(r: Row)}<Stand {...r.stands} />{/snippet}

{#snippet tools()}
  <More
    label="Add"
    icon={AddIcon}
    deeds={target.value?.configured
      ? [{ label: "One more place", icon: PlaceIcon, does: (at) => begin(at, true) }, { label: "Move the backups", icon: MoveIcon, does: (at) => begin(at, false) }]
      : [{ label: "The main place", icon: PlaceIcon, does: (at) => begin(at, false) }]}
  />
{/snippet}

<Choose bind:this={choose} />
<Page of={[me, target, users]} tools={may && target.value && !busy ? tools : undefined}>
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
        {#if open.tried === "here"}
          <Notice title="It is being tried" text="A small file is written there and deleted again. That takes two minutes at most." />
        {:else if open.tried}
          <Notice title="It did not work there" text={target.value?.configured ? "Nothing changed: backups go where they went before." : "Backups have no place yet."}>{#if may}<Go does={(at) => begin(at, open.key === "trying-more")}>Try again</Go>{/if}</Notice>
        {:else if open.key === "first" && target.value?.sheet && !target.value.sheet.current && may}
          <Notice title={target.value.sheet.at ? "Your emergency sheet leads to the old backups" : "You have no emergency sheet yet"} text="If the server is ever gone, this one page brings back everyone, every app and all data. Keep it outside, such as in a safe: whoever has it can read all your backups."><Go does={sheet}>Save the sheet</Go></Notice>
        {/if}
        <Fact label="State">{@render stand(open)}</Fact>
        {#if open.key === "first" && target.value}<Fact label="Kind" text={kindOf(target.value)} />{/if}
        <Fact label="Holds" text={open.role} />
        <Fact label={open.tried ? "Asked for" : "Last done"} text={stamp(open.at)} />
        <Fact label="Size" text={open.bytes ? size(open.bytes) : undefined} />
        <Fact label="Here since" text={stamp(open.since)} />
        <Fact label="Set up by" text={open.by ? personName(users.value, open.by) : undefined} />
        <Raw text={[open.where, open.raw, open.key === "first" && target.value?.hostKeys?.join("\n")].filter(Boolean).join("\n\n")} />
        {#snippet foot()}{#if open.key === "first" && may && !busy}<Tool label="Move the backups" icon={MoveIcon} does={(at) => begin(at, false)} />{:else if !open.tried && open.key !== "first" && may}<Tool label="Send nothing there any more" icon={DeleteIcon} bad does={remove} />{/if}{/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>
