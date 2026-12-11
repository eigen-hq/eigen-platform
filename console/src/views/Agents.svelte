<script lang="ts">
  // The agents of the cell: who they are and what they work on, the ask box,
  // and the work board (running tasks first, then finished ones). One task
  // opens as its own page under /agents/<task> (TaskView).
  import { api, must } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import type { Change } from "../lib/change";
  import { suggest } from "../lib/suggest";
  import { follow } from "../lib/live";
  import { coalesce, newest, STALE } from "../lib/newest";
  import { needsYou } from "../lib/rights";
  import { itemPath } from "../lib/route";
  import { agentFor, agentName, asksAgent, crew, task as line, taskState, type Task } from "../lib/task";
  import { plural } from "../lib/text";
  import { ago, stamp } from "../lib/time";
  import Button from "../lib/ui/Button.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import { agentIcon } from "../lib/ui/icons";
  import Logo from "../lib/ui/Logo.svelte";
  import Tag from "../lib/ui/Tag.svelte";
  import Tile from "../lib/ui/Tile.svelte";
  import WebAccess from "./WebAccess.svelte";
  import AgentDrawer from "./AgentDrawer.svelte";
  import Composer from "./Composer.svelte";
  import Memory from "./Memory.svelte";
  import TaskView from "./TaskView.svelte";
  import GuideHelp from "./GuideHelp.svelte";

  type App = components["schemas"]["App"];
  type Agent = components["schemas"]["Agent"];

  let { open, admin = false }: { open?: string; admin?: boolean } = $props();
  let tasks = $state<Task[] | null>(null);
  // The cell's agents (E-160), for admins; others see the fixed crew.
  let roster = $state<Agent[] | null>(null);
  let apps = $state<App[]>([]);
  let changes = $state<Change[]>([]);
  let titles = $state<Map<string, string>>(new Map());
  let failed = $state("");
  // The task page: the one task, loaded on its own.
  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));

  // What both pages need besides the tasks: apps (logos, titles) and the
  // changes (what a task proposed, and whether it still waits).
  async function context() {
    const [c, a, k] = await Promise.all([api.GET("/v0/changes"), api.GET("/v0/apps"), api.GET("/v0/catalog")]);
    const list = must(a);
    return {
      c: must(c),
      list,
      titles: new Map([...must(k).map((e) => [e.name, e.title] as const), ...list.map((x) => [x.name, x.title || x.name] as const)]),
    };
  }
  function keep(x: Awaited<ReturnType<typeof context>>) {
    changes = x.c;
    apps = x.list;
    titles = x.titles;
  }

  const listGuard = newest();
  async function loadList() {
    try {
      const answer = await listGuard(Promise.all([api.GET("/v0/tasks"), context(), api.GET("/v0/agents")]));
      if (answer === STALE) return;
      tasks = must(answer[0]);
      keep(answer[1]);
      roster = answer[2].response.status === 403 ? null : must(answer[2]);
      failed = "";
    } catch (e) {
      failed = msg(e);
    }
  }

  // The list follows the cell's events (E-106): any task or change that
  // moved reloads it at once (a burst counts once), and so does a stream
  // that is back, for what it missed. The slow poll is for a stream that
  // hangs.
  $effect(() => {
    if (open) return;
    // One reload at a time, one more after it for what came meanwhile.
    const reload = coalesce(loadList);
    const load = reload.run;
    load();
    const i = setInterval(load, 30000);
    let soon: ReturnType<typeof setTimeout> | undefined;
    const later = () => {
      clearTimeout(soon);
      soon = setTimeout(load, 300);
    };
    let opened = 0;
    const stop = follow(
      (signal) => api.GET("/v0/events", { parseAs: "stream", signal }),
      later,
      (up) => {
        if (up && opened++) later();
      },
      true,
    );
    return () => {
      clearInterval(i);
      clearTimeout(soon);
      reload.stop();
      stop();
    };
  });

  const title = (app: string) => titles.get(app) ?? app;
  const byName = $derived(new Map(apps.map((a) => [a.name, a])));
  const running = (x: Task) => x.phase === "Pending" || x.phase === "Running";
  // A child that asked its parent's agent is still that agent's work (E-170):
  // the task page reads its parent, the list the tasks it shows.
  const toAgent = (x: Task) => asksAgent(x, tasks ?? []);
  const busy = (x: Task) => running(x) || toAgent(x);
  // The agent asked the person and waits for the reply (E-99).
  const asking = (x: Task) => x.phase === "WaitingForInput" && !toAgent(x);
  const todo = (x: Task) => !x.replyClosed && needsYou(x);
  const newestFirst = (x: Task, y: Task) => y.createdAt.localeCompare(x.createdAt);
  let working = $derived((tasks ?? []).filter(busy).sort(newestFirst));
  // Questions first: they wait for you.
  let finished = $derived(
    (tasks ?? [])
      .filter((x) => !busy(x))
      .sort((x, y) => Number(asking(y) || todo(y)) - Number(asking(x) || todo(x)) || (y.finishedAt ?? y.createdAt).localeCompare(x.finishedAt ?? x.createdAt)),
  );
  let questions = $derived(finished.filter(asking).length);
  let left = $derived(finished.filter(todo).length);
  // The kinds an agent takes: an admin may have taken some away (E-224).
  const takes = (a: { kinds: string[]; withoutKinds?: string[] }) => a.kinds.filter((k) => !a.withoutKinds?.includes(k));
  const does = (a: { name: string; kinds: string[]; withoutKinds?: string[] }) => {
    const k = takes(a);
    if (!k.length) return "takes no tasks";
    return (k.length === a.kinds.length && crew.find((c) => c.name.toLowerCase() === a.name)?.does) || `takes ${k.join(", ")} tasks`;
  };
  // Each agent once: the cell's when the API lists them, else the fixed crew.
  const shown = $derived(
    roster
      ? roster.map((a) => ({
          id: a.name,
          name: a.name.charAt(0).toUpperCase() + a.name.slice(1),
          does: does(a),
          kinds: takes(a),
          paused: !!a.paused,
          most: a.maxTasks,
          model: a.model,
          asks: a.askFirst ?? [],
        }))
      : crew.map((c) => ({ ...c, id: c.name, paused: false, most: undefined, model: undefined, asks: [] as string[] })),
  );
  let pausing = $state("");
  // The agent an admin edits (E-201).
  let editing = $state("");
  const edited = $derived(roster?.find((a) => a.name === editing));
  async function pause(name: string, paused: boolean) {
    pausing = name;
    try {
      const a = must(await api.PATCH("/v0/agents/{name}", { params: { path: { name } }, body: { paused } }));
      roster = roster?.map((x) => (x.name === a.name ? a : x)) ?? null;
    } catch (e) {
      failed = msg(e);
    } finally {
      pausing = "";
    }
  }
  // A task named for or taken by an agent counts for it, another for each agent of its kind.
  const count = (c: { id: string; kinds: string[] }, live: boolean) =>
    (tasks ?? []).filter((x) => {
      const n = agentName(x);
      return (n ? n === c.id.toLowerCase() : c.kinds.includes(x.kind)) && busy(x) === live;
    }).length;
  const asker = (x: Task) => (x.requester.kind === "Operator" ? "the platform" : x.requester.kind === "Human" ? x.requester.name : `the ${x.requester.name} agent`);

  let lede = $derived(
    tasks
      ? `${working.length ? `${working.length === 1 ? "One task runs" : `${working.length} tasks run`} now` : "No agent is at work"}, ${plural(finished.length, "task")} finished.${questions ? ` ${questions === 1 ? "One question waits" : `${questions} questions wait`} for your reply.` : ""}${left ? ` ${left === 1 ? "One task needs" : `${left} tasks need`} you for something only a person can do.` : ""} What the cell can undo applies itself when an admin asked; the rest waits for approval.`
      : "",
  );

  // Suggestions for the ask box, from what the cell shows now.
  let suggestions = $derived(suggest({ apps, changes, tasks: tasks ?? [], title }));
</script>

{#if open}
  <TaskView name={open} {admin} />
{:else}
  {#if failed}<p class="fail" role="alert">{failed}</p>{/if}
  {#if tasks}
    <header class="page-head">
      <div>
        <h1>Agents</h1>
        <p>{lede}</p>
      </div>
      <GuideHelp slug="agents" here="/agents" {admin} />
    </header>

    <div class="composer"><Composer {suggestions} /></div>

    <section class="sec" aria-labelledby="h-crew">
      <div class="sec-head"><h2 id="h-crew">The crew</h2><span>{plural(shown.length, "agent")}</span></div>
      <ul class="crew">
        {#each shown as c (c.id)}
          {@const now = count(c, true)}
          <li class:paused={c.paused}>
            <Tile icon={agentIcon(c.name)} tone="agent" size={36} pulse={now > 0 && !c.paused} />
            <span class="cn"><strong>{c.name}{#if c.paused}<Tag>Paused</Tag>{/if}</strong><small>{c.paused ? "Its tasks wait until it works again" : c.does}{#if c.most && !c.paused}, up to {c.most} at once{/if}{#if c.model === "fast"}, on the fast model{:else if c.model}, on <span class="mono">{c.model}</span>{/if}{#if c.asks.length && !c.paused}, asks before {c.asks.map((k) => `${k}s`).join(" and ")}{/if}</small></span>
            <span class="nums">
              <span><span class="big">{now}</span>running</span>
              <span><span class="big">{count(c, false)}</span>done</span>
            </span>
            {#if roster}
              <span class="acts">
                <Button kind="plain" size="sm" aria-label="Edit {c.name}" onclick={() => (editing = c.id)}>Edit</Button>
                <Button kind="outline" size="sm" disabled={pausing === c.id} aria-label="{c.paused ? 'Resume' : 'Pause'} {c.name}" onclick={() => pause(c.id, !c.paused)}
                  >{c.paused ? "Resume" : "Pause"}</Button
                >
              </span>
            {/if}
          </li>
        {/each}
      </ul>
    </section>

    {#if roster}<WebAccess />{/if}

    {#if edited}
      <AgentDrawer
        agent={edited}
        title={edited.name.charAt(0).toUpperCase() + edited.name.slice(1)}
        appTitle={title}
        onclose={() => (editing = "")}
        onsaved={(a) => {
          roster = roster?.map((x) => (x.name === a.name ? a : x)) ?? null;
          // A load that read the roster before the save turns stale.
          void loadList();
        }}
      />
    {/if}

    <section class="sec" aria-labelledby="h-board">
      <div class="sec-head">
        <h2 id="h-board">Work board</h2>
        <span>{working.length} running, {finished.length} finished</span>
        <span class="end"><a href="/changes">All changes</a></span>
      </div>
      <ul class="list">
        {#each working as x (x.name)}
          {@const a = agentFor(x)}
          {@const last = x.lastStep}
          <li>
            <a class="task row" href={itemPath("/agents", x.name)}>
              <span class="who">
                <Tile icon={agentIcon(a.name)} tone="agent" size={30} pulse />
                <span><strong>{a.name} agent</strong><small class="shimmer">{taskState(x, toAgent(x)).label}</small></span>
              </span>
              <span class="what">
                {#if x.app}<Logo app={byName.get(x.app) ?? { name: x.app }} title={title(x.app)} busy />{:else}<Tile icon="cell" size={36} />{/if}
                <span class="txt">
                  <strong>{line(x, title(x.app))}</strong>
                  <small>Asked by {asker(x)} {ago(x.createdAt)}</small>
                  <span class="bar flow" aria-hidden="true"></span>
                  {#if last}<span class="last"><span class="mono">{stamp(last.at)}</span><span class="mono">{last.call}</span></span>{/if}
                </span>
              </span>
              <Icon name="right" size={14} stroke={2} />
            </a>
          </li>
        {/each}
        {#each finished as x (x.name)}
          {@const a = agentFor(x)}
          <li>
            <a class="done row" href={itemPath("/agents", x.name)}>
              <Tile icon={agentIcon(a.name)} tone="agent" size={26} />
              {#if x.app}<Logo app={byName.get(x.app) ?? { name: x.app }} title={title(x.app)} size={26} />{:else}<Tile icon="cell" size={26} />{/if}
              <span class="dt"><strong>{line(x, title(x.app))}</strong><small>{a.name} agent, asked by {asker(x)}</small></span>
              {#if x.stopped}<Tag>Stopped</Tag>{:else if x.phase === "Failed"}<Tag tone="warn">Could not finish</Tag>{:else if asking(x)}<Tag tone="agent">Asks you</Tag>{:else if todo(x)}<Tag tone="agent">Needs you</Tag>{:else}<Tag tone="ok">Done</Tag>{/if}
              <time class="mono" datetime={x.finishedAt ?? x.createdAt}>{ago(x.finishedAt ?? x.createdAt)}</time>
              <Icon name="right" size={14} stroke={2} />
            </a>
          </li>
        {/each}
        {#if !working.length && !finished.length}
          <li class="empty">No task yet. Hand one off above, or ask Ops about one app from its page.</li>
        {/if}
      </ul>
    </section>

    <Memory {tasks} {apps} {title} />
  {:else if !failed}
    <p class="empty plain">Reading the agents</p>
  {/if}
{/if}

<style>
  .composer {
    margin-top: 32px;
  }
  .empty.plain {
    padding: 0;
  }
  .crew {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(340px, 100%), 1fr));
    gap: 12px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .crew li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 14px;
    padding: 18px 20px;
    border-radius: var(--radius-panel);
    background: var(--color-surface-2);
    border: 1px solid var(--color-line);
  }
  .cn {
    flex: 1 1 150px;
    min-width: 0;
  }
  .acts {
    display: flex;
    gap: 6px;
    margin-left: auto;
  }
  .cn strong :global(.tag) {
    margin-left: 8px;
    vertical-align: 1px;
  }
  .crew li.paused :global(.tile) {
    opacity: 0.45;
  }
  .cn strong,
  .cn small,
  .task strong,
  .task small,
  .dt strong,
  .dt small {
    display: block;
  }
  .cn strong,
  .task strong,
  .dt strong {
    font-weight: 500;
  }
  .cn small,
  .dt small {
    font-size: 12.5px;
    color: var(--color-text);
  }
  .nums {
    flex: none;
    display: flex;
    gap: 20px;
    font-size: 12.5px;
    color: var(--color-text);
  }
  .nums > span {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
  }
  .big {
    font-size: 32px;
    line-height: 1.05;
    letter-spacing: -0.04em;
    font-variant-numeric: tabular-nums;
    color: var(--color-ink);
  }
  .task {
    display: grid;
    grid-template-columns: 200px minmax(0, 1fr) auto;
    align-items: start;
    gap: 24px;
    padding: 18px 22px 20px;
    color: var(--color-muted);
  }
  .task .who,
  .task .what {
    display: flex;
    align-items: center;
    gap: 11px;
    min-width: 0;
    color: var(--color-ink);
  }
  .task .what {
    align-items: flex-start;
    gap: 14px;
  }
  .task .who small {
    font-size: 12.5px;
  }
  .txt {
    flex: 1;
    min-width: 0;
  }
  .txt strong {
    font-size: 15px;
  }
  .txt small {
    margin-top: 2px;
    color: var(--color-text);
    font-size: 14px;
  }
  .bar {
    display: block;
    height: 4px;
    margin-top: 14px;
    border-radius: 2px;
  }
  .last {
    display: flex;
    gap: 10px;
    margin-top: 8px;
    font-size: 12.5px;
    color: var(--color-muted);
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .last .mono:first-child {
    flex: none;
    color: var(--color-agent-ink);
  }
  a.done {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 12px 22px;
    color: var(--color-muted);
  }
  .dt {
    flex: 1;
    min-width: 0;
    color: var(--color-ink);
  }
  .dt strong {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  a.done time {
    flex: none;
    font-size: 12px;
  }

  @media (max-width: 860px) {
    .task {
      grid-template-columns: minmax(0, 1fr);
      gap: 14px;
    }
    .task > :global(svg) {
      display: none;
    }
    a.done time {
      display: none;
    }
  }
  @media (max-width: 720px) {
    /* The board: the title wraps instead of being cut. */
    a.done {
      align-items: flex-start;
      padding: 12px 16px;
    }
    .dt strong {
      white-space: normal;
      overflow-wrap: anywhere;
    }
    .task {
      padding: 16px;
    }
    .last {
      min-width: 0;
    }
  }
</style>
