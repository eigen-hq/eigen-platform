<script lang="ts">
  // The agent in the corner (E-552, E-561): always in sight, never in the
  // way. A click and the conversation grows out of it; it stays while the
  // person moves through the console, so a question asked on one page goes
  // on on the next. What an agent noticed comes first, once (E-557).
  import { tick } from "svelte";
  import { dialog } from "../ds/dialog";
  import Icon from "../ds/Icon.svelte";
  import Mascot from "../ds/Mascot.svelte";
  import type { Mood } from "../ds/mascot";
  import Talk from "../ds/talk/Talk.svelte";
  import { api, must, signedIn } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { boundTo, type Bound } from "../lib/item";
  import { sentence } from "../lib/soul";
  import { firstName } from "../lib/team";
  import Learn from "../pages/me/Learn.svelte";
  import { learning } from "../pages/me/learning.svelte";
  import { ask } from "./ask.svelte";
  import { moment } from "./moment.svelte";

  type S = components["schemas"];

  let { admin = false }: { admin?: boolean } = $props();

  let open = $state(false);
  let task = $state("");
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
    api
      .GET("/v0/users")
      .then((r) => {
        const u = must(r).find((x) => x.username === signedIn()?.username);
        name = u ? firstName(u) : "";
      })
      .catch((e: unknown) => console.error("the person's name did not load; the dock greets without it", e));
  });

  // Something elsewhere asked to talk: open with its words.
  let seen = 0;
  $effect(() => {
    const r = ask.request;
    if (!r || r.n === seen) return;
    seen = r.n;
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

  async function toggle() {
    moment.clear();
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
  }
  function fresh() {
    task = "";
    about = hello = undefined;
    idea = null;
    void tick().then(() => talk?.focus());
  }

  // The newest words are at the bottom of the conversation.
  let log = $state<HTMLElement>();
  $effect(() => {
    if (!log) return;
    const down = () => log?.scrollTo({ top: log.scrollHeight });
    const watch = new MutationObserver(down);
    watch.observe(log, { childList: true, subtree: true, characterData: true });
    down();
    return () => watch.disconnect();
  });

  const SUGGEST = ["Is everything running?", "Something is wrong with the mail", "We need a tool for invoices", "Someone new starts on Monday"];
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && open && (open = false)} />

{#snippet first()}
  {#if task}
    <div class="top"><button type="button" class="b sm q" onclick={fresh}>New conversation</button></div>
  {/if}
  {#if idea}
    <div class="said"><Mascot mood="ask" size={24} /><p>Before you ask: I noticed something. {sentence(idea.text)}</p></div>
    <Learn offer={idea} quiet />
  {/if}
{/snippet}

<div class="dock" class:open>
  {#if open}
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="veil" onclick={toggle}></div>
    <div class="panel" role="dialog" aria-label="Conversation with the agent" tabindex="-1" bind:this={log} use:dialog={true}>
      <header>
        <Mascot {mood} size={28} />
        {#if task}<button type="button" class="b sm" onclick={fresh}>New conversation</button>{/if}
        <button type="button" class="x" aria-label="Close the conversation" onclick={toggle}><Icon name="x" size={14} /></button>
      </header>
      <Talk
        bind:this={talk}
        bind:task
        bind:mood={talkMood}
        at="dock"
        {admin}
        about={about ?? ""}
        {item}
        first={hello ?? `Hello${name ? ` ${name}` : ""}. Ask me anything about your IT, or give me a task. It does not have to be exact.`}
        suggest={about || item ? [] : SUGGEST}
        before={first}
      />
    </div>
  {/if}
  <div class="call">
    <span class="live" role="status">
      {#if !open && moment.now?.say}
        {#key moment.now.n}
          {#if moment.now.href}<a class="bub" href={moment.now.href} onclick={() => moment.clear()}>{moment.now.say} ›</a>{:else}<span class="bub">{moment.now.say}</span>{/if}
        {/key}
      {/if}
    </span>
    {#if !open && !moment.now?.say}<span class="tip" aria-hidden="true">{noticed ? "I noticed something" : "Ask me"}</span>{/if}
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
    box-shadow: var(--shadow-lg);
    outline: 0;
    animation: popin 0.3s var(--ease) both;
    transform-origin: 100% 100%;
  }
  .panel :global(.tk-box) {
    position: sticky;
    bottom: calc(-1 * var(--s4));
    margin: 0 calc(-1 * var(--s4)) calc(-1 * var(--s4));
    padding: 12px var(--s4) var(--s4);
    background: var(--bg-page);
  }
  .veil,
  header {
    display: none;
  }
  .top {
    display: flex;
    justify-content: flex-end;
    margin: -8px -8px 0 0;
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
  @media (max-width: 720px) {
    .dock {
      right: var(--s4);
      bottom: calc(var(--s4) + env(safe-area-inset-bottom));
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
    .open .call,
    .top {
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
      display: flex;
      align-items: center;
      gap: var(--s3);
      position: sticky;
      top: 0;
      z-index: 1;
      padding: var(--s4) 0 var(--s3);
      background: var(--bg-page);
    }
    .x {
      flex: none;
      width: 32px;
      height: 32px;
      margin-left: auto;
      border: 0;
      border-radius: 50%;
      display: grid;
      place-items: center;
      background: var(--surface);
    }
  }
</style>
