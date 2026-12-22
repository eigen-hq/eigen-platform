<script lang="ts">
  // A conversation with the agent (E-561), as the design draws it: the
  // person's words on the right, the agent's as plain text with what it
  // needs from you right under them, then ideas what to ask, and the box.
  // The first message makes a task; everything after is a reply to it, so
  // the agent keeps what was said (E-99) and reads a message sent while it
  // works before its next step (E-218). The dock, the ask band of a page and
  // the Agents page all show it.
  import { setContext, type Snippet } from "svelte";
  import { api, ApiError, must, signedIn } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import { accept, MAX_FILES, upload } from "../../lib/attach";
  import { reader, type Reading } from "../../lib/readaloud";
  import { plain } from "../../lib/prose";
  import { failureSays, MAX_ASK, task as line } from "../../lib/task";
  import { turns } from "../../lib/thread";
  import { ask } from "../../shell/ask.svelte";
  import { voiceAway } from "../../lib/extras";
  import { canSpeak, listen, type Listening } from "../../lib/voice";
  import Failure from "../../lib/ui/Failure.svelte";
  import Notice from "../../lib/ui/Notice.svelte";
  import Files from "../../lib/ui/Files.svelte";
  import { pathOf, type Bound } from "../../lib/item";
  import Prose from "../../lib/ui/Prose.svelte";
  import Icon from "../Icon.svelte";
  import Mascot from "../Mascot.svelte";
  import type { Mood } from "../mascot";
  import Ok from "../page/Ok.svelte";
  import Answer from "./Answer.svelte";
  import { proposed } from "./proposal";
  import { Followed, running } from "./follow.svelte";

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
    admin = false,
    before,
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
    admin?: boolean;
    /** What goes first in the thread, such as something the agent noticed. */
    before?: Snippet;
  } = $props();

  // A failure in here needs no button to the agent: the box is right below.
  setContext("talk", true);

  const me = () => signedIn()?.username ?? "";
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
  const stopped = (s: { by: string; why?: string }) => (s.why ? `Nothing is left to decide: ${s.why}.` : `Stopped by ${s.by}.`);
  const asking = $derived(!!t && t.phase === "WaitingForInput" && !f?.toAgent);
  const choices = $derived(asking && !closed && current?.outcome?.kind === "ask" ? current.outcome.options : []);
  // What the agent does right now: its latest call, in words.
  const doing = $derived.by(() => {
    const s = current?.steps.findLast((x) => x.kind === "call");
    return s && s.kind === "call" ? s.label : "";
  });
  const waits = $derived(!!t && (proposed(t) && !t.proposal?.sent || t.rights.some((r) => r.state === "open") || t.todos.some((d) => d.state === "open")));

  // The words of the agent's latest turn: the answer's summary, else what it said.
  const said = $derived.by(() => {
    if (!t || running(t)) return "";
    if (t.answer) return t.answer.summary;
    if (current?.outcome) return current.outcome.text;
    // A question the agent waits on, or its answer as text.
    return t.phase === "Succeeded" || t.phase === "WaitingForInput" ? t.result : "";
  });

  // A brief from a person is their question; any other is what started the task.
  const asked = (text: string) => failureSays(text).replace(/\n\n\((Asked about|Asked on the console page|Asked from) [^\n]*\)\s*$/, "").trim();
  const byPerson = $derived(!!t && t.kind === "ask" && t.requester.kind === "Human");

  // The box: words, how thoroughly, which model, files, voice.
  let draft = $state("");
  let input = $state<HTMLInputElement>();
  let opt = $state(false);
  let depth = $state<"low" | "medium" | "high">("medium");
  let model = $state("");
  // The model a new task asks for (E-280): the usual one, the fast one for
  // short work (E-485), or one provider's. Shown once there is a choice.
  let models = $state<string[] | null>(null);
  let fast = $state(false);
  $effect(() => {
    if (!opt || task || models) return;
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
  const words = $derived(item && item === dropped ? "" : about);
  // What the task is about, with the way back to it; the task's own page shows it itself.
  const subject = $derived(t?.about && { title: t.about.title, href: pathOf(t.about) });
  let sending = $state(false);
  // What was sent before the task existed, and why it did not go.
  let pending = $state("");
  let sendFailed = $state<{ text: string; error: unknown } | null>(null);
  const long = $derived([...draft].length > MAX_ASK);

  type Chip = { file: File; id?: string; error?: string };
  let files = $state<Chip[]>([]);
  let picker = $state<HTMLInputElement>();
  const uploading = $derived(files.some((x) => !x.id && !x.error));
  function add(list: FileList | null) {
    for (const file of list ?? []) {
      if (files.length >= MAX_FILES) break;
      files.push({ file });
      const mine = files[files.length - 1]!;
      upload(file)
        .then((a) => (mine.id = a.id))
        .catch((e: unknown) => (mine.error = msg(e)));
    }
  }

  async function send(words = draft) {
    const text = words.trim();
    if (!text || sending || long || uploading || closed) return;
    mic?.cancel();
    const attachments = files.flatMap((x) => (x.id ? [x.id] : []));
    const extra = attachments.length ? { attachments } : {};
    sending = true;
    sendFailed = null;
    draft = "";
    try {
      if (task) {
        must(await api.POST("/v0/tasks/{name}/reply", { params: { path: { name: task } }, body: { text, ...extra } }));
        await f?.load();
      } else {
        pending = text;
        const made = must(await api.POST("/v0/tasks", { body: { kind: "ask", input: words && !bound ? `${text}\n\n(Asked about ${words})` : text, ...bound, effort: depth, ...(model && { model }), ...extra } }));
        task = made.name;
      }
      files = [];
    } catch (e) {
      sendFailed = { text, error: e };
      draft ||= text;
    } finally {
      sending = false;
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
  let opening: AbortController | undefined; // from the tap until it listens
  async function speak() {
    if (mic) return mic.stop();
    if (opening) return;
    const halt = (opening = new AbortController());
    micFailed = micAway = "";
    // Said before anyone speaks for nothing (E-700); if it cannot be read,
    // the recording's own answer says it.
    micAway = voiceAway((await api.GET("/v0/extras").catch(() => undefined))?.data ?? []);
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

  // Read aloud (E-210): the voice in the cell reads the answer.
  let reading = $state<Reading>({ playing: false, fetching: false, held: false, failed: "" });
  const read = reader(
    async (text, signal) => must(await api.POST("/v0/speech", { body: { text: text.slice(0, 5000) }, parseAs: "blob", signal })),
    (r) => (reading = r),
  );
  $effect(() => read.hush);

  // A person instead of the agent (E-556): the question goes on with what
  // the agent understood and checked, so nobody tells it twice.
  type Hand = { t?: S["Task"]; admins?: string[]; host?: S["Hosting"]["plan"]; failed?: unknown; busy?: "admins" | "support"; done?: { to: "admins" | "support"; names: string[] }; sendFailed?: unknown };
  let hand = $state<Hand | null>(null);
  async function human() {
    opt = false;
    hand = {};
    if (!task) return;
    try {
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
  const STATUS = { confirmed: "Confirmed", suspected: "Suspected", ruledOut: "Ruled out" } as const;
  const and = (n: string[]) => (n.length > 2 ? `${n.slice(0, -1).join(", ")} and ${n.at(-1)}` : n.join(" and "));

  // Suggestions: only before the first question, or once the agent is done and asks nothing.
  const used = $derived(new Set([pending, t ? asked(t.input) : "", ...thread.flatMap((x) => (x.from ? [asked(x.from.text)] : []))]));
  const ideas = $derived(suggest.filter((s) => !used.has(s)));
  const showIdeas = $derived(ideas.length > 0 && !sending && !closed && (!task || (!!t && !running(t) && !choices.length && !waits)));

  $effect(() => {
    mood = mic ? "listen" : sending || (t && running(t)) ? "think" : sendFailed || (t?.phase === "Failed" && !t.stopped) ? "sorry" : choices.length || waits ? "ask" : t?.answer?.receipt?.outcome === "worked" ? "happy" : draft ? "listen" : task ? "neutral" : "hello";
  });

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
    mic ? "I am listening …" : t && running(t) ? "Add something, I read it before my next step …" : asking ? "Answer me …" : task ? "Ask more, or tell me what to do next …" : placeholder,
  );
</script>

{#snippet q(text: string, by = "", files: { id: string; name: string; mediaType: string }[] = [], next = false)}
  <div class="tk-q" class:next>
    {#if by && by !== me()}<small>{by}</small>{/if}
    {text}
    {#if files.length}<Files {task} files={files.map((x) => ({ ...x, mediaType: x.mediaType as S["TaskAttachment"]["mediaType"] }))} />{/if}
    {#if next}<small>I read it next</small>{/if}
  </div>
{/snippet}

{#snippet dots(label = "")}
  <span class="tk-dots" role="status" aria-label={label || "The agent is thinking"}><i></i><i></i><i></i></span>
{/snippet}

<div class="tk tk-{at}">
  <div class="tk-th" aria-live="polite">
    {#if before}{@render before()}{/if}
    {#if first && !task && !pending && ask.brain}<div class="tk-a"><span class="tx">{first}</span></div>{/if}

    {#if !task && pending}
      {@render q(pending)}
      {#if sendFailed}
        <div class="tk-a"><span class="tx">I could not take this on.</span><Failure error={sendFailed.error} doing="handing the question to the agent" onretry={() => send(sendFailed?.text)} /></div>
      {:else}
        <div class="tk-a">{@render dots("The agent is reading")}</div>
      {/if}
    {/if}

    {#if f && t}
      {#if subject && at !== "page"}<p class="tk-n">About {#if subject.href}<a class="lk" href={subject.href}>{subject.title}</a>{:else}{subject.title}{/if}</p>{/if}
      {#each earlier as turn, i (i)}
        {#if turn.from}
          {#if turn.from.news}<p class="tk-n">News from the platform: {turn.from.text}</p>
          {:else if turn.from.first && !byPerson}{#if at !== "page"}<p class="tk-n">{line(t, f.title(t.app))}</p>{/if}
          {:else}{@render q(turn.from.first ? asked(turn.from.text) : turn.from.text, turn.from.by, turn.from.files)}{/if}
        {/if}
        <div class="tk-a">
          {#if turn.outcome}<div class="tx"><Prose text={turn.outcome.text} /></div>{:else}<span class="tx mute">That turn ended without an answer.</span>{/if}
        </div>
      {/each}
      {#if current?.from}
        {#if current.from.news}<p class="tk-n">News from the platform: {current.from.text}</p>
        {:else if current.from.first && !byPerson}{#if at !== "page"}<p class="tk-n">{line(t, f.title(t.app))}</p>{/if}
        {:else}{@render q(current.from.first ? asked(current.from.text) : current.from.text, current.from.by, current.from.files)}{/if}
      {:else if !thread.length && t.input}
        {#if byPerson}{@render q(asked(t.input))}{:else if at !== "page"}<p class="tk-n">{line(t, f.title(t.app))}</p>{/if}
      {/if}
      {#if unread}{@render q(unread.text, unread.by, unread.attachments ?? [], true)}{/if}

      <div class="tk-a">
        {#if running(t)}
          <div class="tk-live">
            {@render dots()}
            {#if doing}<span class="doing">{doing}</span>{/if}
            {#if !closed}<button type="button" class="b sm q" disabled={stopping} onclick={stop}>{stopping ? "Stopping" : "Stop"}</button>{/if}
          </div>
          {#if f.heard.text}<div class="tx streaming"><Prose text={f.heard.text} /></div>{/if}
          {#if stopFailed}<Failure error={stopFailed} doing="stopping the agent" />{/if}
        {:else if t.phase === "Failed" && !t.answer && t.result && !t.stopped}
          <span class="tx">I could not finish this.</span>
          <Failure error={t.result} doing="answering" />
        {:else if said}
          <div class="tx"><Prose text={said} known={[]} /></div>
          {#if admin}
            <button type="button" class="tk-say" aria-label={reading.playing ? "Stop reading" : "Read aloud"} disabled={reading.fetching} onclick={() => read.toggle(plain(said))}><Icon name={reading.playing ? "x" : "chat"} size={13} />{reading.fetching ? "Getting the voice" : reading.playing ? "Stop reading" : "Read aloud"}</button>
            {#if reading.failed}<Notice kind="note">{reading.failed}</Notice>{/if}
          {/if}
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
        <Answer {f} {admin} {closed} onabout={(x) => put(x)} onreply={reply} />
      </div>
      {#each queued as x, i (i)}{@render q(x.text, x.by, x.attachments ?? [], true)}{/each}
    {:else if f?.failed}
      <div class="tk-a"><Failure error={f.failed} doing="reading the conversation" onretry={() => f?.load()} /></div>
    {:else if task}
      <div class="tk-a">{@render dots("Reading the conversation")}</div>
    {/if}

    {#if task && sendFailed}
      <div class="tk-a"><Failure error={sendFailed.error} doing="sending your message" onretry={() => send(sendFailed?.text)} /></div>
    {/if}

    {#if hand}
      {@render q("I would like to talk to a person")}
      <div class="tk-a">
        {#if !task}
          <span class="tx">Gladly. Tell me in a sentence what it is about first, so I can pass it on and nobody has to ask you again.</span>
        {:else if hand.failed}
          <Failure error={hand.failed} doing="getting ready to bring in a person" onretry={human} />
        {:else if !hand.t}
          {@render dots("Getting it ready")}
        {:else}
          {@const a = hand.t.answer}
          <span class="tx">{hand.done ? (hand.done.to === "admins" ? `${and(hand.done.names)} ${hand.done.names.length === 1 ? "has" : "have"} it now: a mail with your question, what I understood and checked, and a link to our conversation. Nobody has to tell it twice.` : `${and(hand.done.names)} got the same mail. They read our conversation once you let them in under Settings.`) : "Gladly. Whom shall I bring in? I pass on what it is about."}</span>
          <div class="tk-card tk-hand">
            <span class="cap2">What I pass on</span>
            <q>{asked(hand.t.input)}</q>
            <ul>
              {#if a?.understood}<li>Understood as: {a.understood}</li>{/if}
              {#each a?.findings ?? [] as x, i (i)}<li>{STATUS[x.status]}: {x.claim}</li>{/each}
              {#if !a?.understood && !a?.findings?.length}<li>Nothing checked yet. I pass the question on as you asked it.</li>{/if}
            </ul>
            <div class="who">
              <span class="fa"><Icon name="team" size={15} /></span>
              <span class="nm">{hand.admins?.length ? and(hand.admins) : "Your other admins"}<small>{hand.admins?.length ? "Your admins, by mail" : "No other admin has a mail address yet"}</small></span>
              {#if hand.done?.to === "admins"}<Ok text="Has it" />{:else if hand.admins?.length}<button type="button" class="b sm" disabled={!!hand.busy} onclick={() => handOver("admins")}>Bring in</button>{/if}
            </div>
            {#if hand.host}
              <div class="who">
                <span class="fa"><Icon name="user" size={15} /></span>
                <span class="nm">Support of {hand.host.name}<small>People at your host, by mail</small></span>
                {#if hand.done?.to === "support"}<Ok text="Has it" />{:else}<button type="button" class="b sm" disabled={!!hand.busy} onclick={() => handOver("support")}>Bring in</button>{/if}
              </div>
            {/if}
            {#if hand.done?.to === "support"}<a class="lk" href="/me">Let them in ›</a>{/if}
            {#if !hand.admins?.length && !hand.host}<p class="cap">Nobody else can be reached from here yet. Give a second person admin rights under <a class="lk" href="/team">Team</a>, or let the person who supports you in under <a class="lk" href="/me">Settings</a>.</p>{/if}
          </div>
          {#if hand.sendFailed}<Failure error={hand.sendFailed} doing="bringing in a person" />{/if}
        {/if}
      </div>
    {/if}
  </div>

  {#if !ask.brain && !task && at !== "page"}
    <div class="tk-off">{#if face || at === "dock"}<Mascot mood="neutral" size={28} />{/if}<p>I can help here as soon as I have an AI model to think with.</p><a class="b p" href="/ai">Give me one</a></div>
  {:else}
  {#if showIdeas}
    <div class="tk-sug">{#each ideas as s (s)}<button type="button" onclick={() => send(s)}>{s}</button>{/each}</div>
  {/if}

  {#if closed}
    <p class="tk-n">{t?.readOnly ? "This conversation came back from a backup. It reads as it was and no longer goes on." : `Only ${t?.requester.name} replies here: the conversation read what only they read.`}</p>
  {:else}
    <div class="tk-box">
      {#if opt}
        <div class="tk-opt">
          {#if !task}
            <span class="seg2" role="radiogroup" aria-label="How thoroughly">
              {#each [["low", "Quick"], ["medium", "Normal"], ["high", "Thorough"]] as [v, label] (v)}
                <span role="radio" tabindex="0" aria-checked={depth === v} class:on={depth === v} onclick={() => (depth = v as typeof depth)} onkeydown={(e) => (e.key === "Enter" || e.key === " ") && (depth = v as typeof depth)}>{label}</span>
              {/each}
            </span>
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
      {/if}
      <form class="tk-in" class:rec={!!mic} onsubmit={(e) => (e.preventDefault(), send())}>
        {#if face}<Mascot {mood} size={24} />{/if}
        <input bind:this={input} bind:value={draft} type="text" autocomplete="off" enterkeyhint="send" placeholder={placeholderNow} aria-label="Message to the agent" aria-invalid={long} />
        {#if canSpeak}
          <button type="button" class="tk-b mic" class:on={!!mic} aria-label={mic ? "Stop listening" : "Speak"} aria-pressed={!!mic} onclick={speak}>
            {#if mic}<span class="wavebar" aria-hidden="true"><i></i><i></i><i></i><i></i></span>{:else}<Icon name="mic" />{/if}
          </button>
        {/if}
        <button type="button" class="tk-b" class:on={opt} aria-label="How thoroughly, model, files, a person" aria-expanded={opt} onclick={() => (opt = !opt)}><Icon name="opt" /></button>
        <button type="submit" class="tk-b send" aria-label="Send" disabled={!draft.trim() || sending || long || uploading}><Icon name="up" /></button>
      </form>
      {#if long}<Notice kind="note">That is more than {MAX_ASK} characters. Say it shorter, or add it as a file.</Notice>{/if}
      {#if micFailed instanceof ApiError}<Failure error={micFailed} doing="writing down what was said" />{:else if micFailed}<Notice kind="note">{micFailed}</Notice>{:else if micAway}<p class="tk-n" role="status">{micAway} <a class="lk" href="/machines">See Machines ›</a></p>{/if}
    </div>
  {/if}
  {/if}
</div>
