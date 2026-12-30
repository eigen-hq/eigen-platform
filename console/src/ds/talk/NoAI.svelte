<script lang="ts">
  // Somebody asks before the cell has an AI (E-1870): the question waits, and
  // whoever may connects one right here. Before a question, a line says so.
  import { untrack } from "svelte";
  import { signedIn } from "../../lib/api/client";
  import { ask } from "../../shell/ask.svelte";
  import { CONNECT } from "../../shell/code.svelte";

  let { asked = false, stopping = false, onstop }: { /** A question waits for it. */ asked?: boolean; stopping?: boolean; onstop?: () => void } = $props();

  const admin = signedIn()?.role === "admin";
  const mine = $derived(!!ask.duty && ask.duty === signedIn()?.username);
  // With a question waiting it is what the person needs now.
  let open = $state(untrack(() => asked && admin && !mine));
  $effect(() => {
    if (open) void CONNECT.bring();
  });
  // Someone else may connect one meanwhile.
  $effect(() => {
    const t = setInterval(() => document.hidden || void ask.look(), 10_000);
    return () => clearInterval(t);
  });
</script>

<span class="tx" role="status">
  {#if mine}{asked ? "Your own assistant answers this when it next comes by." : "Your own assistant does my work and answers here when it next comes by."} For answers right away I need an AI of my own.
  {:else if admin}{asked ? "I need an AI to answer this. As soon as one is connected, I answer here." : "I need an AI to think with. It takes a few minutes to connect one."}
  {:else}{asked ? "There is no AI here yet. Your admins know that someone waits. As soon as there is one, I answer here." : "There is no AI here yet. Ask me anyway: I answer as soon as there is one."}{/if}
</span>
{#if open && CONNECT.page}<div class="way"><CONNECT.page /></div>{/if}
{#if (admin && !open) || onstop}
  <div class="btns">
    {#if admin && !open}<button type="button" class="b sm" class:p={!mine} onclick={() => (open = true)}>Connect an AI</button>{/if}
    {#if onstop}<button type="button" class="b sm" disabled={stopping} onclick={onstop}>{stopping ? "Stopping" : "Withdraw the question"}</button>{/if}
  </div>
{/if}

<style>
  .way {
    justify-self: stretch;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--surface);
  }
  /* The box to write in lies over the end of a conversation: what is typed here never stands below it. */
  .way :global(:is(input, button, a, select)) {
    scroll-margin: 90px 0 200px;
  }
</style>
