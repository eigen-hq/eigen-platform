<script lang="ts">
  // A to-do as the design draws it on Start: what it is about and when,
  // the agent's face (or what it is about), the question in one bold line,
  // a line under it, what one needs to answer it, and the answers.
  import type { Snippet } from "svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import Mascot from "../../ds/Mascot.svelte";
  import type { Mood } from "../../ds/mascot";

  let {
    label = "To-do",
    when = "",
    icon,
    mood = "ask",
    question,
    sub = "",
    bad = false,
    done = false,
    children,
    buttons,
  }: {
    label?: string;
    when?: string;
    /** In place of the agent's face: what the question is about. */
    icon?: IconName;
    mood?: Mood;
    question: string;
    sub?: string;
    /** Something stopped: the red edge. */
    bad?: boolean;
    /** Answered: the question quiets down. */
    done?: boolean;
    children?: Snippet;
    buttons?: Snippet;
  } = $props();
</script>

<section class="todo" class:bad class:done aria-label={question}>
  <div class="th"><span class="ct"><Icon name={done ? "check" : "todo"} /><span>{label}</span></span>{#if when}<span class="tm">{when}</span>{/if}</div>
  <div class="tq">
    {#if icon}<span class="mt neu"><Icon name={icon} /></span>{:else}<Mascot {mood} size={28} ring={!done} />{/if}
    <div><b>{question}</b>{#if sub}<small>{sub}</small>{/if}</div>
  </div>
  {#if children}<div class="tb">{@render children()}</div>{/if}
  {#if buttons}<div class="btns">{@render buttons()}</div>{/if}
</section>

<style>
  .todo {
    background: var(--surface);
    border-radius: var(--r-lg);
    padding: var(--s5);
    display: flex;
    flex-direction: column;
    gap: var(--s4);
    min-width: 0;
    animation: rise 0.3s var(--ease) both;
  }
  :global(:root[data-lv]) .todo {
    background: var(--shade);
  }
  .todo.bad {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .th {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    height: 20px;
  }
  .tm {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  .tq {
    display: grid;
    grid-template-columns: 28px minmax(0, 1fr);
    gap: var(--s3);
    align-items: start;
  }
  .tq .mt {
    width: 28px;
    height: 28px;
  }
  .tq b {
    display: block;
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.35;
    text-wrap: balance;
    overflow-wrap: anywhere;
  }
  .done .tq b {
    font-weight: 500;
    font-size: var(--t-body);
    letter-spacing: 0;
  }
  .tq small {
    display: block;
    color: var(--mute);
    font-size: var(--t-sm);
    line-height: 1.4;
    margin-top: 4px;
    text-wrap: pretty;
  }
  .tb {
    padding-left: calc(28px + var(--s3));
    min-width: 0;
  }
  .btns {
    display: flex;
    flex-wrap: wrap;
    margin: auto 0 0;
    padding-left: calc(28px + var(--s3));
    gap: 6px;
    align-items: center;
  }
  .btns :global(.b) {
    height: 32px;
    padding: 0 16px;
    font-size: var(--t-sm);
    font-weight: 500;
    gap: 6px;
    text-decoration: none;
  }
  .btns :global(.b.q) {
    background: transparent;
    color: var(--link);
    margin-left: auto;
    padding: 0 4px;
  }
  .btns :global(.b:disabled) {
    opacity: 0.5;
    cursor: default;
  }
  @media (max-width: 720px) {
    .tb,
    .btns {
      padding-left: 0;
    }
  }
</style>
