<script lang="ts">
  // A question for the person: the agent's face (or what it is about), the
  // question in one bold line, the picture that answers it, the answers.
  import type { Snippet } from "svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Mascot from "@cell/ui/Mascot.svelte";
  import { plain } from "../../lib/prose";
  import Prose from "../../lib/ui/Prose.svelte";
  import type { Mood } from "@cell/ui/mascot";
  import Fence from "../../ds/page/Fence.svelte";

  let {
    label = "",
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
    /** What happened, over the question: Stopped, Cleaned. */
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

<section class="dsec todo" class:bad class:done aria-label={plain(question)}><Fence>
  <div class="tq">
    {#if icon}<span class="fc"><Icon name={icon} size={20} /></span>{:else}<Mascot {mood} size={44} ring={!done} />{/if}
    <div>{#if label}<em>{label}</em>{/if}<h2><Prose inline text={question} /></h2>{#if sub}<small><Prose inline text={sub} /></small>{/if}</div>
    {#if when}<span class="tm">{when}</span>{/if}
  </div>
  {#if children}<div class="tb">{@render children()}</div>{/if}
  {#if buttons}<div class="btns">{@render buttons()}</div>{/if}
</Fence></section>

<style>
  .todo {
    container: sec / inline-size;
    background: var(--surface);
    border-radius: var(--r-lg);
    padding: var(--s5);
    display: flex;
    flex-direction: column;
    gap: var(--s5);
    min-width: 0;
    animation: rise 0.3s var(--ease) both;
  }
  .todo.bad {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  .tm {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  .tq {
    display: grid;
    grid-template-columns: 44px minmax(0, 1fr) auto;
    gap: var(--s3);
    align-items: center;
  }
  .fc {
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .bad .fc {
    background: var(--bad);
    color: #fff;
  }
  .tq em {
    display: block;
    font-style: normal;
    font-size: var(--t-cap);
    font-weight: 600;
    color: var(--mute);
  }
  .bad .tq em {
    color: var(--bad);
  }
  .tq h2 {
    display: block;
    margin: 0;
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.25;
    text-wrap: balance;
    overflow-wrap: anywhere;
  }
  .tq h2:has(:global(strong)) {
    font-weight: 400;
  }
  .tq small {
    display: block;
    color: var(--mute);
    font-size: var(--t-sm);
    line-height: 1.4;
    margin-top: 2px;
    text-wrap: pretty;
  }
  .tb {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: var(--s4);
    min-width: 0;
  }
  .btns {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    align-items: center;
  }
  .btns :global(.b) {
    height: 36px;
    padding: 0 18px;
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
  @container sec (max-width: 480px) {
    .tq {
      grid-template-columns: 44px minmax(0, 1fr);
      align-items: start;
    }
    .tm {
      grid-column: 2;
    }
  }
</style>
