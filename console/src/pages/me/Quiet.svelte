<script lang="ts">
  // When the agents leave the person alone (E-555): a day with the sun and
  // the moon over it, and two handles to pull the quiet hours by. Kept in
  // the cell's time zone; letting go of a handle saves.
  import type { Mine, Preferences } from "../../lib/prefs.svelte";
  import { hh, hourIn, quiet } from "../../lib/soul";
  import Failure from "../../lib/ui/Failure.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Day from "./Day.svelte";
  import Result from "./Result.svelte";

  let { draft, mine, lost, result, save, onretry }: { draft: Preferences | null; mine?: Mine; lost: unknown; result: { saved?: boolean; failed?: unknown; again: () => void } | null; save: (change: Partial<Preferences>) => void; onretry: () => void } = $props();

  // Where the handles are while they move; let go, they are what is saved.
  let moving = $state<{ from: number; until: number } | null>(null);
  const from = $derived(moving?.from ?? draft?.quietFrom ?? 0);
  const until = $derived(moving?.until ?? draft?.quietUntil ?? 0);
  const calm = $derived(quiet(from, until));
  const move = (change: Partial<{ from: number; until: number }>) => (moving = { from, until, ...change });
  function let_go() {
    if (moving) save({ quietFrom: moving.from, quietUntil: moving.until });
    moving = null;
  }
</script>

{#if !mine || !draft}
  <Section icon="moon" title="When I get in touch" statement="Your quiet hours did not load"><Failure error={lost} doing="reading your quiet hours" {onretry} /></Section>
{:else}
  <Section
    icon="moon"
    title="When I get in touch"
    statement={calm.length ? `Quiet from ${hh(from)} until ${hh(until)}` : "No quiet hours"}
    caption={!calm.length ? "I may write you at any hour. With quiet hours, what can wait is ready for you in the morning." : mine.warned ? "What comes up then waits for the morning. Only an emergency comes through: data at risk, or nobody can work." : "Today only admins get warnings by mail, so your quiet hours change nothing yet."}
  >
    <Day bind:from={() => from, (v) => move({ from: v })} bind:until={() => until, (v) => move({ until: v })} now={mine ? hourIn(mine.timeZone) : undefined} ondone={let_go} />
    <p class="say">
      {#if calm.length}Pull the handles to change it, or <button class="lk" onclick={() => save({ quietFrom: 0, quietUntil: 0 })}>always reach me ›</button>
      {:else}<button class="lk" onclick={() => save({ quietFrom: 18, quietUntil: 8 })}>Quiet evenings, 18:00 until 08:00 ›</button>{/if}
    </p>
    <Result {result} doing="saving your quiet hours" />
    <Tech cells={[["Time zone", `${mine.timeZone}, the cell's`], ["A call or text", "an incident service as a channel"]]} />
  </Section>
{/if}

<style>
  .say {
    margin: var(--s3) 0 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .say .lk {
    font-size: inherit;
    padding: 0;
  }
</style>
