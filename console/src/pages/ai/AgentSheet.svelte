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
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Bar from "../../ds/viz/Bar.svelte";
  import Points from "../../ds/viz/Points.svelte";
  import WeekClock from "../../ds/viz/WeekClock.svelte";
  import Learn from "../me/Learn.svelte";
  import { learning } from "../me/learning.svelte";
  import AgentForm from "./AgentForm.svelte";
  import { bare } from "./askers";
  import Powers from "./Powers.svelte";
  import { failed as missed, inWeek, isOf, job, signs, when } from "./team";
  import { cap, keepEscape, pretty } from "./words";
  import Notice from "../../lib/ui/Notice.svelte";
  import { byWhom } from "../../lib/who";

  type Agent = components["schemas"]["Agent"];
  let {
    agent,
    status,
    tasks,
    changes,
    appTitle,
    onclose,
    onsaved,
  }: { agent: Agent; status: { word: string; tone: string }; tasks: Task[]; changes: Change[]; appTitle: (app: string) => string; onclose: () => void; onsaved: (a: Agent) => void } = $props();
  const title = $derived(`${cap(agent.name)} agent`);

  // Its week: each finished task at its hour; a day narrows the list to it.
  const mine = $derived(tasks.filter((x) => isOf(agent, x) && x.finishedAt && inWeek(x.finishedAt)).sort((a, b) => when(b).localeCompare(when(a))));
  const done = $derived(mine.filter((x) => x.phase === "Succeeded").length);
  const bad = $derived(mine.filter(missed).length);
  let picked = $state("");
  const clock = $derived(daysOf(mine.map((x) => ({ createdAt: when(x), requester: { kind: "Agent" }, x })), () => true, (m) => line(m.x, appTitle(m.x.app))));
  const onDay = $derived(picked ? mine.filter((x) => new Date(when(x)).toDateString() === picked) : []);
  const slips = $derived(thisWeek(changes.filter((c) => c.requester.kind === "Agent" && c.requester.name === agent.name)).flatMap((c) => { const o = oops(c, changes, tasks, appTitle(c.app)); return o ? [{ c, o }] : []; }));
  let allSlips = $state(false);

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
    run(`taking a right back from the ${title}`, () => takeBack(r), async () => {
      const a = must(await api.DELETE("/v0/agents/{name}/rights/{tool}", { params: { path: { name: agent.name, tool: r.tool }, query: r.app ? { app: r.app } : {} } }));
      saved = `Taken back: ${rightDoes(r, appTitle)}. Its next call is refused, also in a running task.`;
      onsaved(a);
    });
</script>

{#snippet lead()}<Mascot mood={agent.paused ? "neutral" : "hello"} size={40} />{/snippet}

<Sheet {title} icon="robot" {lead} wide {onclose}>
  <div {@attach keepEscape}>
    <div class="ap-h">
      <div class="ap-s">
        <ul class="signs" aria-label={job(agent)}>{#each signs(agent) as k (k.word)}<li><Icon name={k.icon} size={14} />{k.word}</li>{:else}<li>No new work</li>{/each}</ul>
        <span class="ap-z"><span class="zs {status.tone}"><i></i>{status.word}</span></span>
      </div>
      <span class="ap-a"><button class="b" disabled={busy} onclick={pause}>{agent.paused ? "Resume" : "Pause"}</button></span>
    </div>
    {#if agent.paused}<p class="sh-p">Its tasks wait for another agent.</p>{/if}
    {#if failed}<Failure error={failed.error} doing={failed.doing} onretry={failed.retry} />{/if}
    {#if saved}<Notice>{saved}</Notice>{/if}

    <section>
      <h3>{mine.length ? `${Word(done)} done this week${bad ? `, ${bad} not finished` : ""}` : "Nothing finished this week"}</h3>
      {#if mine.length}<div class="clock"><WeekClock days={clock} {picked} onpick={(k) => (picked = k)} unit="task" /></div>{/if}
      {#if picked}
        <ul class="day">{#each onDay as x (x.name)}<li><a href="/agents/{encodeURIComponent(x.name)}">{line(x, appTitle(x.app))}</a><time class:warn={missed(x)}>{missed(x) ? "Could not finish" : ago(when(x))}</time></li>{:else}<li class="small">Nothing that day.</li>{/each}</ul>
      {/if}
      {#each allSlips ? slips : slips.slice(0, 1) as { c, o } (c.name)}
        <a class="slip" href={itemPath("/changes", c.name)}><Mascot mood="sorry" size={28} /><span><b>{o.says}.</b>{#if o.note}<small>{o.note}</small>{/if}</span></a>
      {/each}
      {#if slips.length > 1}<button type="button" class="lk sm" onclick={() => (allSlips = !allSlips)}>{allSlips ? "Show one" : `${plural(slips.length - 1, "more mistake")} ›`}</button>{/if}
    </section>

    <section>
      <h3>What I may do</h3>
      <Powers agents={[agent]} {onsaved} />
    </section>

    {#if lessons.length}
      <section>
        <h3>Learned from you</h3>
        <div class="col">{#each lessons as o (o.agent + o.kind)}<Learn offer={o} />{/each}</div>
      </section>
    {/if}

    {#if rights.length}
      <section>
        <h3>Given when it asked</h3>
        <div class="pcard">
          {#each rights as r (`${r.tool}/${r.app}`)}
            <Row icon="key" title={rightDoes(r, appTitle)} note="By {byWhom(r.by)}, {ago(r.at)}">
              {#snippet trail()}<button class="b" disabled={busy} onclick={() => takeBack(r)}>Take back</button>{/snippet}
            </Row>
          {/each}
        </div>
      </section>
    {/if}

    <section>
      <h3>How I work</h3>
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
          <div class="md">{#if model}<AppIcon title={pretty(model)} mark={mark(modelLogo(bare(model)))} size={36} />{/if}<span>{agent.model === "fast" ? "Fast brain" : agent.model ? "Its own brain" : "Usual brain"}</span><b>{model ? pretty(model) : "Not set"}</b></div>
          <div><span>Tasks at once</span><b class="at"><i>{agent.maxTasks ?? 3}</i><span class="pt" style:width="{Math.min(agent.maxTasks ?? 3, 10) * 15}px"><Points of={Array.from({ length: Math.min(agent.maxTasks ?? 3, 10) }, () => 1)} on={99} height={14} /></span></b></div>
          <div><span>Tools</span><b>{agent.allTools?.length ? `${toolsOn} of ${agent.allTools.length}` : "None"}</b>{#if agent.allTools?.length}<Bar pct={(toolsOn / agent.allTools.length) * 100} label="{toolsOn} of {agent.allTools.length} tools on" />{/if}</div>
          <div class="full"><span>Told in every task</span><b>{agent.instructions.trim() || "Nothing yet"}</b></div>
        </div>
        <button type="button" class="b chg" onclick={() => ((editing = true), (saved = ""))}>Change</button>
      {/if}
    </section>
  </div>
</Sheet>

<style>
  section {
    padding: var(--s5) 0 0;
    container: sec / inline-size;
  }
  h3 {
    margin: 0 0 var(--s3);
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .signs {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    margin: 0 0 6px;
    padding: 0;
    list-style: none;
  }
  .signs li {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    height: 28px;
    padding: 0 11px 0 9px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .clock :global(.wkp) {
    margin-top: 0;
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
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr);
    gap: 12px;
    margin-top: var(--s3);
    padding: 12px 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  .slip:hover {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .slip b {
    display: block;
    font-weight: 600;
  }
  .slip small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .sm {
    margin-top: 8px;
    font-size: var(--t-sm);
  }
  section :global(.pw .seg2) {
    padding: 4px;
    font-size: var(--t-cap);
  }
  section :global(.pw .seg2 button) {
    padding: 4px 12px;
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
  .at {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  .at i {
    margin-right: 6px;
    font-style: normal;
  }
  .chg {
    margin-top: var(--s3);
  }
  @container sec (max-width: 520px) {
    .how {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
