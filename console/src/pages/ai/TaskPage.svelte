<script lang="ts">
  // One task as a page (E-577): the conversation, and beside it the story of
  // it in five stops: understood, looked, plan, did, proof. A stop shows
  // only what the platform holds; one still to come waits open. Below, what
  // the agents did before about the same thing.
  import { byWhom, personName, Whom } from "../../lib/who";
  import { api, must, signedIn } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { ended, headline, type Change } from "../../lib/change";
  import { pathOf } from "../../lib/item";
  import { together, withItsChanges } from "../../lib/older.svelte";
  import { logoKeys, mark } from "../../lib/logos";
  import { plain } from "../../lib/prose";
  import { agentName, asksAgent, looseChanges, task as line, tellers, type Task } from "../../lib/task";
  import { markRead } from "../../lib/rounds";
  import { plural } from "../../lib/text";
  import { ago } from "../../lib/time";
  import { lower } from "../../lib/weeklog";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import TaskNumber from "../../ds/talk/TaskNumber.svelte";
  import Talk from "../../ds/talk/Talk.svelte";
  import { proposalSays, proposed } from "../../ds/talk/proposal";
  import { running } from "../../ds/talk/follow.svelte";
  import type { Mood } from "@cell/ui/mascot";
  import Head from "../../ds/page/Head.svelte";
  import Section from "../../ds/page/Section.svelte";
  import { signOf } from "../../shell/nav";
  import { when } from "./team";
  import { cap } from "./words";
  import type { Followed } from "../../ds/talk/follow.svelte";
  import { TALK } from "../../shell/code.svelte";
  import Work from "./Work.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  let { name, tasks, apps, changes, title, onagent }: {
    name: string;
    /** Every task, live; this one among them. */
    tasks: Task[];
    apps: components["schemas"]["App"][];
    changes: Change[];
    title: (app: string) => string;
    onagent: (name: string) => void;
  } = $props();

  // The list holds where it stands; the task itself its steps and changes.
  let one = $state<Task | null>(null);
  let known = $state.raw<Change[]>([]);
  let lost = $state<unknown>(null);
  const listed = $derived(tasks.find((x) => x.name === name));
  const moved = $derived(`${listed?.phase} ${listed?.stepCount} ${listed?.finishedAt} ${listed?.reply?.at}`);
  async function load() {
    try {
      const got = must(await api.GET("/v0/tasks/{name}", { params: { path: { name } } }));
      known = await withItsChanges(got, changes);
      one = got;
      lost = null;
    } catch (e) {
      lost = e;
    }
  }
  $effect(() => {
    void moved;
    load();
  });
  const t = $derived(one);
  // A round's letter is read once it was open (E-891).
  $effect(() => {
    if (t?.kind === "round" && (t.answer || t.letter)) markRead(signedIn()?.username ?? "", t.name);
  });
  const live = $derived(!!t && running(t));
  const ans = $derived(live ? null : t?.answer);
  const app = $derived(apps.find((a) => a.name === t?.app));
  // The item it is about (E-628), one tap away; the app itself has its own card.
  const about = $derived(t?.about && t.about.operation !== "getApp" ? { title: t.about.title, href: pathOf(t.about) } : undefined);
  const who = $derived(t ? agentName(t) : undefined);
  // Who asked and when, as one sentence: the time does not stand last in every language.
  const asker = (t: Task, at: string) => (t.kind === "round" ? (t.askedBy ? `${personName(t.askedBy)} asked ${at}` : `Nobody had to ask, ${at}`) : t.reportedBy ? `${tellers(t.reportedBy)} told me ${at}` : t.requester.kind === "Operator" ? `The platform asked for it ${at}` : t.requester.kind === "Human" ? `${personName(t.requester.name)} asked ${at}` : `${Whom(t.requester.name, t.requester.kind)} asked for it ${at}`);
  let mood = $state<Mood>("neutral");
  // What was written stands before anything comes under it.
  let followed = $state.raw<Followed | null>(null);
  const written = $derived(!!followed && (!!followed.failed || (!!followed.t && !!TALK.page)));
  // The one the person just deleted here.
  let gone = $state("");

  type Stop = { key: string; title: string; text: string; at: "done" | "now" | "next"; need?: boolean; href?: string };
  const did = $derived((t?.changes ?? []).flatMap((n) => together(changes, known).find((c) => c.name === n) ?? []));
  const FOUND = { confirmed: "sure", suspected: "likely", ruledOut: "ruled out" } as const;
  const story = $derived.by((): Stop[] => {
    if (!t || t.withheld) return [];
    const out: Stop[] = [];
    const steps = t.stepCount;
    const open = (text: string): Pick<Stop, "text" | "at"> => ({ text, at: "next" });
    // What it took the task for.
    // What was asked stands above already, so only what it made of it is news.
    if (ans?.understood) out.push({ key: "u", title: "Understood", text: plain(ans.understood), at: "done" });
    else if (live && !steps && !t.waits) out.push({ key: "u", title: "Understood", text: "Reading it now", at: "now" });
    // Where it looked, and what that gave.
    const f = ans?.findings ?? [];
    const found = (["confirmed", "suspected", "ruledOut"] as const).flatMap((s) => { const n = f.filter((x) => x.status === s).length; return n ? [`${n} ${FOUND[s]}`] : []; });
    if (steps || live) out.push({ key: "l", title: live ? "Looking" : "Looked", ...(live ? (steps ? { text: `${plural(steps, "step")} so far${t.waits ? ", the rest once it goes on" : ""}`, at: t.waits ? ("next" as const) : ("now" as const) } : open("At what matters for it")) : { text: `${plural(steps, "step")}${found.length ? `: ${found.join(", ")}` : ""}`, at: "done" as const }) });
    // What it proposes.
    const pick = ans?.options?.find((o) => o.recommended) ?? ans?.options?.[0];
    const asks = t.phase === "WaitingForInput" && !asksAgent(t, tasks) && !proposed(t);
    const right = t.rights.find((r) => r.state === "open"), todo = t.todos.find((d) => d.state === "open");
    if (live) out.push({ key: "p", title: "Plan", ...open("What helps, the best way first") });
    else if (t.proposal && proposed(t) && !t.proposal.sent) out.push({ key: "p", title: "Plan", text: `${plain(proposalSays(t.proposal))}. Waiting for your decision`, at: "now", need: true });
    else if (right) out.push({ key: "p", title: "Plan", text: `It needs a right: ${plain(right.what)}`, at: "now", need: true });
    else if (todo) out.push({ key: "p", title: "Plan", text: `Only you can do this: ${plain(todo.title)}`, at: "now", need: true });
    else if (asks) out.push({ key: "p", title: "Plan", text: "It asks you something", at: "now", need: true });
    else if (pick) out.push({ key: "p", title: "Plan", text: plain(pick.title), at: "done" });
    // What it changed.
    const waits = did.find((c) => c.phase === "WaitingForApproval");
    const on = did.find((c) => c.phase === "Running" || c.phase === "Pending");
    const last = did.at(-1);
    if (waits) out.push({ key: "d", title: "Do", text: `${headline(waits, title(waits.app))}. Waits for your approval`, at: "now", need: true, href: `/changes/${encodeURIComponent(waits.name)}` });
    else if (on) out.push({ key: "d", title: "Do", text: headline(on, title(on.app)), at: "now", href: `/changes/${encodeURIComponent(on.name)}` });
    else if (last) out.push({ key: "d", title: "Did", text: `${headline(last, title(last.app))}${did.length > 1 ? ` and ${did.length - 1} more` : ""}${ended(last) ? `: ${lower(ended(last)!.label)}` : ""}`, at: "done", href: `/changes/${encodeURIComponent(last.name)}` });
    else if (looseChanges(t).length) out.push({ key: "d", title: "Did", text: plural(t.changes!.length, "change"), at: "done" });
    // The proof: its check after the change, or the line its cause rests on.
    const r = ans?.receipt;
    const quote = f.find((x) => x.status === "confirmed" && x.quote)?.quote;
    if (r) out.push({ key: "r", title: "Proof", text: r.outcome === "worked" ? "It checked after the change: it worked" : r.outcome === "didNotWork" ? "It checked after the change: it did not help" : "Too early to tell", at: "done" });
    else if (waits || on) out.push({ key: "r", title: "Proof", ...open("It checks whether it helped") });
    else if (quote) out.push({ key: "r", title: "Proof", text: `"${quote}"`, at: "done" });
    if (t.stopped) out.push({ key: "s", title: t.stopped.why ? "Settled" : "Stopped", text: `${t.stopped.why ?? `by ${byWhom(t.stopped.by)}`}, ${ago(t.stopped.at)}`, at: "done" });
    return out;
  });
  const before = $derived(t ? tasks.filter((x) => x.name !== name && (t.app ? x.app === t.app : !x.app && x.kind === t.kind)).sort((a, b) => when(b).localeCompare(when(a))) : []);
</script>

{#if gone === name}
  <Head title="This conversation is deleted." sub="Every word, every file and every step in it is gone. What came of it stays as it is." />
  <p class="back pad"><a class="lk" href="/agents">‹ The agents</a></p>
{:else if lost && !t}
  <Head title="I could not open this task." />
  <div class="dwrap top"><div class="dsec"><Failure error={lost} doing="loading the task" onretry={load} /><p class="small back"><a class="lk" href="/agents">‹ The agents</a></p></div></div>
{:else if !t}
  <Head title="Opening the conversation …" />
{:else}
  <Head title={line(t, title(t.app), false)} sub="{asker(t, ago(t.createdAt))}{t.desk && live ? `, and the assistant of ${byWhom(t.desk.by)} is on it` : ''}{about ? `, about ${about.title}` : t.app ? `, about ${title(t.app)}` : ''}." acting={live && !t.waits} dot={story.some((x) => x.need) ? "wait" : t.phase === "Failed" && !t.stopped ? "warn" : ""} about="the task {t.name}" />
  <p class="back pad"><a class="lk" href="/agents">‹ The agents</a><TaskNumber value={t.name} /></p>
  <div class="dwrap tp">
    <section class="dsec talk"><Fence>
      {#if t.withheld && !t.letter}
        {@const them = personName(t.requester.name)}
        <div class="apart">
          <Mascot mood="neutral" size={72} />
          <h2>This stays between {them} and me</h2>
          <p>I opened something here that only {them} may read, such as a mail or a file. So what we wrote is for the two of us.</p>
          <p class="small">If they need you, they pass it on to you from the conversation. Then you get a mail and read all of it here.</p>
        </div>
      {:else}{#key name}<Talk task={name} at="page" bind:mood bind:followed ongone={() => (gone = name)} />{/key}{/if}
    </Fence></section>
    <aside class="dsec side">
      <button type="button" class="who" onclick={() => who && onagent(who)} disabled={!who}>
        <Mascot {mood} size={44} ring={live && !t.waits} />
        <span><b>{who ? cap(who) : "An agent"}</b><small>{t.waits ? "waits for now" : live ? "is on it right now" : t.phase === "WaitingForInput" ? "waits for an answer" : t.stopped ? (t.stopped.why ? "has nothing left to ask" : "was stopped") : t.phase === "Failed" ? "could not finish" : `was done ${ago(t.finishedAt ?? t.createdAt)}`}</small></span>
      </button>
      {#if story.length}<ol>
        {#each story as s, i (s.key)}
          <li class={s.at} class:need={s.need} style:--i={i}>
            <i class="pt">{#if s.at === "done"}<Icon name="check" size={11} />{/if}</i>
            <span><small>{s.title}</small>{#if s.href}<a href={s.href}>{s.text}</a>{:else if s.at === "now" && !s.need}<span class="agentv">{s.text}</span>{:else}<span class="x">{s.text}</span>{/if}</span>
          </li>
        {/each}
      </ol>{/if}
      {#if about?.href}<a class="app" href={about.href}><Icon name={signOf(about.href)} size={20} /><b>{about.title}</b><Icon name="arrow" size={14} /></a>{/if}
      {#if app}<a class="app" href="/apps/{encodeURIComponent(app.name)}"><AppIcon title={title(app.name)} mark={mark(logoKeys(app))} size={32} /><b>{title(app.name)}</b><Icon name="arrow" size={14} /></a>{/if}
    </aside>
  </div>
  {#if before.length && !t.withheld && written}
    <div class="dgrid">
      <Section icon="log" title="Before" wide statement={t.app ? `What they did for ${title(t.app)}` : "What they did like this"}><Work tasks={before} all={tasks} {apps} {title} flat /></Section>
    </div>
  {:else}<div class="end"></div>{/if}
{/if}

<style>
  .top {
    margin-top: var(--s5);
  }
  .back {
    margin: var(--s4) 0 0;
    font-size: var(--t-sm);
  }
  .back.pad {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 4px 16px;
    color: var(--mute);
    font-size: var(--t-cap);
    padding: 0 var(--pad);
  }
  .tp {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 320px;
    align-items: start;
    gap: var(--s3);
    margin-top: var(--s4);
  }
  .side {
    position: sticky;
    top: var(--s5);
  }
  .apart {
    display: grid;
    justify-items: center;
    gap: var(--s3);
    max-width: 46ch;
    margin: 0 auto;
    padding: var(--s6) 0;
    text-align: center;
  }
  .apart h2 {
    margin: var(--s2) 0 0;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .apart p {
    margin: 0;
    text-wrap: pretty;
  }
  .who {
    display: flex;
    align-items: center;
    gap: 14px;
    width: 100%;
    padding: 0;
    background: none;
    text-align: left;
    opacity: 1 !important;
  }
  .who b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .who:not(:disabled):hover b {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  ol {
    margin: var(--s5) 0 0;
    padding: 0;
    list-style: none;
  }
  li {
    position: relative;
    display: grid;
    grid-template-columns: 22px minmax(0, 1fr);
    gap: 12px;
    padding-bottom: 16px;
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  li:last-child {
    padding-bottom: 0;
  }
  li:not(:last-child)::before {
    content: "";
    position: absolute;
    left: 10.25px;
    top: 24px;
    bottom: 0;
    border-left: 1.5px solid var(--line);
    transform-origin: top;
  }
  li.done:not(:last-child)::before {
    border-image: linear-gradient(var(--g1), var(--g2)) 1;
  }
  .pt {
    width: 22px;
    height: 22px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: var(--ink);
    color: var(--bg-page);
  }
  .now .pt {
    background: var(--grad);
  }
  .now .pt::after {
    content: "";
    width: 14px;
    height: 14px;
    border-radius: 50%;
    background: var(--surface);
  }
  .need .pt {
    background: var(--ink);
  }
  .next .pt {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
  .next {
    color: var(--mute);
  }
  li small {
    padding-top: 2px;
  }
  .x,
  li a {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    overflow: hidden;
    overflow-wrap: anywhere;
    font-weight: 500;
  }
  li a:hover {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .next .x {
    font-weight: 400;
  }
  .app {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) 14px;
    align-items: center;
    gap: 12px;
    margin: var(--s5) -8px -8px;
    padding: 8px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    transition: box-shadow var(--d1) var(--ease);
  }
  .app:hover {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .app b {
    display: block;
    font-size: var(--t-sm);
  }
  .end {
    height: calc(var(--s8) + 72px);
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) li {
      animation: rise 0.4s var(--ease) calc(0.1s + var(--i) * 90ms) backwards;
    }
    :global(:root[data-lv]) li::before {
      animation: growy 0.4s var(--ease) calc(0.3s + var(--i) * 90ms) backwards;
    }
  }
  @container sheet (max-width: 860px) {
    .tp {
      grid-template-columns: minmax(0, 1fr);
    }
    .side {
      position: static;
    }
  }
  @media (max-width: 720px) {
    .back.pad {
      padding: 0 var(--s4);
    }
  }
</style>
