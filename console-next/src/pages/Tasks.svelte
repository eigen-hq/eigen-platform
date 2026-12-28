<script lang="ts">
  import TaskIcon from "phosphor-svelte/lib/ListChecksIcon";
  import { read } from "$lib/api/read.svelte";
  import { appTitle, byWhom, logoNames, plain, taskStands, taskTitle, type Task } from "$lib/say";
  import { holds, many, stamp, when } from "$lib/words";
  import { router } from "../shell/router.svelte";
  import Fact from "../parts/Fact.svelte";
  import Line from "../parts/Line.svelte";
  import Logo from "../parts/Logo.svelte";
  import Page from "../parts/Page.svelte";
  import Panel from "../parts/Panel.svelte";
  import Part from "../parts/Part.svelte";
  import Rows from "../parts/Rows.svelte";
  import Stand from "../parts/Stand.svelte";

  const tasks = read("/v0/tasks"), apps = read("/v0/apps"), users = read("/v0/users");
  let find = $state("");
  const all = $derived(tasks.value ?? []);
  const about = (t: Task) => (t.app ? appTitle(apps.value, t.app) : "The cell");
  const title = (t: Task) => taskTitle(t, about(t), users.value);
  const agent = (t: Task) => (t.agent ?? t.assignee.replace(/^cell-agent-/, "").split(".")[0]!) || undefined;
  const shown = $derived(all.filter((t) => holds(find, title(t), about(t))));
  const parts = $derived([
    { title: "Under way", items: shown.filter((t) => t.phase !== "Succeeded" && t.phase !== "Failed") },
    { title: "Ended", items: shown.filter((t) => t.phase === "Succeeded" || t.phase === "Failed") },
  ]);
  const open = $derived(all.find((t) => t.name === router.open));
  const secret = (t: Task) => t.withheld && !t.letter;
</script>

{#snippet mark(t: Task)}
  {@const a = apps.value?.find((x) => x.name === t.app)}
  {#if a}<Logo names={logoNames(a)} title={about(t)} />{:else if t.app}<Logo names={[t.app]} title={about(t)} />{:else}<TaskIcon class="size-5" />{/if}
{/snippet}
{#snippet stand(t: Task)}<Stand {...taskStands(t)} />{/snippet}

<Page of={[tasks, apps, users]} bind:find findLabel="Search tasks">
  <Rows
    label="Task"
    {parts}
    {mark}
    key={(t) => t.name}
    name={title}
    columns={[
      { label: "Asked by", width: "w-32", from: "lg", text: (t) => byWhom(users.value, t.requester) },
      { label: "Agent", width: "w-20", from: "xl", text: agent },
      { label: "When", width: "w-24", from: "md", text: (t) => when(t.createdAt) },
      { label: "State", width: "w-36", cell: stand },
    ]}
    empty={find ? "No task found" : "No tasks yet"}
    emptyText={find ? "Try another word." : "What agents work on shows up here."}
  />
  {#snippet panel()}
    {#if open}
      <Panel title={about(open)}>
        {#snippet mark()}{@render taskMark(open)}{/snippet}
        <p class="px-1 pt-1.5 pb-2 font-medium">{title(open)}</p>
        <Fact label="State">{@render stand(open)}</Fact>
        <Fact label="Asked by" text={byWhom(users.value, open.requester)} />
        <Fact label="Agent" text={agent(open)} />
        <Fact label="Started" text={stamp(open.startedAt)} />
        <Fact label="Ended" text={stamp(open.finishedAt)} />
        <Fact label="Work done" text={many(open.stepCount, "step")} />
        {#if open.result && !secret(open)}
          <Part title={open.phase === "WaitingForInput" ? "What it asks" : "What it says"}><p class="px-1 py-1.5 leading-5 whitespace-pre-wrap">{plain(open.result)}</p></Part>
        {/if}
        {#if open.todos.length}
          <Part title="What a person has to do" count={open.todos.length}>{#each open.todos as t}<p class="px-1 py-1.5">{t.title}<span class="block text-muted-foreground">{t.why}</span></p>{/each}</Part>
        {/if}
        {#if open.attachments?.length}
          <Part title="Files" count={open.attachments.length}>{#each open.attachments as f}<Line text={f.name} />{/each}</Part>
        {/if}
      </Panel>
    {/if}
  {/snippet}
</Page>

{#snippet taskMark(t: Task)}{@render mark(t)}{/snippet}
