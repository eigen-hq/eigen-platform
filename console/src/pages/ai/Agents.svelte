<script lang="ts">
  // Agents (E-552): what the agents do right now, each agent with its mood
  // and its work, what waits for you, their tasks as rows that open the
  // task, and the web and memory they work with. An agent opens to its
  // rights and settings; its notes live in Settings.
  import { api, ApiError, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { follow } from "../../lib/live";
  import { logoKeys, mark } from "../../lib/logos";
  import { coalesce } from "../../lib/newest";
  import { needsYou } from "../../lib/rights";
  import { agentName, asksAgent, crew, task as line, taskState, type Task } from "../../lib/task";
  import { plural } from "../../lib/text";
  import { ago, byDay } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { ask } from "../../shell/ask.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import type { Mood } from "../../ds/mascot";
  import Sheet from "../../ds/Sheet.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Seg from "../../ds/page/Seg.svelte";
  import AgentSheet from "./AgentSheet.svelte";
  import Talk from "../../ds/talk/Talk.svelte";
  import type { PageProps } from "../page";
  import { cap, keepEscape, lastLine, Word } from "./words";

  type S = components["schemas"];
  type Agent = S["Agent"];
  type Data = { tasks: Task[]; agents: Agent[]; apps?: S["App"][]; notes?: S["Note"][]; web?: S["WebAccess"]; actions?: S["ActionPage"] };

  let { admin, open, onnavigate }: PageProps = $props();

  let d = $state<Data | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);

  type Part = [keyof Data, string, () => Promise<{ data?: unknown; error?: unknown; response: Response }>];
  const parts: Part[] = [
    ["apps", "the apps", () => api.GET("/v0/apps")],
    ["notes", "their notes", () => api.GET("/v0/notes")],
    ["web", "their web access", () => api.GET("/v0/web-access")],
    ["actions", "the latest change", () => api.GET("/v0/actions", { params: { query: { limit: 200 } } })],
  ];
  async function load() {
    try {
      const [tasks, agents] = await Promise.all([api.GET("/v0/tasks").then(must), api.GET("/v0/agents").then(must)]);
      const got = await Promise.allSettled(parts.map(([, , p]) => p().then(must)));
      const next: Record<string, unknown> = { tasks, agents };
      const lost: string[] = [];
      got.forEach((r, i) => {
        if (r.status === "fulfilled") next[parts[i]![0]] = r.value;
        else if (!(r.reason instanceof ApiError && r.reason.problem.code === "forbidden")) lost.push(parts[i]![1]);
      });
      d = next as Data;
      missed = lost;
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  const reload = coalesce(load);
  // The page follows the cell's events: a task or an agent that moved reloads it.
  $effect(() => {
    reload.run();
    const t = setInterval(reload.run, 30000);
    let soon: ReturnType<typeof setTimeout> | undefined;
    const stop = follow(
      (signal) => api.GET("/v0/events", { parseAs: "stream", signal }),
      () => {
        clearTimeout(soon);
        soon = setTimeout(reload.run, 300);
      },
      () => {},
      true,
    );
    return () => (clearInterval(t), clearTimeout(soon), reload.stop(), stop());
  });

  const tasks = $derived(d?.tasks ?? []);
  const title = (app: string) => d?.apps?.find((a) => a.name === app)?.title || app;
  const appMark = (app: string) => {
    const a = d?.apps?.find((x) => x.name === app);
    return a ? mark(logoKeys(a)) : undefined;
  };
  const toAgent = (x: Task) => asksAgent(x, tasks);
  const busy = (x: Task) => x.phase === "Pending" || x.phase === "Running" || toAgent(x);
  // Waits for the person: a question back (E-99) or what only a person can do or give.
  const waits = (x: Task) => !x.replyClosed && ((x.phase === "WaitingForInput" && !toAgent(x)) || needsYou(x));
  const newest = (x: Task, y: Task) => (y.finishedAt ?? y.createdAt).localeCompare(x.finishedAt ?? x.createdAt);
  const working = $derived(tasks.filter(busy).sort(newest));
  const waiting = $derived(tasks.filter((x) => !busy(x) && waits(x)).sort(newest));
  const finished = $derived(tasks.filter((x) => !busy(x)).sort(newest));
  const week = Date.now() - 7 * 864e5;
  const doneWeek = $derived(finished.filter((x) => x.phase === "Succeeded" && Date.parse(x.finishedAt ?? x.createdAt) > week).length);

  // A task named for or taken by an agent is its; another, of each agent of its kind.
  const kinds = (a: Agent) => a.kinds.filter((k) => !a.withoutKinds?.includes(k));
  const mine = (a: Agent, x: Task) => {
    const n = agentName(x);
    return n ? n === a.name : kinds(a).includes(x.kind);
  };
  const does = (a: Agent) => {
    const k = kinds(a);
    if (!k.length) return "Takes no tasks";
    const c = crew.find((x) => x.name.toLowerCase() === a.name);
    return (k.length === a.kinds.length && c && cap(c.does)) || `Takes ${k.join(", ")} tasks`;
  };
  const cards = $derived(
    (d?.agents ?? []).map((a) => {
      const now = working.filter((x) => mine(a, x));
      const asks = waiting.filter((x) => mine(a, x));
      const failedToday = finished.some((x) => mine(a, x) && x.phase === "Failed" && !x.stopped && Date.parse(x.finishedAt ?? x.createdAt) > Date.now() - 864e5);
      const mood: Mood = a.paused ? "neutral" : asks.length ? "ask" : now.length ? "think" : failedToday ? "worry" : "neutral";
      const done = finished.filter((x) => mine(a, x) && x.phase === "Succeeded" && Date.parse(x.finishedAt ?? x.createdAt) > week).length;
      const st = a.paused ? { word: "Paused", tone: "off" } : asks.length ? { word: asks.length === 1 ? "Asks you" : `Asks you ${asks.length} things`, tone: "bad" } : now.length ? { word: `At work on ${plural(now.length, "task")}`, tone: "work" } : { word: "Free", tone: "" };
      return { a, now, asks, done, mood, st };
    }),
  );
  const paused = $derived((d?.agents ?? []).filter((a) => a.paused).map((a) => cap(a.name)));

  const head = $derived.by(() => {
    if (!d) return null;
    const rest = (n: number) => (n > 1 ? `, and ${plural(n - 1, "more thing", "more things")}` : "");
    const resting = paused.length ? ` ${paused.join(" and ")} ${paused.length === 1 ? "is" : "are"} paused.` : "";
    if (waiting.length) return { title: waiting.length === 1 ? "An agent waits for you." : `${Word(waiting.length)} things wait for you.`, sub: `${line(waiting[0]!, title(waiting[0]!.app))}${rest(waiting.length)}.`, dot: "bad" as const };
    if (working.length) return { title: working.length === 1 ? `${cap(agentName(working[0]!) ?? "An agent")} is at work.` : "The agents are at work.", sub: `${line(working[0]!, title(working[0]!.app))}${rest(working.length)}`, acting: true };
    return { title: "The agents are free.", sub: `${plural(doneWeek, "task")} done in the last seven days. Nothing waits for you.${resting}` };
  });
  $effect(() => dots.set("/agents", waiting.length ? "bad" : working.length ? "warn" : undefined));

  let editing = $state("");
  const edited = $derived(cards.find((c) => c.a.name === editing));

  // The work: running first, then by day; the first rows, all on request.
  let all = $state(false);
  const SHOWN = 8;
  const shownDone = $derived(all ? finished : finished.slice(0, Math.max(0, SHOWN - working.length)));
  const days = $derived(byDay(shownDone, (x) => x.finishedAt ?? x.createdAt));
  const asker = (x: Task) => (x.requester.kind === "Operator" ? "the platform" : x.requester.kind === "Human" ? x.requester.name : `the ${cap(x.requester.name)} agent`);
  const stateOf = (x: Task) => (waits(x) ? { word: x.phase === "WaitingForInput" ? "Asks you" : "Needs you", tone: "bad" } : x.stopped ? { word: "Stopped", tone: "" } : x.phase === "Failed" ? { word: "Could not finish", tone: "warn" } : { word: ago(x.finishedAt ?? x.createdAt), tone: "" });

  // Web access (E-359): off until an admin turns it on.
  let webBusy = $state(false);
  let webFailed = $state<unknown>(null);
  async function setWeb(on: boolean) {
    if (!d?.web || webBusy || on === d.web.enabled) return;
    webBusy = true;
    webFailed = null;
    try {
      d.web = must(await api.PUT("/v0/web-access", { body: { enabled: on } }));
    } catch (e) {
      webFailed = e;
    } finally {
      webBusy = false;
    }
  }

  const notes = $derived(d?.notes?.filter((n) => !n.retiredAt).length);
  const failedLast = $derived(finished.find((x) => x.phase === "Failed" && !x.stopped));
  const last = $derived(
    lastLine(d?.actions?.actions, {
      updateAgent: "changed an agent",
      takeAgentRight: "took a right back from an agent",
      answerRight: "answered an agent's request for a right",
      takeRight: "took a right back from an agent",
      setWebAccess: "switched the agents' web access",
      stopTask: "stopped a task",
      replyTask: "answered an agent",
    }),
  );
  const opened = $derived(open ? tasks.find((x) => x.name === open) : undefined);
</script>

{#snippet taskRow(x: Task)}
  {@const s = stateOf(x)}
  {@const n = agentName(x)}
  <Row title={line(x, title(x.app))} note={`${n ? `${cap(n)} agent` : "An agent"} · asked by ${asker(x)}`} href={`/agents/${encodeURIComponent(x.name)}`}>
    {#snippet lead()}{#if x.app}<AppIcon title={title(x.app)} mark={appMark(x.app)} size={32} />{:else}<Mascot mood={busy(x) ? "think" : waits(x) ? "ask" : "neutral"} size={28} ring={busy(x)} />{/if}{/snippet}
    {#snippet trail()}{#if busy(x)}<span class="agentv st">{taskState(x, toAgent(x)).label}</span>{:else}<time class={s.tone}>{s.word}</time>{/if}{/snippet}
  </Row>
{/snippet}

{#if failed}
  <div class="pad"><Failure error={failed} doing="reading what the agents do" onretry={reload.run} /></div>
{:else if !d || !head}
  <Head title="Looking at the agents …" />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} dot={head.dot ?? ""} about="Agents">
    {#if missed.length}<p class="missed">I could not read everything just now ({missed.join(", ")}). <button class="lk" onclick={reload.run}>Try again</button></p>{/if}
  </Head>

  {#if waiting.length}
    <Need>
      {#each waiting as x (x.name)}{@render taskRow(x)}{/each}
    </Need>
  {/if}

  <div class="dh"><span class="ct"><Icon name="robot" /><span>{Word(d.agents.length)} {d.agents.length === 1 ? "agent runs" : "agents run"} your cell{paused.length ? `, ${paused.length} paused` : ""}</span></span></div>
  <div class="agc">
    {#each cards as c (c.a.name)}
      {@const a = c.a}
      <button type="button" class="ag" class:off={a.paused} onclick={() => (editing = a.name)} aria-label="{cap(a.name)} agent: open">
        <span class="ag-t"><Mascot mood={c.mood} size={44} ring={c.now.length > 0 && !a.paused} /><span class="ag-n"><b>{cap(a.name)} agent</b><small>{does(a)}</small></span></span>
        <span class="ag-b">
          {#if c.st.tone === "work"}<span class="agentv st">{c.st.word}</span>
          {:else if c.st.tone}<span class="zs {c.st.tone}"><i></i><span>{c.st.word}</span></span>
          {:else}<span class="st">{plural(c.done, "task")} this week</span>{/if}
        </span>
      </button>
    {/each}
  </div>

  <div class="dgrid">
    <Section
      icon="todo"
      title="Their work"
      wide
      statement={working.length ? `${Word(working.length)} running, ${doneWeek} done this week` : `${Word(doneWeek)} done this week`}
      caption={tasks.length ? "Each task opens to what the agent understood, what it checked and what it did. You can answer it there." : "No task yet. Ask below, or from any app's page."}
    >
      {#if working.length}<div class="lg-d">Now</div>{#each working as x (x.name)}{@render taskRow(x)}{/each}{/if}
      {#each days as g (g.key)}<div class="lg-d">{g.day}</div>{#each g.items as x (x.name)}{@render taskRow(x)}{/each}{/each}
      {#if finished.length > shownDone.length || all}<p class="small more2"><button class="lk" onclick={() => (all = !all)}>{all ? "Show fewer" : `Show all ${plural(finished.length, "finished task")}`}</button></p>{/if}
    </Section>

    <AskBand
      title="Something for the agents?"
      sub="Hand them a task, or ask what they did. They answer right here."
      placeholder="What should they do?"
      about="Agents"
      suggest={["What did you do today?", ...(failedLast ? [`Why could you not finish "${line(failedLast, title(failedLast.app))}"?`] : []), "What do you remember about our apps?"]}
    />

    {#if d.web}
      <Section icon="globe" title="On the web" statement={d.web.enabled ? "They may search the web" : "They work with what the cell knows"} caption={d.web.enabled ? "The cell runs its own search engine, so no search goes through an account anywhere." : "Switched on, they search the web and read pages through the cell's own search engine."}>
        {#snippet link()}<Seg label="Web access for agents" options={[["on", "On"], ["off", "Off"]]} bind:value={() => (d?.web?.enabled ? "on" : "off"), (v) => setWeb(v === "on")} />{/snippet}
        {#if webFailed}<Failure error={webFailed} doing="switching the agents' web access" onretry={() => setWeb(!d?.web?.enabled)} />{/if}
      </Section>
    {/if}

    <Section icon="know" title="What they remember" statement={notes === undefined ? "They keep notes" : notes ? `${Word(notes)} ${notes === 1 ? "note" : "notes"} they keep` : "Nothing noted yet"} caption="Every task starts with the notes about what it is about. You read, correct and forget them in Settings.">
      {#snippet link()}<a class="lk" href="/me">Open in Settings ›</a>{/snippet}
    </Section>

    {#if last}<Last text={last} label="the agents" />{/if}
  </div>
{/if}

{#if edited}
  <AgentSheet
    agent={edited.a}
    title="{cap(edited.a.name)} agent"
    does={does(edited.a)}
    status={edited.st.tone === "work" ? { ...edited.st, tone: "" } : edited.st}
    week={edited.done}
    appTitle={title}
    onclose={() => (editing = "")}
    onsaved={(a) => {
      if (d) d.agents = d.agents.map((x) => (x.name === a.name ? a : x));
      reload.run();
    }}
  />
{/if}

{#if open}
  <Sheet title={opened ? `${cap(agentName(opened) ?? "The agent")}'s task` : "Task"} icon="robot" wide asks={false} onclose={() => onnavigate("/agents")}>
    <div {@attach keepEscape}>
      {#if opened}<p class="says"><b>{line(opened, title(opened.app))}</b><small>Asked by {asker(opened)} {ago(opened.createdAt)}{opened.app ? ` about ${title(opened.app)}` : ""}</small></p>{/if}
      {#key open}<Talk task={open} at="page" {admin} />{/key}
    </div>
  </Sheet>
{/if}

<style>
  .pad {
    padding: var(--s8) var(--pad) 0;
  }
  .missed {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  button.lk {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    cursor: pointer;
  }
  .agc {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: var(--s3);
    margin-top: var(--s3);
    padding: 0 var(--pad);
    container: agc / inline-size;
  }
  .ag {
    display: flex;
    flex-direction: column;
    gap: var(--s4);
    padding: var(--s4);
    border: 0;
    border-radius: var(--r-lg);
    background: var(--surface);
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
    min-width: 0;
    transition: box-shadow var(--d2) var(--ease);
  }
  .ag:hover,
  .ag:focus-visible {
    box-shadow: inset 0 0 0 1.5px var(--ink);
    outline: 0;
  }
  .ag.off {
    opacity: 0.55;
  }
  .ag-t {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .ag-n {
    display: grid;
    gap: 1px;
    min-width: 0;
    flex: 1;
  }
  .ag-n b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .ag-n small {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .ag-b {
    display: flex;
    align-items: flex-end;
    gap: 12px;
    margin-top: auto;
    min-height: 20px;
    min-width: 0;
  }
  .ag-b .st,
  .ag-b .zs {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .ag-b .agentv {
    color: inherit;
  }
  @media (max-width: 1100px) {
    .agc {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @media (max-width: 720px) {
    .agc {
      grid-template-columns: minmax(0, 1fr);
      padding: 0 var(--s4);
    }
  }
  .st {
    font-size: var(--t-cap);
    white-space: nowrap;
  }
  time.warn {
    color: var(--warn);
  }
  time.bad {
    color: var(--bad);
    font-weight: 600;
  }
  .more2 {
    margin-top: var(--s3);
  }
  .says {
    display: grid;
    gap: 2px;
    margin: 0 0 var(--s3);
  }
  .says b {
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .says small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
</style>
