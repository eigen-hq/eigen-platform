<script lang="ts">
  // A conversation with the agent (E-561), as the design draws it: the
  // person's words on the right, the agent's as plain text with what it
  // needs from you right under them, then ideas what to ask, and the box.
  // The first message makes a task; everything after is a reply to it, so
  // the agent keeps what was said (E-99) and reads a message sent while it
  // works before its next step (E-218). The dock, the ask band of a page and
  // the Agents page all show it.
  import { byWhom, personName, Whom } from "../../lib/who";
  import { setContext, untrack, type Snippet } from "svelte";
  import { api, ApiError, must, signedIn } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { accept, MAX_FILES, upload } from "../../lib/attach";
  import { boxOf, keep, recall } from "../../lib/draft";
  import { plain } from "../../lib/prose";
  import { headline } from "../../lib/change";
  import { itemPath } from "../../lib/route";
  import { heard, newsOf, said as spoken } from "../../lib/said";
  import { MAX_ASK, task as line } from "../../lib/task";
  import { clock24, dayMonth } from "../../lib/time";
  import { lasted, turns, workOf } from "../../lib/thread";
  import { ask } from "../../shell/ask.svelte";
  import { renew, TALK } from "../../shell/code.svelte";
  import { give, inbox, type Answer as Yes } from "../../shell/inbox.svelte";
  import { voiceAway, voiceOff, type Extra } from "../../lib/extras";
  import { canSpeak, listen, type Listening } from "../../lib/voice";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Files from "../../lib/ui/Files.svelte";
  import type { Bound } from "../../lib/item";
  import Prose from "../../lib/ui/Prose.svelte";
  import Seg from "../page/Seg.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import { say } from "@cell/ui/keyboard";
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Mood } from "@cell/ui/mascot";
  import Ok from "../page/Ok.svelte";
  import { waiting } from "./proposal";
  import { Followed, running } from "./follow.svelte";
  import { holds } from "@cell/ui/holds";
  import NoAI from "./NoAI.svelte";
  import Trail from "./Trail.svelte";
  import Waking from "./Waking.svelte";

  type S = components["schemas"];

  let {
    task = $bindable(""),
    mood = $bindable<Mood>("hello"),
    at = "dock",
    first = "",
    suggest = [],
    about = "",
    item,
    placeholder = "Ask me or give me a task …",
    face = false,
    before,
    lead,
    after,
    followed = $bindable(null),
    ongone,
  }: {
    /** The task the conversation is; empty until the first message. */
    task?: string;
    /** How the agent looks right now, for the face beside the conversation. */
    mood?: Mood;
    at?: "dock" | "band" | "page";
    /** What the agent says first, before anything is asked. */
    first?: string;
    /** Questions people often ask here, one click each. */
    suggest?: string[];
    /** Where the person asks from, sent with the first message. */
    about?: string;
    /** The item of the cell the first message is about (E-628): the agent reads it before it starts. */
    item?: Bound;
    placeholder?: string;
    /** The agent's face in the box, where no other face is in sight. */
    face?: boolean;
    /** What goes first in the thread, such as something the agent noticed. */
    before?: Snippet;
    /** What stands in one row with the ideas, before them, such as the ways a page is opened for. */
    lead?: Snippet;
    /** What stands under the ideas before anything is asked, such as what one may go on with. */
    after?: Snippet;
    /** The task as it is followed, for what stands around the conversation. */
    followed?: Followed | null;
    /** The person deleted the conversation: what stands around it goes too. */
    ongone?: () => void;
  } = $props();

  // A failure in here needs no button to the agent: the box is right below.
  setContext("talk", true);

  const me = () => signedIn()?.username ?? "";
  const admin = signedIn()?.role === "admin";
  const msg = (e: unknown) => (e instanceof Error ? e.message : String(e));

  // The task this conversation is, followed while it shows.
  let f = $state<Followed | null>(null);
  $effect(() => {
    if (!task) return void (f = null);
    const x = new Followed(task);
    f = x;
    return x.start();
  });
  const t = $derived(f?.t ?? null);
  $effect(() => {
    followed = f;
  });
  // What draws it comes with the first conversation.
  const drawn = $derived(TALK.page);
  let undrawn = $state(false);
  /** The conversation stands there, or says why not. */
  const stands = $derived(!task || !!(f?.t && drawn) || !!f?.failed || undrawn);
  async function bring() {
    await TALK.bring();
    undrawn = !TALK.page && !(await renew());
  }
  $effect(() => {
    if (task && !drawn) void bring();
  });
  const live = $derived(t && t.phase === "Running" && f?.entries ? t.name : "");
  $effect(() => {
    if (live && f) return f.listen();
  });

  // The transcript as turns: a person's message opens one (lib/thread).
  const thread = $derived(turns(f?.entries ?? []));
  const latest = $derived(thread.at(-1) ?? null);
  // A reply the agent has not read yet: no turn of the transcript opens with it.
  const unread = $derived.by(() => {
    const r = t?.reply;
    if (!t || !r || !running(t)) return null;
    const when = new Date(r.at).getTime();
    return thread.some((x) => x.from && !x.from.first && new Date(x.from.at).getTime() >= when) ? null : r;
  });
  const queued = $derived(t && running(t) ? (t.queued ?? []) : []);
  // Until the agent posts the reply it works on, every turn of the transcript is done.
  const fresh = $derived(!!t && running(t) && (!!unread || (!!latest?.outcome && latest.outcome.kind !== "text")));
  const current = $derived(fresh ? null : latest);
  const earlier = $derived(fresh ? thread : thread.slice(0, -1));
  const closed = $derived(!!t?.replyClosed || !!t?.readOnly);
  // The turn a round's letter was written in, once the conversation went on (E-1039).
  const letterAt = $derived(t?.letter ? thread.findIndex((x) => x.outcome?.kind === "answer") : -1);
  const stopped = (s: { by: string; why?: string }) => (s.why ? `This is over: ${s.why}.` : `Stopped by ${byWhom(s.by)}.`);
  const asking = $derived(!!t && t.phase === "WaitingForInput" && !f?.toAgent);
  const choices = $derived(asking && !closed && current?.outcome?.kind === "ask" ? current.outcome.options : []);
  // What the agent does right now and what is behind it, in words.
  const work = $derived(workOf(thread, current));
  const steps = $derived(work.flatMap((x) => x.steps));
  const path = $derived(drawn?.trail(steps, f?.title));
  const waits = $derived(t ? waiting(t) : []);
  // The yes that raises the used-up budget, unless several are and only their page tells which (E-1037).
  const broke = $derived(admin && t?.waits?.reason === "budget" ? inbox.items.filter((i) => i.kind === "budget") : []);
  const raise = $derived(broke.length === 1 ? broke[0]!.actions[0] : undefined);
  let raising = $state(false);
  let raiseFailed = $state<unknown>(null);
  async function more(yes: Yes) {
    raising = true;
    raiseFailed = null;
    try {
      await give(yes);
      await Promise.all([inbox.load(), f?.load()]);
    } catch (e) {
      raiseFailed = e;
    } finally {
      raising = false;
    }
  }

  // The words of the agent's latest turn: the answer's summary, else what it said.
  const said = $derived.by(() => {
    if (!t || running(t)) return "";
    if (t.answer) return t.answer.summary;
    if (current?.outcome) return current.outcome.text;
    // A question the agent waits on, or its answer as text.
    return t.phase === "Succeeded" || t.phase === "WaitingForInput" ? t.result : "";
  });

  // Whoever listens hears each step (Trail), then the answer and what it
  // waits for; of a conversation that opens the last words. What went wrong
  // speaks for itself (Failure).
  let was = { task: "", busy: false, text: "" };
  $effect(() => {
    const now = { task, busy: (!!pending && !sendFailed) || (!!t && running(t)), text: said };
    if (t && !now.busy && (was.busy || was.task !== task || was.text !== said) && t.phase !== "Failed") {
      const text = plain(said), long = text.length > 600;
      const end = [t.stopped ? stopped(t.stopped) : "", choices.join(", "), waits.length ? `This waits for you: ${waits.map((x) => plain(x)).join(". ")}` : ""];
      say([long ? `${text.slice(0, text.lastIndexOf(" ", 600))} …` : text, ...end].filter(Boolean).map((x) => (/[.!?:…]$/.test(x.trim()) ? x.trim() : `${x.trim()}.`)).join(" "));
    }
    if (t || now.busy) was = now;
  });

  // The transcript opens with what the model reads; the person's own words
  // are the task's input. Any other brief is what started the task.
  type From = NonNullable<(typeof thread)[number]["from"]>;
  const words = (x: From) => spoken(x.first ? (t?.input ?? "") : x.text);
  const byPerson = $derived(!!t && t.kind === "ask" && t.requester.kind === "Human");

  // Who else looked at this conversation (E-1080), one line for its person.
  const seen = $derived.by(() => {
    const list = t?.lookedBy ?? [];
    if (!list.length) return "";
    const once: string[] = [];
    for (const r of list) if (!once.includes(r.who)) once.push(r.who);
    const names = once.map((w) => {
      const n = personName(w);
      return n.charAt(0).toUpperCase() + n.slice(1);
    });
    const last = dayMonth(list[0]!.at);
    if (names.length === 1) return `${names[0]} opened this conversation on ${last}.`;
    const rest = names.length - 2;
    if (rest <= 0) return `${names[0]} and ${names[1]} opened this conversation, last on ${last}.`;
    return `${names[0]}, ${names[1]} and ${rest === 1 ? "one other" : `${rest} others`} opened this conversation, last on ${last}.`;
  });

  // The box: words, how thoroughly, which model, files, voice.
  // What is written stays with its conversation until it is sent, also while
  // the box is closed or the page loads again (E-1056).
  const box = $derived(boxOf(signedIn()?.username, at, task || (at === "dock" ? "" : `${location.pathname} ${about}`)));
  let its = untrack(() => box);
  let draft = $state(untrack(() => recall(box)));
  let going = $state(""); // on its way, not there yet
  $effect(() => {
    if (box !== its) {
      keep(its, "");
      its = box;
      draft ||= recall(box);
    }
    keep(box, draft || going);
  });
  let input = $state<HTMLTextAreaElement>();
  let opt = $state(false);
  let depth = $state<"low" | "medium" | "high">("medium");
  let model = $state("");
  // The model a new task asks for (E-280): the usual one, the fast one for
  // short work (E-485), or one provider's. Shown once there is a choice.
  let models = $state<string[] | null>(null);
  let fast = $state(false);
  $effect(() => {
    if (!opt || task || models || !admin) return;
    api
      .GET("/v0/models")
      .then((m) => {
        const ps = must(m).providers ?? [];
        fast = ps.some((p) => p.fast);
        models = ps.map((p) => (p.provider === "cell" ? p.model : `${p.name}/${p.model}`));
      })
      .catch((e: unknown) => console.error("the models did not load; the agent's own answers", e));
  });
  // In the dock the box says what the question is about, and lets go of it.
  let dropped = $state.raw<Bound>();
  const bound = $derived(item === dropped ? undefined : item);
  const place = $derived(item && item === dropped ? "" : about);
  let sending = $state(false);
  // What was sent before the task existed, and why it did not go.
  let pending = $state("");
  let sendFailed = $state<{ text: string; typed: boolean; error: unknown } | null>(null);
  const long = $derived([...draft].length > MAX_ASK);

  type Chip = { file: File; id?: string; error?: string };
  let files = $state<Chip[]>([]);
  let picker = $state<HTMLInputElement>();
  const uploading = $derived(files.some((x) => !x.id && !x.error));
  function add(list: FileList | File[] | null) {
    for (const file of list ?? []) {
      if (files.length >= MAX_FILES) break;
      files.push({ file });
      const mine = files[files.length - 1]!;
      upload(file)
        .then((a) => (mine.id = a.id))
        .catch((e: unknown) => (mine.error = msg(e)));
    }
  }

  // A file dropped on the conversation or pasted into the box goes along.
  let over = $state(false);
  const carries = (e: DragEvent) => !closed && !!e.dataTransfer?.types.includes("Files");
  function paste(e: ClipboardEvent) {
    const got = [...(e.clipboardData?.files ?? [])];
    if (got.length) (e.preventDefault(), add(got));
  }

  // The box grows with what is written, up to a few lines.
  $effect(() => {
    void draft;
    if (!input) return;
    // Empty it is one line: a long placeholder would count as text.
    input.style.height = "auto";
    if (draft) input.style.height = `${input.scrollHeight}px`;
  });

  /** Sends what is written, or what is tapped: that leaves the written words and their files in the box. */
  async function send(what = draft, typed = what === draft) {
    const text = what.trim();
    if (!text || sending || (typed && (long || uploading)) || closed) return;
    mic?.cancel();
    const attachments = (typed ? files : []).flatMap((x) => (x.id ? [x.id] : []));
    const extra = attachments.length ? { attachments } : {};
    sending = true;
    sendFailed = null;
    going = text;
    if (draft.trim() === text) draft = "";
    try {
      if (task) {
        must(await api.POST("/v0/tasks/{name}/reply", { params: { path: { name: task } }, body: { text, ...extra } }));
        await f?.load();
      } else {
        pending = text;
        const made = must(await api.POST("/v0/tasks", { body: { kind: "ask", input: place && !bound ? `${text}\n\n(Asked about ${place})` : text, ...bound, effort: depth, ...(model && { model }), ...extra } }));
        task = made.name;
      }
      if (typed) files = [];
    } catch (e) {
      sendFailed = { text, typed, error: e };
      if (typed) draft ||= text;
    } finally {
      sending = false;
      going = "";
      pending = task ? "" : pending;
      opt = false;
    }
  }
  const reply = async (text: string) => {
    must(await api.POST("/v0/tasks/{name}/reply", { params: { path: { name: task } }, body: { text } }));
    await f?.load();
  };

  // Stop (E-101): the task ends at once; a reply goes on from the conversation.
  let stopping = $state(false);
  let stopFailed = $state<unknown>(null);
  async function stop() {
    stopping = true;
    stopFailed = null;
    try {
      must(await api.POST("/v0/tasks/{name}/stop", { params: { path: { name: task } } }));
      await f?.load();
    } catch (e) {
      stopFailed = e;
    } finally {
      stopping = false;
    }
  }

  // Speaking writes into the box (E-168); the speech model writes it down.
  let mic = $state<Listening | null>(null);
  let micFailed = $state<string | ApiError>("");
  let micAway = $state("");
  let micOff = $state(false); // an admin can switch it on where they stand
  let turning = $state(false);
  function away(all: Extra[]) {
    micAway = voiceAway(all, admin);
    micOff = admin && voiceOff(all);
  }
  async function voiceOn() {
    turning = true;
    try {
      away(must(await api.PUT("/v0/extras/{name}", { params: { path: { name: "voice-input" } }, body: { mode: "auto" } })));
    } catch (e) {
      micAway = "";
      micFailed = e instanceof ApiError ? e : msg(e);
    } finally {
      turning = false;
    }
  }
  let opening: AbortController | undefined; // from the tap until it listens
  async function speak() {
    if (mic) return mic.stop();
    if (opening) return;
    const halt = (opening = new AbortController());
    micFailed = micAway = "";
    // Said before anyone speaks for nothing (E-700); if it cannot be read,
    // the recording's own answer says it.
    away((await api.GET("/v0/extras").catch(() => undefined))?.data ?? []);
    if (micAway || halt.signal.aborted) return void (opening = undefined);
    const base = draft ? `${draft.trimEnd()} ` : "";
    try {
      mic = await listen({
        heard: (done, growing) => (draft = `${base}${done}${growing}`),
        writing: () => {},
        end: (failure) => {
          mic = null;
          if (failure) micFailed = failure;
          input?.focus();
        },
      }, halt.signal);
    } catch (e) {
      if (!halt.signal.aborted) micFailed = msg(e);
    } finally {
      opening = undefined;
    }
  }
  $effect(() => () => (opening?.abort(), mic?.cancel()));

  // A person instead of the agent (E-556): the question goes on with what
  // the agent understood and checked, so nobody tells it twice.
  type Hand = { t?: S["Task"]; admins?: string[]; host?: S["Hosting"]["plan"]; failed?: unknown; busy?: "admins" | "support"; done?: { to: "admins" | "support"; names: string[] }; sendFailed?: unknown };
  let hand = $state<Hand | null>(null);
  async function human() {
    opt = false;
    hand = {};
    if (!task) return;
    try {
      // Who is no admin hands on to the admins, whoever they are (E-892).
      if (!admin) return void (hand = { t: must(await api.GET("/v0/tasks/{name}", { params: { path: { name: task } } })) });
      const [x, users, hosting] = await Promise.all([api.GET("/v0/tasks/{name}", { params: { path: { name: task } } }).then(must), api.GET("/v0/users").then(must), api.GET("/v0/hosting").then(must)]);
      // Who the API mails: every other active admin with an address.
      const admins = users.filter((u) => u.active && u.email && !u.machine && u.groups.includes("cell-admins") && u.username !== me()).map((u) => u.name || u.username);
      hand = { t: x, admins, host: hosting.plan };
    } catch (e) {
      hand = { failed: e };
    }
  }
  async function handOver(to: "admins" | "support") {
    if (!hand || !task) return;
    hand.busy = to;
    hand.sendFailed = undefined;
    try {
      const r = must(await api.POST("/v0/tasks/{name}/handover", { params: { path: { name: task } }, body: { to } }));
      hand.done = { to: r.to, names: r.names };
    } catch (e) {
      hand.sendFailed = e;
    } finally {
      hand.busy = undefined;
    }
  }
  // Deleting it for good (E-1078): one question, right here, and nothing of it
  // is left. What came of it stays.
  let parting = $state<{ busy?: boolean; failed?: unknown } | null>(null);
  let deleted = $state(false);
  const whose = $derived(t && t.requester.kind === "Human" && t.requester.name !== me() ? personName(t.requester.name) : "");
  async function part() {
    parting = { busy: true };
    try {
      must(await api.DELETE("/v0/tasks/{name}", { params: { path: { name: task } } }));
      draft = "";
      files = [];
      hand = parting = null;
      deleted = true;
      task = "";
      say("The conversation is deleted.");
      ongone?.();
    } catch (e) {
      parting = { failed: e };
    }
  }
  // It opens below what one was reading, and the box covers the end of it.
  const sight = (el: HTMLElement) => el.scrollIntoView({ block: "center" });
  // And whoever goes by keyboard or ear is at the question, not yet at its yes.
  const here = (el: HTMLElement) => (sight(el), el.focus({ preventScroll: true }));
  const STATUS = { confirmed: "Confirmed", suspected: "Suspected", ruledOut: "Ruled out" } as const;
  const and = (n: string[]) => (n.length > 2 ? `${n.slice(0, -1).join(", ")} and ${n.at(-1)}` : n.join(" and "));

  // What one may say next: before the first question what people often ask
  // here; after an answer what follows from it, as the agent says it, else
  // what it said it did not look at.
  const follow = $derived(
    !t || running(t) || choices.length || waits.length ? [] : t.answer?.followUps?.length ? t.answer.followUps : (t.answer?.unchecked ?? []).slice(0, 2).map((x) => `Look at this too: ${x.charAt(0).toLowerCase()}${x.slice(1)}`),
  );
  const ideas = $derived(sending || closed || pending || parting ? [] : task ? follow : suggest);

  $effect(() => {
    mood = mic ? "listen" : sending || (t && running(t) && !t.waits && (t.phase === "Running" || ask.brain)) ? "think" : sendFailed || (t?.phase === "Failed" && !t.stopped) ? "sorry" : choices.length || waits.length ? "ask" : t?.answer?.receipt?.outcome === "worked" ? "happy" : draft ? "listen" : task ? "neutral" : "hello";
  });

  /** Listens at once: the microphone of the line at the bottom of a phone. */
  export const hear = () => (mic ? undefined : speak());
  /** Starts the box with words; send sends them at once. */
  export function put(text: string, now = false) {
    draft = text;
    if (now && text.trim()) void send();
    else queueMicrotask(() => input?.focus());
  }
  export const focus = () => input?.focus();
  /** Brings a person in, from outside the conversation. */
  export const person = () => void human();

  const placeholderNow = $derived(
    mic ? "I am listening …" : t && running(t) ? "Add something …" : asking ? "Answer me …" : task ? "Ask me more …" : placeholder,
  );
</script>

{#snippet q(raw: string, by = "", files: { id: string; name: string; mediaType: string }[] = [], next = false, platform = false)}
  {@const x = spoken(raw, platform)}
  {#if x.tap}
    <!-- What a tap did is no message of theirs (E-1283). -->
    <p class="tk-n"><Icon name="check" size={13} /><span>{#if by && by !== me()}{Whom(by)}: {/if}{x.text}</span></p>
  {:else}
  <div class="tk-q" class:next>
    {#if by && by !== me()}<small>{Whom(by)}</small>{/if}
    {x.text}
    {#if x.tech}<details><summary>With the technical text</summary><pre class="mono">{x.tech}</pre></details>{/if}
    {#if files.length}<Files {task} files={files.map((x) => ({ ...x, mediaType: x.mediaType as S["TaskAttachment"]["mediaType"] }))} />{/if}
    {#if next}<small>I read it next</small>{/if}
  </div>
  {/if}
{/snippet}

{#snippet opened(from: From)}
  {#if from.news}
    {@const n = newsOf(from.text)}
    {@const c = n && f?.changes.find((x) => x.name === n.change)}
    <p class="tk-n"><Icon name={n?.ended === "Succeeded" ? "check" : "log"} size={13} />{#if n}<span>{n.ended === "Succeeded" ? "Went through" : "Did not go through"}: <a class="lk" href={itemPath("/changes", n.change)}>{c ? headline(c, f!.title(c.app)) : `the change to ${f!.title(n.app)}`}</a></span>{:else}<span>{heard(from.text)}</span>{/if}</p>
  {:else if from.first && !byPerson}
    {#if at !== "page"}<p class="tk-n"><span>{line(t!, f!.title(t!.app))}</span></p>{/if}
  {:else}{@render q(from.first ? t!.input : from.text, from.by || (from.first ? t!.requester.name : ""), from.files, false, from.platform)}{/if}
{/snippet}

{#snippet told(all: string[])}
  {#each all as x, i (i)}<div class="tx"><Prose text={x} /></div>{/each}
{/snippet}

{#snippet letter()}
  {#if f && t?.letter && drawn}{@const { Advice } = drawn}<Advice {f} a={t.letter.answer} letter taken={t.letter.taken} {closed} onreply={reply} />{/if}
{/snippet}

{#snippet dots(label = "")}
  <span class="tk-dots" role="status" aria-label={label || "The agent is thinking"}><i></i><i></i><i></i></span>
{/snippet}

<!-- svelte-ignore a11y_no_static_element_interactions -->
<div
  class="tk tk-{at}"
  {@attach at === "page" ? holds(`task/${task}`, stands, 320) : undefined}
  class:over
  ondragover={(e) => carries(e) && (e.preventDefault(), (over = true))}
  ondragleave={(e) => !e.currentTarget.contains(e.relatedTarget as Node | null) && (over = false)}
  ondrop={(e) => ((over = false), carries(e) && (e.preventDefault(), add(e.dataTransfer!.files)))}
>
  <div class="tk-th">
    {#if seen}<p class="tk-n"><Icon name="eye" size={13} /><span>{seen}</span></p>{/if}
    {#if before && !task && !pending}{@render before()}{/if}
    {#if deleted && !task && !pending}<div class="tk-a"><span class="tx">Our conversation is deleted, every word and file of it. What can I do for you now?</span></div>
    {:else if !task && !pending && at === "dock" && !ask.brain && !about}<div class="tk-a"><NoAI /></div>
    {:else if first && !task && !pending}<div class="tk-a"><span class="tx">{first}</span></div>{/if}

    {#if !task && pending}
      {@render q(pending)}
      {#if sendFailed}
        <div class="tk-a"><span class="tx">I could not take this on.</span><Failure error={sendFailed.error} doing="handing the question to the agent" onretry={() => send(sendFailed?.text, sendFailed?.typed)} /></div>
      {:else}
        <div class="tk-a"><Trail trail={{ done: [], now: "Reading what you wrote" }} since={new Date().toISOString()} /></div>
      {/if}
    {/if}

    {#if f && t && drawn}
      {@const { Answer, Changed } = drawn}
      {#if t.letter && letterAt < 0}
        <div class="tk-a past"><div class="tx"><Prose text={t.letter.answer.summary} /></div>{@render letter()}</div>
      {/if}
      {#if !t.withheld}
      {#each earlier as turn, i (i)}
        {#if turn.from}{@render opened(turn.from)}{/if}
        {@const did = f.didIn(turn.start, thread[i + 1]?.start)}
        {@const goesOn = !turn.outcome && !!thread[i + 1]?.from?.during}
        {#if !goesOn || turn.told.length || did.length}
        <div class="tk-a past">
          {@render told(turn.told)}
          {#if turn.outcome}<div class="tx"><Prose text={turn.outcome.text} /></div>{:else if !goesOn}<span class="tx mute">That turn ended without an answer.</span>{/if}
          {#if i === letterAt}{@render letter()}{/if}
          {#each did as go (go[0]!.id)}<Changed {go} title={f.title} onback={() => f!.load()} />{/each}
        </div>
        {/if}
      {/each}
      {#if current?.from}{@render opened(current.from)}
      {:else if !thread.length && t.input}{@render opened({ by: "", text: "", files: t.attachments ?? [], at: t.createdAt, first: true, news: false })}{/if}
      {#if unread}{@render q(unread.text, unread.by, unread.attachments ?? [], true)}{/if}

      {#key running(t)}
      <div class="tk-a" class:came={!running(t)}>
        {@render told(current?.told ?? [])}
        {#if t.waits?.reason === "budget"}
          {@const ahead = Date.parse(t.waits.until) > Date.now()}
          <span class="tx" role="status">{#if !ahead}There is AI budget again. I go on in a moment, where I was.{:else if admin}The AI budget for this month is used up, so this waits. As soon as you raise it, I go on where I was. Otherwise I go on by myself on {dayMonth(t.waits.until)}.{:else}The AI budget for this month is used up, so this waits. The people who look after your IT know about it: as soon as they raise it, I go on where I was. Otherwise I go on by myself on {dayMonth(t.waits.until)}.{/if}</span>
          {#if ahead}
            <div class="btns">
              {#if raise}<button type="button" class="b sm p" disabled={raising} onclick={() => more(raise!)}>{raise.label}</button>{/if}
              {#if admin}<a class="b sm" class:p={!raise} href="/ai">See the budget</a>{/if}
              {#if !closed}<button type="button" class="b sm" disabled={stopping} onclick={stop}>{stopping ? "Stopping" : "Stop"}</button>{/if}
            </div>
          {/if}
          {#if raiseFailed}<Failure error={raiseFailed} doing="raising the budget" onretry={raise && (() => more(raise!))} />{/if}
          {#if stopFailed}<Failure error={stopFailed} doing="stopping the agent" />{/if}
        {:else if t.waits}
          {@const need = ["refused", "credit", "unknown"].includes(t.waits.reason)}
          <span class="tx" role="status">I wait for {t.waits.for}. {Date.parse(t.waits.until) > Date.now() ? `At ${clock24(t.waits.until)}` : "In a moment"} I try again by myself and go on where I was.{need ? (admin ? "" : " The people who look after your IT know about it.") : " You need to do nothing."}</span>
          <div class="btns">
            {#if need && admin}<a class="b sm p" href="/ai">See what to do</a>{:else if admin && t.waits.reason === "limit"}<a class="b sm p" href="/ai">See the limit</a>{/if}
            {#if !closed}<button type="button" class="b sm" disabled={sending} onclick={() => send("Try again now")}>Try now</button><button type="button" class="b sm" disabled={stopping} onclick={stop}>{stopping ? "Stopping" : "Stop"}</button>{/if}
          </div>
          {#if stopFailed}<Failure error={stopFailed} doing="stopping the agent" />{/if}
        {:else if t.phase === "Pending" && !ask.brain}
          <NoAI asked {stopping} onstop={closed ? undefined : stop} />
          {#if stopFailed}<Failure error={stopFailed} doing="stopping the agent" />{/if}
        {:else if t.phase === "Pending" && admin}
          <Waking since={t.reply?.at ?? t.createdAt}><Trail trail={path!} since={work[0]?.start ?? t.reply?.at ?? t.createdAt} {stopping} onstop={closed ? undefined : stop} /></Waking>
          {#if stopFailed}<Failure error={stopFailed} doing="stopping the agent" />{/if}
        {:else if running(t)}
          <Trail trail={path!} since={work[0]?.start ?? t.reply?.at ?? t.createdAt} until={t.goesOnUntil} {stopping} onstop={closed ? undefined : stop} />
          {#if f.heard.text}<div class="tx streaming"><Prose text={f.heard.text} /></div>{/if}
          {#if stopFailed}<Failure error={stopFailed} doing="stopping the agent" />{/if}
        {:else if t.phase === "Failed" && !t.answer && t.result && !t.stopped}
          <span class="tx">I could not finish this.</span>
          <Failure error={t.result} doing="answering" />
        {:else if said}
          <div class="tx"><Prose text={said} known={[]} /></div>
        {:else if t.stopped}
          <span class="tx mute">{stopped(t.stopped)}</span>
        {:else}
          <span class="tx mute">I left no answer.</span>
        {/if}
        {#if t.stopped && said}<span class="tk-n">{stopped(t.stopped)}</span>{/if}
        {#if choices.length}
          <div class="btns pick" role="group" aria-label="Answer with one click">
            {#each choices as c, i (i)}<button type="button" class="b sm" class:p={i === 0} disabled={sending} onclick={() => send(c)}>{c}</button>{/each}
          </div>
        {/if}
        <Answer {f} {admin} {closed} text={said} at={current?.outcome?.seq} steps={steps} from={current?.start} took={current ? lasted({ start: work[0]!.start, end: current.end }) : ""} onabout={(x) => put(x)} onreply={reply} />
      </div>
      {/key}
      {#each queued as x, i (i)}{@render q(x.text, x.by, x.attachments ?? [], true)}{/each}
      {/if}
    {:else if f?.failed}
      <div class="tk-a"><Failure error={f.failed} doing="loading the conversation" onretry={() => f?.load()} /></div>
    {:else if undrawn}
      <div class="tk-a"><Failure error={new ApiError({ error: "I could not open our conversation.", code: "", detail: "Your cell did not send all of it. Nothing that was said is lost.", raw: TALK.why })} doing="opening the conversation" onretry={bring} /></div>
    {:else if task}
      <div class="tk-a">{@render dots("Loading the conversation")}</div>
    {/if}

    {#if task && sendFailed}
      <div class="tk-a"><Failure error={sendFailed.error} doing="sending your message" onretry={() => send(sendFailed?.text, sendFailed?.typed)} /></div>
    {/if}

    {#if hand}
      {@render q("I would like to talk to a person")}
      <div class="tk-a">
        {#if !task}
          <span class="tx">Tell me in a sentence what it is about, so I can pass it on.</span>
        {:else if hand.failed}
          <Failure error={hand.failed} doing="getting ready to bring in a person" onretry={human} />
        {:else if !hand.t}
          {@render dots("Getting it ready")}
        {:else}
          {@const a = hand.t.answer}
          <span class="tx">{hand.done ? (hand.done.to === "admins" ? `${and(hand.done.names)} ${hand.done.names.length === 1 ? "has" : "have"} it now: a mail with your question, what I understood and checked, and a link to our conversation.` : `${and(hand.done.names)} got the same mail. They read our conversation once you give them access under Settings.`) : admin ? "Whom shall I bring in?" : "Gladly. I pass on what it is about."}</span>
          <div class="tk-card tk-hand" use:sight>
            <span class="cap2">What I pass on</span>
            <q>{spoken(hand.t.input).text}</q>
            <ul>
              {#if a?.understood}<li>Understood as: {a.understood}</li>{/if}
              {#each a?.findings ?? [] as x, i (i)}<li>{STATUS[x.status]}: {x.claim}</li>{/each}
              {#if !a?.understood && !a?.findings?.length}<li>Nothing checked yet. I pass the question on as you asked it.</li>{/if}
            </ul>
            <div class="who">
              <span class="fa"><Icon name="team" size={15} /></span>
              {#if admin}<span class="nm">{hand.admins?.length ? and(hand.admins) : "Your other admins"}<small>{hand.admins?.length ? "Your admins, by mail" : "No other admin has a mail address yet"}</small></span>
              {:else}<span class="nm">{hand.done ? and(hand.done.names) : "The people who look after your IT"}<small>By mail</small></span>{/if}
              {#if hand.done?.to === "admins"}<Ok text={hand.done.names.length === 1 ? "Has it" : "They have it"} />{:else if !admin || hand.admins?.length}<button type="button" class="b sm" disabled={!!hand.busy} onclick={() => handOver("admins")}>Bring in</button>{/if}
            </div>
            {#if hand.host}
              <div class="who">
                <span class="fa"><Icon name="user" size={15} /></span>
                <span class="nm">Support of {hand.host.name}<small>People at your host, by mail</small></span>
                {#if hand.done?.to === "support"}<Ok text="Has it" />{:else}<button type="button" class="b sm" disabled={!!hand.busy} onclick={() => handOver("support")}>Bring in</button>{/if}
              </div>
            {/if}
            {#if hand.done?.to === "support"}<a class="lk" href="/me">Give access ›</a>{/if}
            {#if admin && !hand.admins?.length && !hand.host}<p class="cap">Nobody else can be reached from here yet. Give a second person admin rights under <a class="lk" href="/team">Team</a>, or let the person who supports you in under <a class="lk" href="/me">Settings</a>.</p>{/if}
          </div>
          {#if hand.sendFailed}<Failure error={hand.sendFailed} doing="bringing in a person" />{/if}
        {/if}
      </div>
    {/if}

    {#if parting && t}
      {@render q("Delete this conversation")}
      <div class="tk-a tk-end" tabindex="-1" role="group" aria-label="Delete this conversation?" use:here>
        <span class="tx">{whose ? `This deletes the conversation of ${whose} for good: every word, every file and every step in it. It cannot be restored. What I changed for ${whose} stays as it is.` : "This deletes our conversation for good: every word, every file and every step in it. It cannot be restored. What I changed for you stays as it is."}</span>
        {#if parting.failed}<Failure error={parting.failed} doing="deleting the conversation" />{/if}
        <div class="btns">
          <button type="button" class="b sm" class:p={!parting.failed} disabled={!!parting.busy} onclick={part}>{parting.busy ? "Deleting it …" : parting.failed ? "Try again" : "Delete it for good"}</button>
          <button type="button" class="b sm" disabled={!!parting.busy} onclick={() => ((parting = null), input?.focus())}>Keep it</button>
        </div>
      </div>
    {/if}
  </div>

  {#if ideas.length || (lead && !task && !pending)}
    <div class="tk-sug" class:next={!!task} role="group" aria-label={task ? "What you may want next" : "What people often ask here"}>{#if lead && !task && !pending}{@render lead()}{/if}{#each ideas as s, i}<button type="button" style:--i={i} onclick={() => send(s)}>{s}</button>{/each}</div>
  {/if}

  {#if after && !task && !pending}{@render after()}{/if}

  {#if !stands && at === "page"}
    <!-- The box comes with the words above it, else it would run away from who wants to write. -->
  {:else if closed}
    <p class="tk-n"><span>{#if t?.withheld}{personName(t.requester.name)} answered this letter. What we wrote since stays between the two of us: I opened something only they may read, such as a mail or a file. Do you want one of these done, or to ask about it?{:else if t?.readOnly}{t.readOnlyWhy}{:else}Only {personName(t?.requester.name ?? "")} replies here: the conversation read what only they read.{/if}{#if (t?.withheld || t?.readOnly) && ask.can}{" "}<button type="button" class="lk" onclick={() => ask.open()}>Start a new conversation</button>{/if}{" "}<button type="button" class="lk" onclick={() => (parting = {})}>Delete this conversation</button></span></p>
  {:else}
    <div class="tk-box">
      {#if opt}
        <div class="tk-opt">
          {#if !task}
            <Seg label="How thoroughly" options={[["low", "Quick"], ["medium", "Normal"], ["high", "Thorough"]]} bind:value={depth} />
            {#if fast || (models?.length ?? 0) > 1}
              <select class="tk-sel" aria-label="Model for this task" bind:value={model}>
                <option value="">Usual model</option>
                {#if fast}<option value="fast">Fast model, for short work</option>{/if}
                {#if (models?.length ?? 0) > 1}{#each models ?? [] as m (m)}<option value={m}>{m}</option>{/each}{/if}
              </select>
            {/if}
          {/if}
          <button type="button" class="tk-att" onclick={() => picker?.click()}><Icon name="clip" size={14} />Add a file</button>
          <button type="button" class="tk-att" onclick={human}><Icon name="team" size={14} />Talk to a person</button>
          {#if t}<button type="button" class="tk-att" onclick={() => ((opt = false), (parting = {}))}><Icon name="x" size={14} />Delete this conversation</button>{/if}
          <input bind:this={picker} type="file" multiple {accept} class="vh" tabindex="-1" aria-hidden="true" onchange={(e) => (add(e.currentTarget.files), (e.currentTarget.value = ""))} />
        </div>
      {/if}
      {#if files.length || (bound && !task && at === "dock")}
        <div class="tk-files">
          {#if bound && !task && at === "dock"}<span class="chip">About {bound.about.title}<button type="button" aria-label="Not about {bound.about.title}" onclick={() => ((dropped = item), input?.focus())}><Icon name="x" size={12} /></button></span>{/if}
          {#each files as x, i (i)}
            <span class="chip" class:bad={!!x.error} title={x.error}>{x.file.name}{x.error ? ": not sent" : x.id ? "" : " …"}<button type="button" aria-label="Remove {x.file.name}" onclick={() => files.splice(i, 1)}><Icon name="x" size={12} /></button></span>
          {/each}
        </div>
        {#each files.filter((x) => x.error) as x (x)}<Notice kind="note">{x.error}</Notice>{/each}
      {/if}
      <form class="tk-in" class:rec={!!mic} onsubmit={(e) => (e.preventDefault(), send())}>
        {#if face}<Mascot {mood} size={24} />{/if}
        <textarea bind:this={input} bind:value={draft} rows="1" autocomplete="off" enterkeyhint="send" placeholder={placeholderNow} aria-label="Message to the agent" aria-invalid={long} onfocus={() => TALK.bring()} onpaste={paste} onkeydown={(e) => e.key === "Enter" && !e.shiftKey && !e.isComposing && (e.preventDefault(), send())}></textarea>
        {#if canSpeak}
          <button type="button" class="tk-b mic" class:on={!!mic} aria-label={mic ? "Stop listening" : "Speak"} aria-pressed={!!mic} onclick={speak}>
            {#if mic}<span class="wavebar" aria-hidden="true"><i></i><i></i><i></i><i></i></span>{:else}<Icon name="mic" />{/if}
          </button>
        {/if}
        <button type="button" class="tk-b" class:on={opt} aria-label={task ? "A file, a person, delete the conversation" : admin ? "How thoroughly, model, files, a person" : "How thoroughly, files, a person"} aria-expanded={opt} onclick={() => (opt = !opt)}><Icon name="opt" /></button>
        <button type="submit" class="tk-b send" aria-label="Send" disabled={!draft.trim() || sending || long || uploading}><Icon name="up" /></button>
      </form>
      {#if long}<Notice kind="note">That is more than {MAX_ASK} characters. Say it shorter, or add it as a file.</Notice>{/if}
      {#if micFailed instanceof ApiError}<Failure error={micFailed} doing="using voice input" />{:else if micFailed}<Notice kind="note">{micFailed}</Notice>{:else if micAway}<p class="tk-n" role="status">{micAway} {#if micOff}<button type="button" class="b" disabled={turning} onclick={voiceOn}>{turning ? "One moment …" : "Turn it on"}</button>{:else if admin}<a class="lk" href="/machines">See Machines ›</a>{/if}</p>{/if}
    </div>
  {/if}
</div>
