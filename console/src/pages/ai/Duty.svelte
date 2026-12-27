<script lang="ts">
  // Whose assistant does the agents' work (E-893): how often it comes, when
  // it was last here, what it did. When it stays away, the way back.
  import { api, must } from "../../lib/api/client";
  import { dutySays, type Duty } from "../../lib/duty";
  import Failure from "../../lib/ui/Failure.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Section from "../../ds/page/Section.svelte";

  let { duty, onsteps, onadd, onended }: { duty: Duty; /** Its plan and how to set it up. */ onsteps: () => void; /** An AI of the cell's own instead: given while it has none, when the page's head already says who comes by. */ onadd?: () => void; onended: () => void } = $props();
  const says = $derived(dutySays(duty));
  let busy = $state(false);
  let failed = $state<unknown>(null);
  async function end() {
    busy = true;
    failed = null;
    try {
      must(await api.DELETE("/v0/duty"));
      onended();
    } catch (e) {
      failed = e;
    } finally {
      busy = false;
    }
  }
</script>

<Section icon="clock" title="Who does the agents' work" wide need={duty.late} statement={onadd ? says.last : says.statement} caption={onadd ? says.work : `${says.last}. ${says.work}`}>
  {#snippet link()}<button class="lk" onclick={onsteps}>{duty.yours ? "Its task ›" : "Let mine do it ›"}</button>{/snippet}
  <div class="du">
    <Mascot mood={duty.late ? "ask" : "happy"} size={56} />
    <p>
      {#if duty.late}
        Backups, updates and checks go on by themselves. But nobody looks into what goes wrong. {duty.yours ? "Look whether its task still runs in your assistant, and whether it is still connected here." : "Ask its owner whether its task still runs, or let yours do it."}
      {:else}
        It takes what waits for the agents and does it by their rules, on the subscription {duty.yours ? "you" : "its owner"} already {duty.yours ? "pay" : "pays"} for. What needs a person's approval waits here as always.
      {/if}
    </p>
  </div>
  {#if failed}<Failure error={failed} doing="ending this" onretry={end} />{/if}
  <div class="pline0 end">
    {#if duty.late}<button class="b p" onclick={onsteps}>{duty.yours ? "Show me its task" : "Let mine do it"}</button>{/if}
    {#if onadd}<button class="b" class:p={!duty.late} onclick={onadd}>Give the cell its own AI</button>{/if}
    <button class="b" disabled={busy} onclick={end}>{busy ? "One moment …" : "Do not wait for it any more"}</button>
  </div>
</Section>

<style>
  .du {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    align-items: center;
    gap: var(--s4);
    margin: var(--s4) 0;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .du p {
    margin: 0;
    max-width: 68ch;
    line-height: 1.5;
    text-wrap: pretty;
  }
  @container sec (max-width: 520px) {
    .du {
      align-items: start;
      padding: var(--s3);
      gap: var(--s3);
    }
  }
</style>
