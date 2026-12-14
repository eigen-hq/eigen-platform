<script lang="ts">
  // The agent at the end of an area page (E-552): asked here, it answers
  // here, in the same band, with blocks one can answer. Every question
  // becomes a task about this place, so the answer is the platform's.
  import Icon from "../Icon.svelte";
  import Mascot from "../Mascot.svelte";
  import { api, must } from "../../lib/api/client";
  import { ask } from "../../shell/ask.svelte";
  import TaskView from "../../views/TaskView.svelte";

  let {
    title,
    sub,
    placeholder,
    about,
    suggest = [],
  }: {
    title: string;
    sub: string;
    placeholder: string;
    /** What the questions here are about, for the agent. */
    about: string;
    /** Questions people often ask here, one tap each. */
    suggest?: string[];
  } = $props();

  let draft = $state("");
  let sending = $state(false);
  let asked = $state<{ text: string; task?: string; failed?: string }[]>([]);

  async function send(words = draft) {
    const text = words.trim();
    if (!text || sending) return;
    const i = asked.length;
    asked = [...asked, { text }];
    draft = "";
    sending = true;
    try {
      const t = must(await api.POST("/v0/tasks", { body: { kind: "ask", input: `${text}\n\n(Asked on the console page ${about})`, effort: "medium" } }));
      asked[i] = { ...asked[i]!, task: t.name };
    } catch (e) {
      asked[i] = { ...asked[i]!, failed: e instanceof Error ? e.message : String(e) };
    } finally {
      sending = false;
    }
  }
</script>

{#if ask.can}
  <section class="dsec dask" class:open={asked.length > 0}>
    <div class="da-h"><b>{title}</b><small>{sub}</small></div>
    <div class="tk">
      {#each asked as q, i (i)}
        <p class="q">{q.text}</p>
        {#if q.failed}
          <p class="fail">I could not take this on: {q.failed}. <button class="lk" onclick={() => send(q.text)}>Try again</button></p>
        {:else if q.task}
          {#key q.task}<TaskView name={q.task} admin embedded />{/key}
        {:else}
          <span class="typing" aria-label="The agent is reading"><i></i><i></i><i></i></span>
        {/if}
      {/each}
      {#if !asked.length && suggest.length}
        <div class="sug">{#each suggest as s (s)}<button type="button" onclick={() => send(s)}>{s}</button>{/each}</div>
      {/if}
      <form class="in" onsubmit={(e) => (e.preventDefault(), send())}>
        <Mascot mood={sending ? "think" : draft ? "listen" : "neutral"} size={24} />
        <input bind:value={draft} type="text" autocomplete="off" enterkeyhint="send" {placeholder} aria-label={title} />
        <button type="submit" class="send" aria-label="Send" disabled={!draft.trim() || sending}><Icon name="up" /></button>
      </form>
    </div>
  </section>
{/if}

<style>
  .tk {
    display: grid;
    gap: 12px;
    min-width: 0;
  }
  .q {
    justify-self: end;
    margin: 0;
    padding: 8px 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    font-size: var(--t-sm);
    max-width: 80%;
  }
  .fail {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--bad);
  }
  .fail .lk,
  .sug button {
    border: 0;
    font: inherit;
    cursor: pointer;
  }
  .fail .lk {
    background: none;
    padding: 0;
  }
  .sug {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .sug button {
    padding: 6px 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    color: var(--t2);
    font-size: var(--t-cap);
  }
  .sug button:hover {
    color: var(--ink);
  }
  .in {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 6px 6px 6px 12px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
  }
  .in input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--t-sm);
    color: var(--ink);
    outline: 0;
  }
  .send {
    width: 32px;
    height: 32px;
    border-radius: 50%;
    border: 0;
    display: grid;
    place-items: center;
    background: var(--primary);
    color: var(--on-primary);
    cursor: pointer;
  }
  .send:disabled {
    opacity: 0.35;
    cursor: default;
  }
  .typing {
    display: inline-flex;
    gap: 4px;
  }
  .typing i {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--mute);
    animation: pulse 1.2s ease-in-out infinite;
  }
  .typing i:nth-child(2) {
    animation-delay: 0.2s;
  }
  .typing i:nth-child(3) {
    animation-delay: 0.4s;
  }
</style>
