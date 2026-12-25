<script lang="ts">
  // When the agents leave the person alone (E-555): a day with the sun and
  // the moon over it, and two handles to pull the quiet hours by. Kept in
  // the cell's time zone; letting go of a handle saves.
  import type { Mine, Preferences } from "../../lib/prefs.svelte";
  import { hh, hourIn, quiet } from "../../lib/soul";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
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
  >
    <Day bind:from={() => from, (v) => move({ from: v })} bind:until={() => until, (v) => move({ until: v })} now={mine ? hourIn(mine.timeZone) : undefined} ondone={let_go} />
    {#if calm.length && mine.warned}
      <ul>
        <li><Icon name="mail" size={15} />Waits until {hh(until)}</li>
        <li class="now"><Icon name="bell" size={15} />Emergencies ring</li>
      </ul>
    {:else if calm.length}<p class="say">Until {hh(until)} I keep still, on your phone too.</p>{/if}
    {#if calm.length}<button class="lk" onclick={() => save({ quietFrom: 0, quietUntil: 0 })}>Always reach me ›</button>
    {:else}<button class="lk" onclick={() => save({ quietFrom: 18, quietUntil: 8 })}>Quiet from 18:00 until 08:00 ›</button>{/if}
    <Result {result} doing="saving your quiet hours" />
    <Tech cells={[["Time zone", `${mine.timeZone}, the cell's`], ["A call or text", "an incident service as a channel"]]} />
  </Section>
{/if}

<style>
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    margin: var(--s4) 0 var(--s3);
    padding: 0;
    list-style: none;
  }
  li {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 32px;
    padding: 0 14px 0 11px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-cap);
    font-weight: 500;
  }
  .now :global(svg) {
    color: var(--bad);
  }
  .say {
    margin: var(--s3) 0;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .lk {
    display: block;
    padding: 0;
    font-size: var(--t-sm) !important;
  }
</style>
