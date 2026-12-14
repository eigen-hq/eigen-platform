<script lang="ts">
  // The agent in the corner (E-552): always in sight, never in the way. A
  // click and the ask bar grows out of it; what the person asks becomes a
  // task, and the agent's answer shows right above, where they can reply.
  // What an agent noticed comes first, once (E-556); the options hold the
  // way to a person, with what was asked and checked (E-555).
  import { tick } from "svelte";
  import Icon from "../ds/Icon.svelte";
  import Mascot from "../ds/Mascot.svelte";
  import type { Mood } from "../ds/mascot";
  import Ok from "../ds/page/Ok.svelte";
  import { api, must, signedIn } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import Failure from "../lib/ui/Failure.svelte";
  import { sentence } from "../lib/soul";
  import Learn from "../pages/me/Learn.svelte";
  import { learning } from "../pages/me/learning.svelte";
  import TaskView from "../views/TaskView.svelte";
  import { ask } from "./ask.svelte";

  type S = components["schemas"];

  let { admin = false, context }: { admin?: boolean; context?: string } = $props();

  let open = $state(false);
  let draft = $state("");
  let depth = $state<"low" | "medium" | "high">("medium");
  let options = $state(false);
  let asked = $state<{ text: string; task?: string; failed?: string }[]>([]);
  let sending = $state(false);
  let input = $state<HTMLInputElement>();

  // Something elsewhere asked to talk: open with its words.
  let seen = 0;
  $effect(() => {
    const r = ask.request;
    if (!r || r.n === seen) return;
    seen = r.n;
    draft = r.text;
    about = r.about;
    open = true;
    if (r.send && r.text.trim()) send();
    else queueMicrotask(() => input?.focus());
  });
  let about = $state<string>();

  const mood = $derived<Mood>(!open ? "logo" : sending ? "think" : draft ? "listen" : asked.length ? "happy" : "hello");

  // What the agents learned from the admins' decisions: said once, when the person opens the dock.
  let idea = $state<S["LearningOffer"] | null>(null);
  let said = $state(false);
  $effect(() => {
    if (admin) learning.load().catch((e: unknown) => console.error("what the agents learned did not load; the dock just asks", e));
  });
  const noticed = $derived(learning.waiting.length > 0 && !said);

  // A person instead of the agent: the newest question goes on, with what the agent understood and checked.
  type Hand = { task?: string; question?: string; t?: S["Task"]; admins?: string[]; host?: S["Hosting"]["plan"]; failed?: unknown; busy?: "admins" | "support"; done?: { to: "admins" | "support"; names: string[] }; sendFailed?: unknown };
  let hand = $state<Hand | null>(null);
  let log = $state<HTMLElement>();
  // The newest message is at the bottom of the conversation.
  const down = () => tick().then(() => log?.scrollTo({ top: log.scrollHeight }));
  async function human() {
    options = false;
    const q = asked.findLast((x) => x.task);
    hand = { task: q?.task, question: q?.text };
    down();
    if (!q?.task) return;
    try {
      const [t, users, hosting] = await Promise.all([api.GET("/v0/tasks/{name}", { params: { path: { name: q.task } } }).then(must), api.GET("/v0/users").then(must), api.GET("/v0/hosting").then(must)]);
      const me = signedIn()?.username;
      // Who the API mails: every other active admin with an address (E-555).
      const admins = users.filter((u) => u.active && u.email && !u.machine && u.groups.includes("cell-admins") && u.username !== me).map((u) => u.name || u.username);
      hand = { ...hand, t, admins, host: hosting.plan };
    } catch (e) {
      hand = { ...hand, failed: e };
    }
    down();
  }
  async function handOver(to: "admins" | "support") {
    if (!hand?.task) return;
    hand.busy = to;
    hand.sendFailed = undefined;
    try {
      const r = must(await api.POST("/v0/tasks/{name}/handover", { params: { path: { name: hand.task } }, body: { to } }));
      hand.done = { to: r.to, names: r.names };
    } catch (e) {
      hand.sendFailed = e;
    } finally {
      hand.busy = undefined;
    }
  }
  const STATUS = { confirmed: "Confirmed", suspected: "Suspected", ruledOut: "Ruled out" } as const;
  const and = (n: string[]) => (n.length > 2 ? `${n.slice(0, -1).join(", ")} and ${n.at(-1)}` : n.join(" and "));

  async function toggle() {
    open = !open;
    if (open && noticed) {
      idea = learning.waiting[0]!;
      said = true;
    }
    if (open) {
      await Promise.resolve();
      input?.focus();
    }
  }

  async function send() {
    const text = draft.trim();
    if (!text || sending) return;
    // By place, not by object: the list holds proxies of what was put in.
    const i = asked.length;
    asked = [...asked, { text }];
    draft = "";
    sending = true;
    try {
      const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", input: about || context ? `${text}\n\n(Asked about ${about ?? context})` : text, effort: depth } }));
      asked[i] = { ...asked[i]!, task: t.name };
    } catch (e) {
      asked[i] = { ...asked[i]!, failed: e instanceof Error ? e.message : String(e) };
    } finally {
      sending = false;
    }
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && open && (open = false)} />

<div class="dock" class:open>
  {#if open && (asked.length || idea || hand)}
    <div class="card" role="log" aria-label="Conversation with the agent" bind:this={log}>
      {#if idea}
        <div class="said"><Mascot mood="ask" size={24} /><p>Before you ask: I noticed something. {sentence(idea.text)}</p></div>
        <Learn offer={idea} quiet />
      {/if}
      {#each asked as q, i (i)}
        <p class="q">{q.text}</p>
        {#if q.failed}
          <p class="fail">I could not take this on: {q.failed}. Try again in a moment, or ask in other words.</p>
        {:else if q.task}
          <div class="a">{#key q.task}<TaskView name={q.task} {admin} embedded />{/key}</div>
        {:else}
          <span class="typing" aria-label="The agent is reading"><i></i><i></i><i></i></span>
        {/if}
      {/each}
      {#if hand}
        <p class="q">I'd like to talk to a person</p>
        {#if !hand.task}
          <p class="said-t">Gladly. Tell me in a sentence what it is about first, so I can pass it on and nobody has to ask you again.</p>
        {:else if hand.failed}
          <Failure error={hand.failed} doing="getting ready to bring in a person" onretry={human} />
        {:else if !hand.t}
          <span class="typing" aria-label="Getting it ready"><i></i><i></i><i></i></span>
        {:else}
          {@const a = hand.t.answer}
          <p class="said-t">{hand.done ? (hand.done.to === "admins" ? `${and(hand.done.names)} ${hand.done.names.length === 1 ? "has" : "have"} it now: a mail with your question, what I understood and checked, and a link to our conversation. Nobody has to tell it twice.` : `${and(hand.done.names)} got the same mail. They read our conversation once you let them in under Settings.`) : "Gladly. Whom shall I bring in? I pass on what it is about."}</p>
          <div class="hand">
            <span class="cap">What I pass on</span>
            <q>{hand.question}</q>
            <ul>
              {#if a?.understood}<li>Understood as: {a.understood}</li>{/if}
              {#each a?.findings ?? [] as f, i (i)}<li>{STATUS[f.status]}: {f.claim}</li>{/each}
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
            {#if !hand.admins?.length && !hand.host}<p class="said-t">Nobody else can be reached from here yet. Give a second person admin rights under <a class="lk" href="/team">Team</a>, or let the person who supports you in under <a class="lk" href="/me">Settings</a>.</p>{/if}
          </div>
          {#if hand.sendFailed}<Failure error={hand.sendFailed} doing="bringing in a person" />{/if}
        {/if}
      {/if}
    </div>
  {/if}
  <div class="row">
    {#if open}
      <div class="bar">
        {#if options}
          <div class="opts">
            <div class="opt" role="radiogroup" aria-label="How thoroughly">
              {#each [["low", "Quick"], ["medium", "Normal"], ["high", "Thorough"]] as [v, t] (v)}
                <button role="radio" aria-checked={depth === v} class:on={depth === v} onclick={() => (depth = v as typeof depth)}>{t}</button>
              {/each}
            </div>
            <button type="button" class="human" onclick={human}>I'd like to talk to a person</button>
          </div>
        {/if}
        <form class="in" onsubmit={(e) => (e.preventDefault(), send())}>
          <input bind:this={input} bind:value={draft} type="text" autocomplete="off" enterkeyhint="send" placeholder="Ask me or give me a task …" aria-label="Message to the agent" />
          <button type="button" class="tb" class:on={options} aria-label="How thoroughly" aria-expanded={options} onclick={() => (options = !options)}><Icon name="opt" /></button>
          <button type="submit" class="tb send" aria-label="Send" disabled={!draft.trim()}><Icon name="up" /></button>
        </form>
      </div>
    {:else}
      <span class="tip" aria-hidden="true">{noticed ? "I noticed something" : "Ask me"}</span>
    {/if}
    <button class="me" aria-label={open ? "Close the conversation" : noticed ? "The agent noticed something" : "Ask the agent"} aria-expanded={open} onclick={toggle}>
      <Mascot {mood} hover={open ? undefined : "hello"} size={32} />
    </button>
  </div>
</div>

<style>
  .dock {
    position: fixed;
    right: var(--s5);
    bottom: var(--s5);
    z-index: 30;
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    gap: 12px;
  }
  .dock.open {
    width: min(440px, calc(100vw - 2 * var(--s5)));
  }
  .row {
    display: flex;
    align-items: flex-end;
    gap: 12px;
  }
  .open .row {
    width: 100%;
  }
  .me {
    width: 56px;
    height: 56px;
    flex: none;
    padding: 9px;
    border-radius: 50%;
    border: 0;
    background: var(--bg-page);
    box-shadow: var(--shadow-lg);
    display: grid;
    place-items: center;
    transition: transform var(--d2) var(--ease), box-shadow var(--d2) var(--ease);
  }
  .me:hover {
    transform: scale(1.05);
  }
  :global(:root[data-gring="1"]) .me {
    border: 3px solid transparent;
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, var(--grad) border-box;
  }
  :global(:root[data-lv][data-gring="1"]) .me {
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, conic-gradient(from var(--ang) in oklch, var(--g1), var(--g2), var(--g3), var(--g4), var(--g1)) border-box;
    animation: ang 20s linear infinite;
    animation-play-state: var(--gplay, running);
    box-shadow: var(--shadow-lg), -9px -7px 26px -8px color-mix(in oklch, var(--g1) var(--glw), transparent), 9px -7px 26px -8px color-mix(in oklch, var(--g2) var(--glw), transparent),
      9px 9px 26px -8px color-mix(in oklch, var(--g3) var(--glw), transparent), -9px 9px 26px -8px color-mix(in oklch, var(--g4) var(--glw), transparent);
  }
  :global(:root[data-lv][data-gring="1"]) :is(.me:hover, .open .me) {
    box-shadow: var(--shadow-lg), -11px -9px 30px -6px color-mix(in oklch, var(--g1) calc(var(--glw) * 1.5), transparent), 11px -9px 30px -6px color-mix(in oklch, var(--g2) calc(var(--glw) * 1.5), transparent),
      11px 11px 30px -6px color-mix(in oklch, var(--g3) calc(var(--glw) * 1.5), transparent), -11px 11px 30px -6px color-mix(in oklch, var(--g4) calc(var(--glw) * 1.5), transparent);
  }
  .tip {
    height: 32px;
    padding: 0 16px;
    display: flex;
    align-items: center;
    align-self: center;
    border-radius: var(--r-pill);
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-cap);
    opacity: 0;
    transform: translateX(6px);
    transition: opacity var(--d2) var(--ease), transform var(--d2) var(--ease);
    pointer-events: none;
  }
  .row:hover .tip {
    opacity: 1;
    transform: none;
  }
  .bar {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 8px;
    animation: popin 0.3s var(--ease) both;
    transform-origin: 100% 50%;
  }
  .in {
    display: flex;
    align-items: center;
    gap: 2px;
    height: 56px;
    padding: 0 8px 0 16px;
    border-radius: var(--r-pill);
    border: 1.5px solid transparent;
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, linear-gradient(var(--line), var(--line)) border-box;
    box-shadow: var(--shadow-lg);
  }
  .in:focus-within {
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, var(--grad) border-box;
  }
  :global(:root[data-lv]) .in:focus-within {
    box-shadow: var(--shadow-lg), -10px 0 26px -14px color-mix(in oklch, var(--g1) var(--glw), transparent), 10px 0 26px -14px color-mix(in oklch, var(--g3) var(--glw), transparent),
      0 8px 26px -14px color-mix(in oklch, var(--g2) var(--glw), transparent);
  }
  .in input {
    flex: 1;
    min-width: 0;
    height: 100%;
    border: 0;
    outline: 0;
    background: transparent;
    font-size: var(--t-lead);
    text-overflow: ellipsis;
  }
  .in input::placeholder {
    color: var(--mute);
    opacity: 1;
  }
  .tb {
    width: 36px;
    height: 36px;
    flex: none;
    border: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: transparent;
    color: var(--t2);
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .tb:hover,
  .tb.on {
    background: var(--tint2);
    color: var(--ink);
  }
  .tb.send {
    background: var(--ink);
    color: var(--bg-page);
    margin-left: 2px;
  }
  .opts {
    justify-self: end;
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 8px;
  }
  .human {
    height: 36px;
    padding: 0 14px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    box-shadow: var(--shadow-lg);
    color: var(--t2);
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .human:hover {
    color: var(--ink);
  }
  .said {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr);
    gap: 10px;
    align-items: start;
  }
  .said p,
  .said-t {
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  .hand {
    display: grid;
    gap: 8px;
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--surface);
  }
  .hand .cap {
    font-size: var(--t-micro);
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: var(--tr-c);
    color: var(--mute);
  }
  .hand q {
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.35;
  }
  .hand ul {
    margin: 0;
    padding: 0 0 4px 16px;
    display: grid;
    gap: 4px;
    font-size: var(--t-cap);
    line-height: 1.35;
    color: var(--mute);
  }
  .who {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr) auto;
    gap: 12px;
    align-items: center;
    padding-top: 8px;
    border-top: 1px solid var(--hl);
  }
  .who .nm {
    font-size: var(--t-sm);
    font-weight: 600;
    min-width: 0;
  }
  .who small {
    display: block;
    font-weight: 400;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .fa {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--ink);
    display: grid;
    place-items: center;
  }
  .hand .lk {
    font-size: var(--t-sm);
    justify-self: start;
  }
  .opt {
    display: inline-flex;
    gap: 2px;
    padding: 4px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    box-shadow: var(--shadow-lg);
  }
  .opt button {
    height: 28px;
    padding: 0 12px;
    border: 0;
    border-radius: var(--r-pill);
    background: transparent;
    color: var(--t2);
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .opt button.on {
    background: var(--ink);
    color: var(--bg-page);
  }
  .card {
    width: 100%;
    max-height: min(560px, calc(100vh - 160px));
    overflow: auto;
    overscroll-behavior: contain;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    box-shadow: var(--shadow-lg);
    display: grid;
    gap: 12px;
    align-content: start;
    animation: popin 0.3s var(--ease) both;
    transform-origin: 100% 100%;
  }
  .q {
    justify-self: end;
    max-width: 85%;
    margin: 0;
    padding: 6px 12px;
    border-radius: var(--r-lg) var(--r-lg) var(--r-xs) var(--r-lg);
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    line-height: 1.35;
  }
  .fail {
    margin: 0;
    color: var(--bad);
    font-size: var(--t-sm);
  }
  .typing {
    display: inline-flex;
    gap: 4px;
    height: 1.5em;
    align-items: center;
  }
  .typing i {
    width: 5px;
    height: 5px;
    border-radius: 50%;
    background: var(--mute);
    animation: dots 1s ease-in-out infinite;
  }
  .typing i:nth-child(2) {
    animation-delay: 0.15s;
  }
  .typing i:nth-child(3) {
    animation-delay: 0.3s;
  }
  @media (max-width: 720px) {
    .dock {
      right: var(--s4);
      bottom: var(--s4);
    }
  }
</style>
