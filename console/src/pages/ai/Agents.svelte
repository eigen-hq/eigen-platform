<script lang="ts">
  // Agents (E-552, E-577): meeting the team. Each agent with its face, what
  // it is at right now and its week; what each may do by itself; what they
  // did, by what it was for. A task opens as a page of its own.
  import { api, must } from "../../lib/api/client";
  import { parts } from "../../lib/api/parts";
  import type { components } from "../../lib/api/schema";
  import type { Change } from "../../lib/change";
  import { logoKeys, mark } from "../../lib/logos";
  import { olderTasks, together } from "../../lib/older.svelte";
  import { upToDate } from "../../lib/visit.svelte";
  import { plain } from "../../lib/prose";
  import { itemPath } from "../../lib/route";
  import { needsYou } from "../../lib/rights";
  import { offerWords } from "../../lib/soul";
  import { agentName, asksAgent, task as line, teamWaits, waitsFor, type Task } from "../../lib/task";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import Failure from "../../lib/ui/Failure.svelte";
  import { dots } from "../../shell/dots.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { ask } from "../../shell/ask.svelte";
  import More from "../../ds/page/More.svelte";
  import AskBand from "../../ds/page/AskBand.svelte";
  import Front from "../../ds/page/Front.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Last from "../../ds/page/Last.svelte";
  import Need from "../../ds/page/Need.svelte";
  import Offers, { type Offer } from "../../ds/page/Offers.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import { learning } from "../me/learning.svelte";
  import { correct, current, forget, restore, withNote, type Note } from "../me/notes";
  import Slip from "../me/Slip.svelte";
  import type { PageProps } from "../page";
  import AgentSheet from "./AgentSheet.svelte";
  import Powers from "./Powers.svelte";
  import Report from "./Report.svelte";
  import Rounds from "./Rounds.svelte";
  import TaskPage from "./TaskPage.svelte";
  import TeamCard from "./TeamCard.svelte";
  import { and, days, failed as missedIt, inWeek, isOf, wentWell, when, type Agent } from "./team";
  import Web from "./Web.svelte";
  import { cap, lastLine, Word } from "./words";
  import { RHYTHMS } from "../../lib/rounds";
  import Work from "./Work.svelte";
  import { phone } from "../../ds/phone.svelte";

  type S = components["schemas"];
  type Data = { tasks: Task[]; agents: Agent[]; apps?: S["App"][]; changes?: Change[]; notes?: Note[]; web?: S["WebAccess"]; report?: S["AIReport"]; rounds?: S["Rounds"]; actions?: S["ActionPage"] };

  let { admin, open, me, onnavigate }: PageProps = $props();

  let d = $state<Data | null>(null);
  let failed = $state<unknown>(null);
  let missed = $state<string[]>([]);

  async function load(from = api) {
    try {
      const asked = parts({
        apps: from.GET("/v0/apps").then(must),
        changes: from.GET("/v0/changes").then(must),
        notes: from.GET("/v0/notes").then(must),
        web: from.GET("/v0/web-access").then(must),
        report: from.GET("/v0/ai/report").then(must),
        rounds: from.GET("/v0/rounds").then(must),
        actions: from.GET("/v0/actions", { params: { query: { limit: 200 } } }).then(must),
      });
      // What they learned shows as a proposal; without it the page is whole.
      const learned = learning.load().then(() => true, () => false);
      const [tasks, agents] = await Promise.all([from.GET("/v0/tasks").then(must), from.GET("/v0/agents").then(must)]);
      const p = await asked;
      const knows = await learned;
      d = { tasks, agents, ...p.got };
      missed = knows ? p.missed : [...p.missed, "learned"];
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  // The page follows the cell's events: a task or an agent that moved reloads it.
  const reload = upToDate(load, { every: 30000, on: true, tasks: true });

  const tasks = $derived(d?.tasks ?? []);
  const past = olderTasks();
  const title = (app: string) => d?.apps?.find((a) => a.name === app)?.title || (app && cap(app));
  const appMark = (app: string) => {
    const a = d?.apps?.find((x) => x.name === app);
    return a ? mark(logoKeys(a)) : undefined;
  };
  const toAgent = (x: Task) => asksAgent(x, tasks);
  const busy = (x: Task) => x.phase === "Pending" || x.phase === "Running" || toAgent(x);
  // Waits for the person: a question back (E-99) or what only a person can do or give.
  const waits = (x: Task) => !x.replyClosed && ((x.phase === "WaitingForInput" && !toAgent(x)) || needsYou(x));
  const newest = (x: Task, y: Task) => when(y).localeCompare(when(x));
  // What an agent is at comes before what waits for the AI provider (E-1055).
  const working = $derived(tasks.filter(busy).sort((x, y) => Number(!!x.waits) - Number(!!y.waits) || newest(x, y)));
  let allWaiting = $state(false);
  const waiting = $derived(tasks.filter((x) => !busy(x) && waits(x)).sort(newest));
  const finished = $derived(tasks.filter((x) => !busy(x)).sort(newest));
  const doneWeek = $derived(finished.filter((x) => x.phase === "Succeeded" && inWeek(when(x))).length);

  const team = $derived(
    (d?.agents ?? []).map((a) => {
      const now = working.filter((x) => isOf(a, x)), asks = waiting.filter((x) => isOf(a, x)), ended = finished.filter((x) => isOf(a, x));
      const st = a.paused ? { word: "Paused", tone: "off" } : asks.length ? { word: asks.length === 1 ? "Asks you" : `Asks you ${asks.length} things`, tone: "wait" } : now[0]?.waits ? { word: waitsFor(now[0]), tone: "" } : now.length && !ask.brain && !ask.duty ? { word: "Waits for an AI", tone: "" } : now.length ? { word: `At work on ${plural(now.filter((x) => !x.waits).length, "task")}`, tone: "" } : { word: "Free", tone: "" };
      return { a, now, asks, last: ended[0], week: days(ended), st };
    }),
  );
  const paused = $derived(team.filter((t) => t.a.paused));

  const head = $derived.by(() => {
    if (!d) return null;
    // The first sentence of a wish, without its full stop: more follows in the same line.
    const brief = (s: string) => s.split(/(?<=[.!?])\s/)[0]!.replace(/\.$/, "");
    const rest = (n: number) => (n > 1 ? `, and ${plural(n - 1, "more thing", "more things")}` : "");
    const resting = paused.length ? ` ${and(paused.map((p) => cap(p.a.name)))} ${paused.length === 1 ? "is" : "are"} paused.` : "";
    if (waiting.length) return { title: waiting.length === 1 ? "An agent waits for you." : `${Word(waiting.length)} things wait for you.`, sub: `${brief(line(waiting[0]!, title(waiting[0]!.app)))}${rest(waiting.length)}.`, dot: "wait" as const };
    if (!ask.brain && !ask.duty) return { title: "Your team waits for an AI.", sub: "It starts as soon as you connect one.", dot: "warn" as const };
    if (working[0]?.waits) return { title: teamWaits(working[0]), sub: `It goes on by itself where it was: ${brief(line(working[0], title(working[0].app)))}${rest(working.length)}.` };
    if (working.length) return { title: working.length === 1 ? `${cap(agentName(working[0]!) ?? "An agent")} is at work.` : "Your team is at work.", sub: `${brief(line(working[0]!, title(working[0]!.app)))}${rest(working.length)}.`, acting: true };
    return { title: "Your team is free.", sub: `Nothing waits for you.${resting}` };
  });
  $effect(() => dots.set("/agents", waiting.length ? "wait" : working.length && !working[0]!.waits ? "warn" : undefined));

  let editing = $state("");
  const edited = $derived(team.find((c) => c.a.name === editing));
  const put = (a: Agent) => {
    if (d) d.agents = d.agents.map((x) => (x.name === a.name ? a : x));
    reload.run();
  };

  // Web access (E-359): on until an admin turns it off.
  let webBusy = $state(false);
  let webFailed = $state<unknown>(null);
  const web = async (on: boolean) => {
    const v = must(await api.PUT("/v0/web-access", { body: { enabled: on } }));
    if (d) d.web = v;
  };
  async function setWeb(on: boolean) {
    if (!d?.web || webBusy || on === d.web.enabled) return;
    webBusy = true;
    webFailed = null;
    try {
      await web(on);
    } catch (e) {
      webFailed = e;
    } finally {
      webBusy = false;
    }
  }

  // What they propose (E-577): a lesson from the admins' answers, an agent
  // that rests while work waits, a look at the web.
  const offers = $derived.by((): (Offer | false)[] => [
    !ask.brain && !ask.duty && { key: "brain", say: "I need an AI model to think with.", why: "Take a provider you have a key for, or run one in your own cell.", yes: "Connect an AI", open: () => ask.connect(() => void reload.run()) },
    ...learning.waiting.map((o): Offer => {
      const w = offerWords(o);
      return {
        key: `learned/${o.agent}/${o.kind}/${o.to}`,
        say: w.question,
        why: w.why,
        yes: w.yes,
        run: async () => {
          await learning.decide(o, w.take, "yes");
          reload.run();
          return { said: w.taken, undo: () => learning.decide(o, w.keep, "back").then(() => reload.run()) };
        },
      };
    }),
    ...paused.filter((p) => p.now.length).map((p): Offer => ({
      key: `paused/${p.a.name}/${p.now.length}`,
      say: `${cap(p.a.name)} rests, and ${plural(p.now.length, "task")} ${p.now.length === 1 ? "waits" : "wait"} for it.`,
      why: "You paused it.",
      yes: "Let it work again",
      run: async () => {
        const set = async (on: boolean) => put(must(await api.PATCH("/v0/agents/{name}", { params: { path: { name: p.a.name } }, body: { paused: on } })));
        await set(false);
        return { said: `${cap(p.a.name)} works again.`, undo: () => set(true) };
      },
    })),
    !!d?.web && !d.web.enabled && {
      key: "web",
      say: "With the web we would know more.",
      why: "New versions and known errors, through your own search engine.",
      yes: "Let us look things up",
      run: async () => {
        await web(true);
        return { said: "Thank you. From now on we look things up.", undo: () => web(false) };
      },
    },
  ]);

  // Their newest notes; one just thrown away stays within reach.
  const notes = $derived(d?.notes?.filter((n) => !n.retiredAt) ?? []);
  let thrown = $state<string[]>([]);
  const noted = $derived(current(d?.notes ?? []).filter((n) => !n.retiredAt || thrown.includes(n.id)).sort((a, b) => b.createdAt.localeCompare(a.createdAt)).slice(0, 4));
  const putNote = (n: Note) => d?.notes && (d.notes = withNote(d.notes, n));
  const failedLast = $derived(finished.find(missedIt));
  const last = $derived(
    lastLine(d?.actions?.actions, {
      updateAgent: "changed an agent",
      takeAgentRight: "revoked a right of an agent",
      answerRight: "answered an agent's request for a right",
      takeRight: "revoked a right of an agent",
      setWebAccess: "switched the agents' web access",
      stopTask: "stopped a task",
      deleteTask: "deleted a conversation",
      replyTask: "answered an agent",
    }),
  );
</script>

{#snippet checkPart()}
  {#if d}
    {#if d.rounds}<Rounds rounds={d.rounds} onsaved={(r) => d && (d.rounds = r)} onopen={onnavigate} />{/if}
  {/if}
{/snippet}
{#snippet mayPart()}
  {#if d}
    <Section icon="shield" title="What they may do" wide statement="They do what can be undone">
      <Powers agents={d.agents} onsaved={put} />
    </Section>
  {/if}
{/snippet}
{#snippet wentPart()}
  {#if d}
    {#if d.report?.tasks}
      <Section icon="spark" title="How it went" wide statement={wentWell(d.report)}>
        {#snippet link()}<a class="lk" href="/ai">What AI costs ›</a>{/snippet}
        <Report report={d.report} {tasks} {title} />
      </Section>
    {/if}
  {/if}
{/snippet}
{#snippet notesPart()}
  {#if d}
    {#if d.notes}
      <Section icon="know" title="What they remember" statement={notes.length ? `${Word(notes.length)} ${notes.length === 1 ? "note" : "notes"} they keep` : "Nothing noted yet"}>
        {#snippet link()}<a class="lk" href="/me">{notes.length > noted.length ? "All of them ›" : "Settings ›"}</a>{/snippet}
        <div class="slips">
          {#each noted as n, i (n.id)}
            <div style:--i={i}>
              <Slip {n} me={me.username} app={n.scope.kind === "app" ? { title: title(n.scope.name), mark: appMark(n.scope.name) } : undefined} href={n.task && itemPath("/agents", n.task)} onsave={(t) => correct(n, t).then(putNote)} onforget={() => forget(n).then((x) => ((thrown = [...thrown, n.id]), putNote(x)))} onrestore={() => restore(n).then(putNote)} />
            </div>
          {/each}
        </div>
        {#if !noted.length}
          <p class="none">What they learn about your apps and how you like things.</p>
          {#if ask.can}<button type="button" class="b" onclick={() => ask.open("Remember this about how we work: ", "Agents")}>Tell them something</button>{/if}
        {/if}
      </Section>
    {/if}
  {/if}
{/snippet}
{#snippet webPart()}
  {#if d}
    {#if d.web}
      <Section icon="globe" title="On the web" statement={d.web.enabled ? "They look things up" : "They work without the web"}>
        {#if webFailed}<Failure error={webFailed} doing="switching the agents' web access" onretry={() => setWeb(!d?.web?.enabled)} />{/if}
        <Web on={d.web.enabled} busy={webBusy} onflip={() => setWeb(!d?.web?.enabled)} />
      </Section>
    {/if}
  {/if}
{/snippet}

{#if failed && !d}
  <Unread what="what the agents do" error={failed} onretry={reload.run} />
{:else if !d || !head}
  <Waiting title={open ? "Opening the conversation" : "Looking at your team"} />
{:else if open}
  <TaskPage name={open} {tasks} apps={d.apps ?? []} changes={d.changes ?? []} {title} onagent={(n) => (editing = n)} />
{:else}
  <Head title={head.title} sub={head.sub} acting={head.acting} dot={head.dot ?? ""} about="Agents">
    {#if missed.length}<p class="missed">I could not read everything just now. <button class="lk" onclick={reload.run}>Try again</button></p>{/if}
  </Head>

  <Front>
    {#snippet side()}{#if d}
      {#if waiting.length}
        <Need more={allWaiting ? 0 : Math.max(0, waiting.length - 5)} onall={() => (allWaiting = true)}>
          <div class="asks">
          {#each (allWaiting ? waiting : waiting.slice(0, 5)) as x (x.name)}
            <Row title={line(x, title(x.app))} note={plain(x.todos.find((t) => t.state === 'open')?.title ?? x.rights.find((r) => r.state === 'open')?.what ?? x.result).split('\n')[0]} href="/agents/{encodeURIComponent(x.name)}">
              {#snippet lead()}{#if x.app}<AppIcon title={title(x.app)} mark={appMark(x.app)} size={32} />{:else}<Mascot mood="ask" size={28} />{/if}{/snippet}
              {#snippet trail()}<time class="asks">{x.phase === "WaitingForInput" ? "Asks you" : "Action required"}</time>{/snippet}
            </Row>
          {/each}
          </div>
        </Need>
      {/if}
        <Offers {offers} about="Agents" max={1} />
    {/if}{/snippet}
    {#snippet asks()}{#if d}
      <AskBand
        title="Something for the agents?"
        placeholder="What should they do?"
        about="Agents"
        deeds={[
          { icon: "shield", label: "What they may do", href: "#may" },
          !!d.rounds && { icon: "sun", label: "Routine check", href: "#check" },
        ]}
        suggest={["What did you do today?", ...(failedLast ? [`What went wrong with ${failedLast.app ? title(failedLast.app) : `the task ${failedLast.name}`}?`] : []), "What do you remember about our apps?"]}
      />
    {/if}{/snippet}
    <h2 class="vh">Your team</h2>
    <div class="dwrap tm" class:two={team.length === 2 || team.length === 4} class:one={team.length === 1}>
      {#each team as c (c.a.name)}
        <TeamCard agent={c.a} {tasks} now={c.now} asks={c.asks} last={c.last} week={c.week} top={Math.max(...team.flatMap((x) => x.week.map((d) => d.done + d.bad)))} pair={team.some((x) => x.asks.length && x.now.length)} {title} logo={appMark} onopen={() => (editing = c.a.name)} />
      {/each}
    </div>
  </Front>

  <div class="dgrid">

    {#snippet workPart()}{#if d}
    <Section icon="todo" title="Their work" wide statement={doneWeek ? `${Word(doneWeek)} done this week` : "Nothing done yet this week"}>
      <Work tasks={together(tasks, past.rows).sort(newest)} all={tasks} apps={d.apps ?? []} {title} older={past} />
    </Section>{/if}{/snippet}
    {#if !phone.current}{@render workPart()}{/if}

    <More
      title="More"
      wide
      lines={[
        phone.current && { key: "work", icon: "todo", name: "Their work", is: doneWeek ? `${doneWeek} done this week` : "nothing yet this week", body: workPart, wide: true },
        { key: "may", icon: "shield", name: "What they may do", is: "all that can be undone", body: mayPart, wide: true },
        !!d.rounds && { key: "check", icon: "sun", name: "Routine check", is: (RHYTHMS.find(([k]) => k === d!.rounds!.every)?.[1] ?? "").toLowerCase(), body: checkPart, wide: true },
        !!d.report?.tasks && { key: "went", icon: "spark", name: "How it went", is: wentWell(d.report), body: wentPart, wide: true },
        !!d.notes && { key: "notes", icon: "know", name: "What they remember", is: plural(notes.length, "note"), body: notesPart, wide: true },
        !!d.web && { key: "web", icon: "globe", name: "On the web", is: d.web.enabled ? "on" : "off", body: webPart },
      ]}
    />

    <Last text={last ? `${cap(last)}.` : d.changes?.length ? `Last change ${ago(d.changes[0]!.createdAt)}.` : "No changes yet."} label="the agents" changes={d.changes ?? []} {title} admin onundone={reload.run} />
  </div>
{/if}

{#if edited && d}
  <AgentSheet agent={edited.a} status={edited.st} {tasks} asks={waiting.filter((x) => isOf(edited!.a, x))} changes={d.changes ?? []} appTitle={title} onclose={() => (editing = "")} onsaved={put} />
{/if}

<style>
  .vh {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  /* Narrow, the card's title already says that they ask: the words get the room. */
  @container sec (max-width: 520px) {
    .asks :global(.prow > .tr) {
      display: none;
    }
    .asks :global(.prow .nm small) {
      display: -webkit-box;
      -webkit-box-orient: vertical;
      -webkit-line-clamp: 2;
      line-clamp: 2;
      overflow: hidden;
    }
  }
  .missed {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  time.asks {
    color: var(--ink);
    font-weight: 600;
  }
  /* The team side by side. */
  .tm {
    display: grid;
    grid-auto-rows: auto;
    grid-template-columns: repeat(auto-fit, minmax(min(210px, 100%), 1fr));
    gap: var(--s3);
  }
  .tm.two {
    grid-template-columns: repeat(auto-fit, minmax(min(380px, 100%), 1fr));
  }
  .tm.one {
    grid-template-columns: minmax(0, 560px);
  }
  .slips {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
    gap: 12px;
    margin-top: var(--s4);
  }
  .none {
    margin: 0 0 var(--s4);
    font-size: var(--t-sm);
    line-height: 1.45;
    color: var(--t2);
    text-wrap: pretty;
  }
  .slips > div {
    display: grid;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .slips > div {
      animation: rise 0.4s var(--ease) calc(0.1s + var(--i) * 70ms) backwards;
    }
  }
</style>
