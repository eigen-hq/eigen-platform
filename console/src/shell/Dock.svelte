<script lang="ts">
  // The agent in the corner (E-552): always in sight, never in the way. A
  // click and the ask bar grows out of it; what the person asks becomes a
  // task, and the agent's answer shows right above, where they can reply.
  import Icon from "../ds/Icon.svelte";
  import Mascot from "../ds/Mascot.svelte";
  import type { Mood } from "../ds/mascot";
  import { api, must } from "../lib/api/client";
  import TaskView from "../views/TaskView.svelte";
  import { ask } from "./ask.svelte";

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

  async function toggle() {
    open = !open;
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
  {#if open && asked.length}
    <div class="card" role="log" aria-label="Conversation with the agent">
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
    </div>
  {/if}
  <div class="row">
    {#if open}
      <div class="bar">
        {#if options}
          <div class="opt" role="radiogroup" aria-label="How thoroughly">
            {#each [["low", "Quick"], ["medium", "Normal"], ["high", "Thorough"]] as [v, t] (v)}
              <button role="radio" aria-checked={depth === v} class:on={depth === v} onclick={() => (depth = v as typeof depth)}>{t}</button>
            {/each}
          </div>
        {/if}
        <form class="in" onsubmit={(e) => (e.preventDefault(), send())}>
          <input bind:this={input} bind:value={draft} type="text" autocomplete="off" enterkeyhint="send" placeholder="Ask me or give me a task …" aria-label="Message to the agent" />
          <button type="button" class="tb" class:on={options} aria-label="How thoroughly" aria-expanded={options} onclick={() => (options = !options)}><Icon name="opt" /></button>
          <button type="submit" class="tb send" aria-label="Send" disabled={!draft.trim()}><Icon name="up" /></button>
        </form>
      </div>
    {:else}
      <span class="tip" aria-hidden="true">Ask me</span>
    {/if}
    <button class="me" aria-label={open ? "Close the conversation" : "Ask the agent"} aria-expanded={open} onclick={toggle}>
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
  .opt {
    justify-self: end;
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
