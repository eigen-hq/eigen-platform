<script lang="ts">
  import { read } from "$lib/api/read.svelte";
  import { appTitle, byWhom, changeStands, changeTitle, logoNames, type Change } from "$lib/say";
  import { holds, stamp, when } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import UndoIcon from "phosphor-svelte/lib/ArrowCounterClockwiseIcon";
  import { carry, said, send } from "$lib/api/write";
  import { admin } from "$lib/rights";
  import { ask } from "../shell/asked.svelte";
  import Decide from "../parts/Decide.svelte";
  import Part from "../parts/Part.svelte";
  import ToApp from "../parts/ToApp.svelte";
  import Tool from "../parts/Tool.svelte";
  import Fact from "../parts/Fact.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Raw from "../parts/Raw.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";

  const changes = read("/v0/changes"), apps = read("/v0/apps"), users = read("/v0/users"), me = read("/v0/whoami");
  let find = $state("");
  const all = $derived(changes.value ?? []);
  const app = (c: Change) => appTitle(apps.value, c.app);
  const title = (c: Change) => changeTitle(c, app(c));
  const shown = $derived(all.filter((c) => holds(find, title(c), app(c))));
  const waits = (c: Change) => c.phase === "WaitingForApproval";
  const parts = $derived([
    { title: "Waits for a yes", items: shown.filter(waits) },
    { title: "Before", items: shown.filter((c) => !waits(c)).sort((a, b) => b.createdAt.localeCompare(a.createdAt)) },
  ]);
  const open = $derived(all.find((c) => c.name === router.open));
  const undoable = (c: Change) => admin(me.value) && ["update", "restore"].includes(c.action) && c.phase === "Succeeded" && apps.value?.some((a) => a.name === c.app);
  const undo = (at: HTMLElement, c: Change) =>
    ask(at, { title: "Undo this?", text: `${app(c)} goes back to how it was before. It is backed up first.`, yes: "Undo it", does: () => carry(() => said(send("post", "/v0/changes/{name}/undo", { at: { name: c.name } }))) });
  const risks = { low: "Low", medium: "Medium", high: "High" };
</script>

{#snippet mark(c: Change)}
  {@const a = apps.value?.find((x) => x.name === c.app)}
  <Logo names={a ? logoNames(a) : [c.app]} title={app(c)} />
{/snippet}
{#snippet stand(c: Change)}<Stand {...changeStands(c)} />{/snippet}

<Page of={[changes, apps, users]} bind:find findLabel="Search changes">
  <Rows
    label="What changed"
    {parts}
    {mark}
    key={(c) => c.name}
    name={title}
    columns={[
      { label: "By", width: "w-32", from: "lg", text: (c) => byWhom(users.value, c.requester) },
      { label: "When", width: "w-24", from: "md", text: (c) => when(c.createdAt) },
      { label: "State", width: "w-32", cell: stand },
    ]}
    empty={find ? "No change found" : "Nothing changed yet"}
  />
  {#snippet panel()}
    {#if open}
      <Panel title={title(open)}>
        {#snippet mark()}{@render changeMark(open)}{/snippet}
        {#key open.name}<Decide c={open} title={title(open)} />{/key}
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="App" text={app(open)} />
        <Fact label="By" text={byWhom(users.value, open.requester)} />
        <Fact label="Risk" text={risks[open.risk]} />
        <Fact label="Since" text={stamp(open.createdAt)} />
        <Fact label="Ended" text={stamp(open.finishedAt)} />
        {#if open.askedFor}<Part title="What was asked for"><p class="px-1 py-1.5">{open.askedFor}</p></Part>{/if}
        <Raw text={[open.reason, open.message].filter(Boolean).join("\n\n")} />
        {#snippet foot()}
          <ToApp apps={apps.value} app={open.app} />
          {#if undoable(open)}<Tool label="Undo it" icon={UndoIcon} does={(at) => undo(at, open)} />{/if}
        {/snippet}
      </Panel>
    {/if}
  {/snippet}
</Page>

{#snippet changeMark(c: Change)}{@render mark(c)}{/snippet}
