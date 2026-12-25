<script lang="ts">
  // What the agent recommends, each way with its button, and before it what a
  // round found (E-891). In a round's letter each one stands for itself: what
  // somebody took up says so, and the rest can still be taken up, also once
  // the conversation went on (E-1039).
  import type { components } from "../../lib/api/schema";
  import { optionKey } from "../../lib/task";
  import Failure from "../../lib/ui/Failure.svelte";
  import Prose from "../../lib/ui/Prose.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Ok from "../page/Ok.svelte";
  import type { Followed } from "./follow.svelte";
  import ProposedChange from "./ProposedChange.svelte";

  let { f, a, letter = false, taken = [], closed = false, steps = 0, onstep, onreply }: {
    f: Followed;
    a: components["schemas"]["TaskAnswer"];
    /** It is a round's letter: it says what was found and repaired, not only what to decide. */
    letter?: boolean;
    /** The options somebody said yes to, counted from 1. */
    taken?: number[];
    /** Nobody replies here: the conversation is somebody else's. */
    closed?: boolean;
    /** How many steps the task has, for the marks in the text, and what a tap on one does. */
    steps?: number;
    onstep?: (n: number) => void;
    /** Sends a reply at once. */
    onreply: (text: string) => Promise<void>;
  } = $props();

  const found = $derived(letter ? (a.findings ?? []).filter((x) => x.status !== "ruledOut") : []);
  const options = $derived(a.options ?? []);
  let busy = $state(-1);
  let failed = $state<{ i: number; error: unknown } | null>(null);
  async function take(i: number) {
    busy = i;
    failed = null;
    try {
      await onreply(`Go with option ${i + 1}: ${options[i]!.title}`);
    } catch (error) {
      failed = { i, error };
    } finally {
      busy = -1;
    }
  }
</script>

{#if found.length}
  <ul class="tk-told">{#each found as x, i (i)}<li><Icon name="check" size={13} /><span><Prose inline text={x.claim} known={f.known} apps={f.byName} {steps} {onstep} /></span></li>{/each}</ul>
{/if}
{#if options.length}
  <div class="tk-opts">
    {#each options as o, i (optionKey(o, i))}
      <div class="tk-o" class:rec={o.recommended}>
        <div class="ot">
          <b><Prose inline text={o.title} known={f.known} apps={f.byName} {steps} {onstep} /></b>
          {#if o.recommended && options.length > 1}<span class="pick">My pick</span>{/if}
        </div>
        {#if o.why}<p class="why"><Prose inline text={o.why} known={f.known} apps={f.byName} {steps} {onstep} /></p>{/if}
        {#if o.effort || o.done || o.risk}
          <p class="cost">{[o.effort, o.done && `done when ${o.done.charAt(0).toLowerCase()}${o.done.slice(1)}`, o.risk && `${o.risk} risk`].filter(Boolean).join(" · ")}</p>
        {/if}
        {#if o.change}
          <ProposedChange {f} name={o.change} {closed} />
        {:else if taken.includes(i + 1)}
          <Ok text="Agreed" />
        {:else if !closed}
          <div class="btns"><button type="button" class="b sm" class:p={o.recommended} disabled={busy >= 0} onclick={() => take(i)}>{busy === i ? "Sending" : "Go with this"}</button></div>
          {#if failed?.i === i}<Failure error={failed.error} />{/if}
        {/if}
      </div>
    {/each}
  </div>
{/if}
