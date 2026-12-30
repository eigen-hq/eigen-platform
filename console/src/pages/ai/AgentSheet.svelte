<script lang="ts">
  // One agent's room (E-201, E-577): who it is, its week with its hours and
  // what went wrong, what it may do by itself, what it learned from the
  // admins (E-557), the rights it was given when it asked (E-462), and its
  // finer settings one click deeper.
  import { fastModel, modelLogo } from "../../lib/aimodels";
  import { api, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import type { Change } from "../../lib/change";
  import { mark } from "../../lib/logos";
  import { itemPath } from "../../lib/route";
  import { rightDoes } from "../../lib/rights";
  import { Word } from "../../lib/soul";
  import { task as line, type Task } from "../../lib/task";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import { oops, thisWeek, week as daysOf } from "../../lib/weeklog";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Glance from "../../ds/page/Glance.svelte";
  import Opens from "../../ds/page/Opens.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import WeekGrid from "../../ds/viz/WeekGrid.svelte";
  import Learn from "../me/Learn.svelte";
  import { learning } from "../me/learning.svelte";
  import AgentForm from "./AgentForm.svelte";
  import { bare } from "./askers";
  import Powers from "./Powers.svelte";
  import { failed as missed, inWeek, isOf, mode, POWERS, when } from "./team";
  import { cap, keepEscape, pretty } from "./words";
  import Notice from "../../lib/ui/Notice.svelte";
  import { byWhom } from "../../lib/who";

  type Agent = components["schemas"]["Agent"];
  let {
    agent,
    status,
    tasks,
    asks,
    changes,
    appTitle,
    onclose,
    onsaved,
  }: { agent: Agent; status: { word: string; tone: string }; tasks: Task[]; /** What it waits for the person with: the one thing to press here. */ asks: Task[]; changes: Change[]; appTitle: (app: string) => string; onclose: () => void; onsaved: (a: Agent) => void } = $props();
  const title = $derived(`${cap(agent.name)} agent`);

  // Its week: how many it finished each day; a day narrows the list to it.
  const mine = $derived(tasks.filter((x) => isOf(agent, x) && x.finishedAt && inWeek(x.finishedAt)).sort((a, b) => when(b).localeCompare(when(a))));
  const done = $derived(mine.filter((x) => x.phase === "Succeeded").length);
  const bad = $derived(mine.filter(missed).length);
  let picked = $state("");
  const clock = $derived(daysOf(mine.map((x) => ({ createdAt: when(x), x }))));
  const onDay = $derived(picked ? mine.filter((x) => new Date(when(x)).toDateString() === picked) : []);
  const slips = $derived(thisWeek(changes.filter((c) => c.requester.kind === "Agent" && c.requester.name === agent.name)).flatMap((c) => { const o = oops(c, changes, tasks, appTitle(c.app)); return o ? [{ c, o }] : []; }));

  // The cell's usual and fast model (E-485), by what answers each now.
  let models = $state<components["schemas"]["Models"] | null>(null);
  $effect(() => {
    api
      .GET("/v0/models")
      .then((m) => (models = must(m)))
      .catch((e: unknown) => console.error("the models did not load; the names are left out", e));
  });
  const model = $derived(agent.model === "fast" ? (models ? fastModel(models) : "") : agent.model || (models?.model ?? ""));
  const toolsOn = $derived(agent.allTools ? agent.allTools.filter((t) => !agent.withoutTools?.includes(t)).length : 0);
  const lessons = $derived((learning.offers ?? []).filter((o) => o.agent === agent.name));

  const powersOf = $derived(POWERS.map((p) => mode(agent, p)).filter(Boolean));
  const may = $derived(`${powersOf.filter((m) => m === "alone").length} by itself, ${powersOf.filter((m) => m === "asks").length} ask you`);

  let shown = $state("");

  let editing = $state(false);
  let saved = $state("");
  let failed = $state<{ error: unknown; doing: string; retry: () => void } | null>(null);
  let busy = $state(false);
  async function run(doing: string, retry: () => void, step: () => Promise<void>) {
    busy = true;
    failed = null;
    saved = "";
    try {
      await step();
    } catch (error) {
      failed = { error, doing, retry };
    } finally {
      busy = false;
    }
  }
  // Pause and resume: its tasks wait for another agent meanwhile.
  const pause = () =>
    run(`${agent.paused ? "resuming" : "pausing"} the ${title}`, pause, async () => {
      onsaved(must(await api.PATCH("/v0/agents/{name}", { params: { path: { name: agent.name } }, body: { paused: !agent.paused } })));
    });
  // What it was given for good when it asked (E-462): taken back at once.
  const rights = $derived(agent.rights ?? []);
  const takeBack = (r: { tool: string; app: string }) =>
    run(`revoking a right of the ${title}`, () => takeBack(r), async () => {
      const a = must(await api.DELETE("/v0/agents/{name}/rights/{tool}", { params: { path: { name: agent.name, tool: r.tool }, query: r.app ? { app: r.app } : {} } }));
      saved = `Undone: ${rightDoes(r, appTitle)}. Its next call is refused, also in a running task.`;
      onsaved(a);
    });
</script>

{#snippet lead()}<Mascot mood={agent.paused ? "neutral" : "hello"} size={40} />{/snippet}

{#snippet powers()}<Powers agents={[agent]} {onsaved} />{/snippet}

{#snippet learned()}<div class="col">{#each lessons as o (o.agent + o.kind)}<Learn offer={o} />{/each}</div>{/snippet}

{#snippet given()}
  {#each rights as r (`${r.tool}/${r.app}`)}
    <Row icon="key" title={rightDoes(r, appTitle)} note="By {byWhom(r.by)}, {ago(r.at)}">
      {#snippet trail()}<button class="b" disabled={busy} onclick={() => takeBack(r)}>Revoke</button>{/snippet}
    </Row>
  {/each}
{/snippet}

{#snippet waiting()}
  {#each asks as x (x.name)}<a class="slip" href="/agents/{encodeURIComponent(x.name)}"><b>{line(x, appTitle(x.app), false)}</b></a>{/each}
{/snippet}

{#snippet mistakes()}
  {#each slips as { c, o } (c.name)}
    <a class="slip" href={itemPath("/changes", c.name)}><b>{o.says}.</b>{#if o.note}<small>{o.note}</small>{/if}</a>
  {/each}
{/snippet}

{#snippet work()}
  {#if editing}
    <AgentForm
      {agent}
      {models}
      onclose={() => (editing = false)}
      onsaved={(a) => {
        editing = false;
        saved = "Saved. It counts from my next step on.";
        onsaved(a);
      }}
    />
  {:else}
    <div class="how">
      <div class="md">{#if model}<AppIcon title={pretty(model)} mark={mark(modelLogo(bare(model)))} size={36} />{/if}<span>{agent.model === "fast" ? "Fast model" : agent.model ? "Its own model" : "Usual model"}</span><b>{model ? pretty(model) : "Not set"}</b></div>
      <div><span>Tasks at once</span><b>{agent.maxTasks ?? 3}</b></div>
      <div><span>Tools</span><b>{agent.allTools?.length ? `${toolsOn} of ${agent.allTools.length}` : "None"}</b>{#if agent.allTools?.length}<Bar pct={(toolsOn / agent.allTools.length) * 100} label="{toolsOn} of {agent.allTools.length} tools on" />{/if}</div>
      {#if agent.instructions.trim()}<div class="full"><span>Told in every task</span><b>{agent.instructions.trim()}</b></div>{/if}
    </div>
    <div class="chg"><button type="button" class="b" onclick={() => ((editing = true), (saved = ""))}>Change</button>{#if !agent.paused}<button type="button" class="b" disabled={busy} onclick={pause}>Pause</button>{/if}</div>
  {/if}
{/snippet}

<Sheet {title} icon="robot" {lead} mid {onclose}>
  <div {@attach keepEscape}>
    <Glance says={agent.paused ? "Paused. Its tasks wait for another agent." : `${mine.length ? `${Word(done)} done this week${bad ? `, ${bad} not finished` : ""}` : "Nothing finished this week"}.`}>
      {#snippet pic()}
        {#if mine.length}<div class="wk"><WeekGrid cols={clock} rows={[{ key: "tasks", icon: "check", name: "Tasks", cells: clock.map((d) => ({ n: d.items.length, bad: d.items.filter((i) => missed(i.x)).length })) }]} col={picked} onpick={(_, c) => (picked = c)} label="What it finished, by day" /></div>{/if}
        {#if picked}
          <ul class="day">{#each onDay as x (x.name)}<li><a href="/agents/{encodeURIComponent(x.name)}">{line(x, appTitle(x.app))}</a><time class:warn={missed(x)}>{missed(x) ? "Could not finish" : ago(when(x))}</time></li>{:else}<li class="small">Nothing that day.</li>{/each}</ul>
        {/if}
      {/snippet}
      {#snippet acts()}
        {#if agent.paused}<button class="b p" disabled={busy} onclick={pause}>Resume</button>
        {:else if asks.length === 1}<a class="b p" href="/agents/{encodeURIComponent(asks[0]!.name)}">See its question</a>
        {:else if asks.length && shown !== "asks"}<button class="b p" onclick={() => (shown = "asks")}>See {asks.length} questions</button>
        {:else if !asks.length}<span class="zs {status.tone}"><i></i>{status.word}</span>{/if}
      {/snippet}
      {#if failed}<Failure error={failed.error} doing={failed.doing} onretry={failed.retry} />{/if}
      {#if saved}<Notice>{saved}</Notice>{/if}
      <Opens
        bind:open={shown}
        lines={[
          asks.length > 1 && { key: "asks", icon: "chat", name: "Waits for you", is: plural(asks.length, "question"), body: waiting },
          { key: "may", icon: "shield", name: "What I may do", is: may, body: powers },
          !!slips.length && { key: "slips", icon: "undo", name: "What went wrong", is: plural(slips.length, "mistake"), body: mistakes },
          !!lessons.length && { key: "learned", icon: "spark", name: "Learned from you", is: plural(lessons.length, "suggestion"), body: learned },
          !!rights.length && { key: "given", icon: "key", name: "Given when it asked", is: plural(rights.length, "right"), body: given },
          { key: "work", icon: "sliders", name: "How I work", is: model ? pretty(model) : "Model not set", body: work },
        ]}
      />
    </Glance>
  </div>
</Sheet>

<style>
  .wk {
    container: sec / inline-size;
  }
  .zs {
    align-self: center;
    margin-right: auto;
  }
  .day {
    margin: var(--s3) 0 0;
    padding: 4px 16px;
    list-style: none;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .day li {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    padding: 8px 0;
    font-size: var(--t-sm);
  }
  .day li + li {
    border-top: 1px solid var(--hl);
  }
  .day a:hover {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  time {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  time.warn {
    color: var(--warn-ink);
  }
  .slip {
    display: block;
    padding: 8px 0;
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  .slip + .slip {
    border-top: 1px solid var(--hl);
  }
  .slip:hover b {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .slip b {
    display: block;
    font-weight: 600;
  }
  .slip small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .col {
    display: grid;
    gap: 8px;
  }
  .how {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 8px;
  }
  .how div {
    display: grid;
    gap: 4px;
    align-content: start;
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .how .full {
    grid-column: 1 / -1;
  }
  .how span {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .how b {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.4;
    overflow-wrap: anywhere;
    white-space: pre-line;
  }
  .how .md {
    grid-template-columns: 36px minmax(0, 1fr);
    gap: 0 12px;
    align-content: center;
  }
  .md > :global(:first-child) {
    grid-row: 1 / 3;
    align-self: center;
  }
  .chg {
    display: flex;
    gap: 8px;
    margin-top: var(--s3);
  }
  @container sec (max-width: 520px) {
    .how {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
