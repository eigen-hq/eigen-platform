<script lang="ts">
  // The agent in the corner (E-552, E-561): always in sight, never in the
  // way. A click and the conversation grows out of it; it stays while the
  // person moves through the console, so a question asked on one page goes
  // on on the next. On a wide screen the page makes room for it (Shell); on a
  // narrow one it lies over the page and steps aside when it leads to one
  // (E-1284). What an agent noticed comes first, once (E-557).
  import { tick, untrack } from "svelte";
  import { dialog } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import type { Mood } from "@cell/ui/mascot";
  import Earlier from "../ds/talk/Earlier.svelte";
  import { onlyOwn, running, type Followed } from "../ds/talk/follow.svelte";
  import Talk from "../ds/talk/Talk.svelte";
  import Where from "../ds/talk/Where.svelte";
  import { called } from "../lib/api/auth";
  import { api, must, signedIn } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { boxOf, keep, recall } from "../lib/draft";
  import { boundTo, type Bound } from "../lib/item";
  import { olderTasks, together } from "../lib/older.svelte";
  import type { Task } from "../lib/task";
  import { sentence } from "../lib/soul";
  import { firstName } from "../lib/team";
  import Failure from "../lib/ui/Failure.svelte";
  import Learn from "../pages/me/Learn.svelte";
  import { learning } from "../pages/me/learning.svelte";
  import { ask } from "./ask.svelte";
  import { moment } from "./moment.svelte";
  import { phone } from "../ds/phone.svelte";
  import { canSpeak } from "../lib/voice";

  type S = components["schemas"];

  let { admin = false }: { admin?: boolean } = $props();

  // The conversation goes on after a reload, as it does from page to page.
  const KEPT = `cell.talk.${signedIn()?.username ?? ""}`;
  let task = $state(sessionStorage.getItem(KEPT) ?? "");
  $effect(() => (task ? sessionStorage.setItem(KEPT, task) : sessionStorage.removeItem(KEPT)));
  // Open where someone was writing when the page loaded again (E-1056).
  const OPEN = boxOf(signedIn()?.username, "dock", "open");
  let open = $state(!!recall(OPEN) && !!untrack(() => recall(boxOf(signedIn()?.username, "dock", task))));
  $effect(() => keep(OPEN, open ? "yes" : ""));
  let followed = $state.raw<Followed | null>(null);
  let about = $state<string>();
  let hello = $state<string>();
  let asked = $state.raw<Bound>();
  // Asked for from a page, else about the item the person looks at.
  const item = $derived(about ? asked : boundTo(ask.path, ask.here));
  let talkMood = $state<Mood>("hello");
  let talk = $state<Talk>();
  const mood = $derived<Mood>(open ? talkMood : (moment.now?.mood ?? "logo"));

  // The person's first name, for the hello.
  let name = $state("");
  $effect(() => {
    if (!open || name) return;
    if (!admin) return void (name = called());
    api
      .GET("/v0/users")
      .then((r) => {
        const u = must(r).find((x) => x.username === signedIn()?.username);
        name = u ? firstName(u) : "";
      })
      .catch((e: unknown) => console.error("the person's name did not load; the dock greets without it", e));
  });

  // The person's own conversations, to go on with one: read as the dock opens.
  let list = $state(false);
  let recent = $state<Task[]>([]);
  const past = olderTasks();
  const talks = $derived.by(() => {
    const who = signedIn()?.username;
    return together(recent, past.rows).filter((x) => x.kind === "ask" && !x.parent && x.requester.kind === "Human" && x.requester.name === who).sort((x, y) => (y.finishedAt ?? y.createdAt).localeCompare(x.finishedAt ?? x.createdAt));
  });
  let titles = $state(new Map<string, string>());
  let listFailed = $state<unknown>(null);
  async function readTalks() {
    try {
      const [t, a] = await Promise.all([api.GET("/v0/tasks").then(must), api.GET(onlyOwn() ? "/v0/me/apps" : "/v0/apps").then(must)]);
      recent = t;
      titles = new Map(a.map((x) => [x.name, x.title || x.name]));
      listFailed = null;
    } catch (e) {
      listFailed = e;
    }
  }
  $effect(() => {
    if (open && (list || !task)) void readTalks();
  });
  const title = (app: string) => titles.get(app) ?? sentence(app);
  function resume(name: string) {
    task = name;
    about = hello = undefined;
    list = false;
    open = true;
    sticks = true;
    if (!matchMedia("(pointer: coarse)").matches) void tick().then(() => talk?.focus());
  }

  // Something elsewhere asked to talk: open with its words.
  let seen = 0;
  $effect(() => {
    const r = ask.request;
    if (!r || r.n === seen) return;
    seen = r.n;
    list = false;
    if (r.task) return resume(r.task);
    about = r.about;
    asked = r.item;
    hello = r.hello;
    // A question about something else starts a new conversation.
    if (r.about && task) task = "";
    open = true;
    void tick().then(() => talk?.put(r.text, r.send));
  });

  // What the agents learned from the admins' decisions: said once, when the person opens the dock.
  let idea = $state<S["LearningOffer"] | null>(null);
  let said = $state(false);
  $effect(() => {
    if (admin) learning.load().catch((e: unknown) => console.error("what the agents learned did not load; the dock just asks", e));
  });
  const noticed = $derived(learning.waiting.length > 0 && !said);

  let face = $state<HTMLElement>();
  async function toggle() {
    moment.clear();
    list = false;
    open = !open;
    // What an earlier question was about ends with it.
    if (open && !task) about = hello = undefined;
    if (open && noticed) {
      idea = learning.waiting[0]!;
      said = true;
    }
    // On a phone the keyboard would cover what one can pick from: it comes with the tap into the box.
    if (open && !matchMedia("(pointer: coarse)").matches) {
      await tick();
      talk?.focus();
    }
    // Beside the page the face is gone while they talk: only now can it take the keyboard back.
    if (!open) {
      await tick();
      if (document.activeElement === document.body) face?.focus({ preventScroll: true });
    }
  }
  // On a phone the line at the bottom looks like the box it opens: one types or speaks at once.
  async function start(speak: boolean) {
    if (!open) await toggle();
    await tick();
    if (speak) talk?.hear();
    else if (!said || !idea) talk?.focus();
  }
  function fresh() {
    task = "";
    list = false;
    about = hello = undefined;
    idea = null;
    void tick().then(() => talk?.focus());
  }

  // The newest words are at the bottom: the view goes along while the agent
  // works, and stays where the person scrolled or opened something to read.
  let log = $state<HTMLElement>();
  let sticks = true;
  let ran = 0;
  $effect(() => {
    if (!log) return;
    const el = log;
    const at = () => (sticks = el.scrollHeight - el.scrollTop - el.clientHeight < 60);
    const down = () => {
      const t = followed?.t;
      if (!task || !t || running(t)) ran = Date.now();
      if (sticks && Date.now() - ran < 1500) el.scrollTo({ top: el.scrollHeight });
    };
    const watch = new MutationObserver(down);
    watch.observe(el, { childList: true, subtree: true, characterData: true });
    el.addEventListener("scroll", at, { passive: true });
    down();
    return () => (watch.disconnect(), el.removeEventListener("scroll", at));
  });

  // A link in the conversation leads to a page: one that would lie under it gets free.
  function leads(e: MouseEvent) {
    const a = (e.target as Element).closest?.("a");
    if (a && a.origin === location.origin && !a.target && !e.metaKey && !e.ctrlKey && !matchMedia("(min-width: 1180px)").matches) open = false;
  }

  // What people ask who look after the cell, and who only work here (E-892).
  const SUGGEST = $derived(admin ? ["Is everything running?", "Something is wrong with the mail", "We need a tool for invoices", "Someone new starts on Monday"] : ["Something does not work", "I need a tool for invoices", "I clicked on a strange link", "My computer is gone"]);
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && open && toggle()} />

{#snippet first()}
  {#if idea}
    <div class="said"><Mascot mood="ask" size={24} /><p>Before you ask: I noticed something. {sentence(idea.text)}</p></div>
    <Learn offer={idea} quiet />
  {/if}
{/snippet}

{#snippet goOn()}
  {#if !about}<Earlier tasks={talks} {title} brief onpick={resume} />{/if}
  {#if !admin}<p class="note">Your admins can read what we write here, but not where I opened something only you may read, like a mail.</p>{/if}
{/snippet}

<div class="dock" class:open>
  {#if open}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="veil" onclick={toggle}></div>
    <!-- svelte-ignore a11y_click_events_have_key_events -->
    <div class="panel" role="dialog" aria-label="Conversation with the agent" tabindex="-1" bind:this={log} use:dialog={true} onclick={leads}>
      <header>
        {#if list}
          <button type="button" class="x" aria-label="Back to the conversation" title="Back" onclick={() => (list = false)}><Icon name="back" size={16} /></button>
          <b class="hi">Earlier conversations</b>
        {:else if task && followed?.t}
          <Where f={followed} />
        {:else if task}
          <b class="hi">One moment</b>
        {:else}
          <span class="face"><Mascot {mood} size={28} /></span>
          <b class="hi">Hello{name ? ` ${name}` : ""}.</b>
        {/if}
        <span class="tools">
          {#if admin && task && !list}<a class="x page" href="/agents/{encodeURIComponent(task)}" aria-label="Open as a page" title="Open as a page" onclick={() => (open = false)}><Icon name="full" size={16} /></a>{/if}
          {#if !list && (talks.length || task)}<button type="button" class="x" aria-label="Earlier conversations" title="Earlier conversations" onclick={() => (list = true)}><Icon name="backup" size={16} /></button>{/if}
          {#if task || list}<button type="button" class="x" aria-label="New conversation" title="New conversation" onclick={fresh}><Icon name="write" size={16} /></button>{/if}
          <button type="button" class="x" aria-label="Close the conversation" onclick={toggle}><Icon name="x" size={14} /></button>
        </span>
      </header>
      {#if list}
        <div class="past">
          {#if listFailed}<Failure error={listFailed} doing="loading your conversations" onretry={readTalks} />{:else}<Earlier tasks={talks} {title} older={past} onpick={resume} />{/if}
          {#if past.failed}<Failure error={past.failed} doing="loading what is older" onretry={past.more} />{/if}
          {#if admin}<p class="all"><a class="lk" href="/agents" onclick={() => (open = false)}>Everything the agents did ›</a></p>{/if}
        </div>
      {:else}
        <Talk
          bind:this={talk}
          bind:task
          bind:followed
          bind:mood={talkMood}
          at="dock"
          about={about ?? ""}
          {item}
          first={hello ?? "Ask me anything about your IT, or give me a task."}
          suggest={about ? [] : phone.current && ask.suggest.length ? ask.suggest : item ? [] : SUGGEST}
          before={first}
          after={goOn}
        />
      {/if}
    </div>
  {/if}
  <div class="call">
    <span class="live" role="status">
      {#if !open && moment.now?.say}
        {#key moment.now.n}
          {#if moment.now.task}{@const t = moment.now.task}<button type="button" class="bub" onclick={() => (moment.clear(), resume(t))}>{moment.now.say} ›</button>{:else if moment.now.href}<a class="bub" href={moment.now.href} onclick={() => moment.clear()}>{moment.now.say} ›</a>{:else}<span class="bub">{moment.now.say}</span>{/if}
        {/key}
      {/if}
    </span>
    {#if phone.current}
      <div class="bar">
        <button type="button" class="ln" bind:this={face} aria-expanded={open} onclick={() => start(false)}><Mascot mood={mood === "logo" ? "neutral" : mood} size={28} /><span class="vh">Ask the agent.</span><span class="hint">{ask.hint || (noticed ? "I noticed something" : "Ask me or give me a task …")}</span></button>
        {#if canSpeak && ask.brain}<button type="button" class="mc" aria-label="Speak" onclick={() => start(true)}><Icon name="mic" size={18} /></button>{/if}
      </div>
    {:else}
    {#if !open && !moment.now?.say}<span class="tip" aria-hidden="true">{noticed ? "I noticed something" : "Ask me"}</span>{/if}
    <button class="me" bind:this={face} aria-label={open ? "Close the conversation" : noticed ? "The agent noticed something" : "Ask the agent"} aria-expanded={open} onclick={toggle}>
      <Mascot {mood} hover={open ? undefined : "hello"} size={32} />
    </button>
    {/if}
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
  .dock:not(.open) {
    pointer-events: none;
  }
  /* Open, the face stays to the right of the box, as in the design. */
  .dock.open {
    flex-direction: row;
    align-items: flex-end;
  }
  /* The conversation with its box at the bottom; the face stays beside it. */
  .panel {
    width: min(460px, calc(100vw - 2 * var(--s5) - 68px));
    max-height: min(640px, calc(100vh - 140px));
    overflow: auto;
    overscroll-behavior: contain;
    box-sizing: border-box;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    box-shadow: var(--shadow-lg), 0 0 0 1px var(--hl);
    outline: 0;
    animation: popin 0.3s var(--ease) both;
    transform-origin: 100% 100%;
  }
  .veil,
  .face {
    display: none;
  }
  /* Beside the page: as high as it needs, and no face next to it, which the box itself has a cross for. */
  @media (min-width: 1180px) {
    .panel {
      width: var(--dock-w);
      max-height: calc(100vh - var(--s5) - 88px);
    }
    .open .call {
      display: none;
    }
    .face {
      display: grid;
    }
  }
  .panel :global(.tk-box) {
    position: sticky;
    bottom: calc(-1 * var(--s4));
    margin: 0 calc(-1 * var(--s4)) calc(-1 * var(--s4));
    padding: 12px var(--s4) var(--s4);
    background: var(--bg-page);
  }
  /* What it is about and the ways on stay in sight while one reads. */
  header {
    position: sticky;
    top: calc(-1 * var(--s4));
    z-index: 2;
    display: flex;
    align-items: center;
    gap: 8px;
    min-height: 32px;
    margin: calc(-1 * var(--s4)) calc(-1 * var(--s4)) 0;
    padding: var(--s4) var(--s4) 12px;
    background: var(--bg-page);
  }
  header > :global(.wh) {
    flex: 1;
  }
  .hi {
    flex: 1;
    min-width: 0;
    font-size: var(--t-lead);
    font-weight: 600;
  }
  .tools {
    display: flex;
    gap: 2px;
    margin-right: -6px;
  }
  .x {
    flex: none;
    width: 32px;
    height: 32px;
    border: 0;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: transparent;
    color: var(--t2);
    transition: background var(--d1) var(--ease), color var(--d1) var(--ease);
  }
  .x:hover {
    background: var(--tint2);
    color: var(--ink);
  }
  .past {
    display: grid;
    gap: 16px;
    animation: tkin 0.25s var(--ease) both;
  }
  .note {
    margin: 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .all {
    margin: 0;
    font-size: var(--t-sm);
  }
  .said {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr);
    gap: 10px;
    align-items: start;
  }
  .said p {
    margin: 0;
    font-size: var(--t-sm);
    line-height: 1.4;
  }
  /* The hint beside the face is there unseen: what lies under it stays in reach. */
  .call {
    display: flex;
    align-items: flex-end;
    gap: 12px;
    pointer-events: none;
  }
  .call .me,
  .call .bub {
    pointer-events: auto;
  }
  .me {
    position: relative;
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
    background: none;
    isolation: isolate;
    box-shadow: var(--shadow-lg), -9px -7px 26px -8px color-mix(in oklch, var(--g1) var(--glw), transparent), 9px -7px 26px -8px color-mix(in oklch, var(--g2) var(--glw), transparent),
      9px 9px 26px -8px color-mix(in oklch, var(--g3) var(--glw), transparent), -9px 9px 26px -8px color-mix(in oklch, var(--g4) var(--glw), transparent);
  }
  /* The ring turns as a whole under a disc of the page's color, so nothing
     is painted anew (E-1126). */
  :global(:root[data-lv][data-gring="1"]) .me::before,
  :global(:root[data-lv][data-gring="1"]) .me::after {
    content: "";
    position: absolute;
    z-index: -1;
    inset: 0;
    border-radius: 50%;
    background: var(--bg-page);
  }
  :global(:root[data-lv][data-gring="1"]) .me::before {
    inset: -3px;
    background: conic-gradient(in oklch, var(--g1), var(--g2), var(--g3), var(--g4), var(--g1));
    animation: spin 20s linear infinite;
    animation-play-state: var(--gplay, running);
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
  .live {
    display: contents;
  }
  /* What the agent says by itself when something is done. */
  .bub {
    align-self: center;
    display: flex;
    align-items: center;
    gap: 6px;
    max-width: min(320px, calc(100vw - 120px));
    padding: 10px 16px;
    border-radius: var(--r-lg);
    border-bottom-right-radius: var(--r-2);
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 500;
    line-height: 1.35;
    text-decoration: none;
    text-align: left;
    border-width: 0;
    box-shadow: var(--shadow-lg);
    animation: popin 0.35s var(--ease) both;
    transform-origin: 100% 100%;
  }
  .call:hover .tip {
    opacity: 1;
    transform: none;
  }
  /* A sheet has its own way to ask, and the search too: the face steps aside while one is open. */
  :global(body:has([role="dialog"]:is(.sheet, .peek, .box))) .dock:not(.open) {
    display: none;
  }
  /* The one line on a phone (E-1611): it says what one could say here, and opens as the box. */
  .bar {
    display: flex;
    align-items: center;
    height: 56px;
    box-sizing: border-box;
    padding: 0 6px 0 4px;
    border: 2px solid var(--line, var(--hl));
    border-radius: var(--r-pill);
    background: var(--bg-page);
    box-shadow: var(--shadow-lg);
    pointer-events: auto;
  }
  :global(:root[data-gring="1"]) .bar {
    border-color: transparent;
    background: linear-gradient(var(--bg-page), var(--bg-page)) padding-box, var(--grad) border-box;
  }
  .ln {
    flex: 1;
    min-width: 0;
    height: 100%;
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 0 10px;
    border: 0;
    border-radius: var(--r-pill);
    background: none;
    color: var(--mute);
    font: inherit;
    font-size: var(--t-body);
    text-align: left;
  }
  .hint {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .mc {
    flex: none;
    width: 44px;
    height: 44px;
    display: grid;
    place-items: center;
    border: 0;
    border-radius: 50%;
    background: none;
    color: var(--ink);
  }
  .vh {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  @media (max-width: 720px) {
    .dock {
      right: var(--s4);
      bottom: calc(var(--s4) + env(safe-area-inset-bottom));
    }
    .call {
      flex: 1;
      min-width: 0;
      flex-direction: column;
      align-items: stretch;
      gap: 8px;
    }
    .bub {
      align-self: flex-end;
    }
    .dock:not(.open) {
      left: var(--s4);
      align-items: stretch;
    }
    /* What the keyboard comes to stands above the line, not under it. */
    :global(html:has(.dock .bar)) {
      scroll-padding-bottom: calc(56px + 2 * var(--s4) + env(safe-area-inset-bottom));
    }
    /* While one types, the keyboard leaves little room: the face steps aside. */
    :global(body:has(main :is(input:not([type="checkbox"], [type="radio"]), textarea):focus)) .dock:not(.open) {
      display: none;
    }
    /* Open, the conversation is a sheet from the bottom over the whole width. */
    .dock.open {
      inset: 0;
      z-index: 58;
      align-items: flex-end;
    }
    .open .call {
      display: none;
    }
    .veil {
      display: block;
      position: absolute;
      inset: 0;
      background: color-mix(in oklch, #000 44%, transparent);
      animation: fadein 0.25s var(--ease) both;
      touch-action: none;
    }
    .panel {
      position: relative;
      width: 100%;
      min-height: 46dvh;
      max-height: calc(100dvh - 56px);
      display: flex;
      flex-direction: column;
      padding-top: 0;
      border-radius: var(--r-screen) var(--r-screen) 0 0;
      animation-name: sheetin;
      --foot: calc(var(--s4) + env(safe-area-inset-bottom));
      padding-bottom: var(--foot);
    }
    .panel > :global(.tk) {
      flex: 1;
    }
    .panel :global(.tk-box) {
      bottom: calc(-1 * var(--foot));
      margin-bottom: calc(-1 * var(--foot));
      padding-bottom: var(--foot);
    }
    header {
      flex: none;
      top: 0;
      margin-top: 0;
    }
    /* The room goes to the state and the number; the sheet is as wide as the page. */
    header > :global(.wh) {
      grid-template-columns: minmax(0, 1fr);
    }
    header > :global(.wh > :first-child),
    .page {
      display: none;
    }
    .face {
      display: grid;
    }
    .x {
      width: 40px;
      height: 40px;
    }
  }
</style>
