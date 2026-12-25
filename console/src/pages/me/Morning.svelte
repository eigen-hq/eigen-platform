<script lang="ts">
  // The word in the morning (E-1140): how what waits reaches the person while
  // no page is open, as it looks on their phone, and the switch that ends it.
  // A phone is connected on the start page, on the phone itself.
  import type { components } from "../../lib/api/schema";
  import type { Preferences } from "../../lib/prefs.svelte";
  import { hh } from "../../lib/soul";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Switch from "../deploy/Switch.svelte";
  import Result from "./Result.svelte";

  let { draft, notices, lost, result, save, onmail, onretry }: { draft: Preferences | null; notices?: components["schemas"]["MyNotices"]; lost: unknown; result: { saved?: boolean; failed?: unknown; again: () => void } | null; save: (change: Partial<Preferences>) => void; onmail: () => void; onretry: () => void } = $props();

  const on = $derived(draft?.morning !== "off");
  const phones = $derived((notices?.browsers ?? []).map((b) => b.name));
  const where = $derived(phones.length < 2 ? phones[0] : phones.length === 2 ? `${phones[0]} and ${phones[1]}` : `${phones[0]} and ${phones.length - 1} more`);
  // The way it takes, told apart from whether they want it: the switch is
  // turned here, before the platform says so.
  const way = $derived(phones.length ? "phone" : notices?.morning === "nothing" ? "none" : notices?.morning === "assistant" ? "assistant" : "mail");
</script>

{#if !notices || !draft}
  <Section icon="sun" title="In the morning" statement="How I tell you what waits did not load"><Failure error={lost} doing="reading how I tell you what waits" {onretry} /></Section>
{:else}
  <Section icon="sun" title="In the morning" statement={!on ? "I leave you alone" : way === "none" ? "I have no way to reach you" : way === "assistant" ? "Your assistant tells you what waits" : `At ${hh(notices.hour)} I tell you what waits`}>
    <div class="note" class:off={!on || way === "none"} role="group" aria-label="An example">
      <Mascot mood="hello" size={32} />
      <div><b>3 things wait for you</b><span>Call the tax office back</span></div>
      {#if way !== "assistant"}<time>{hh(notices.hour)}</time>{/if}
    </div>
    <div class="how">
      {#if !on}<p>What waits is on your start page whenever you look.</p>
      {:else if way === "phone"}<p>On {where}, once a day and only when something is new. What cannot wait comes at once.</p>
      {:else if way === "assistant"}<p>It mails you that every working day, so I do not write a second time.</p>
      {:else if way === "mail"}<p>By mail, on working days and only when something is new.</p>
      {:else}<p>Your account has no mail address. Connect your phone, or tell me where to write.</p>{/if}
      <Switch {on} label="Tell me in the morning what waits for me" onflip={() => save({ morning: on ? "off" : "on" })} />
    </div>
    {#if notices.connectAt}<a class="lk" href={phones.length ? new URL("/me", notices.connectAt).href : notices.connectAt} target="_blank" rel="noreferrer">{phones.length ? "My phones and browsers" : "Tell me on my phone"} ›</a>{/if}
    {#if way === "none"}<button class="lk" onclick={onmail}>Add my mail address ›</button>{/if}
    <Result {result} doing="saving how I tell you what waits" />
  </Section>
{/if}

<style>
  .note {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 12px;
    margin: var(--s4) 0 var(--s3);
    padding: 12px 16px 12px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    transition: opacity var(--d2) var(--ease);
  }
  .note.off {
    opacity: 0.5;
  }
  .note div {
    display: grid;
    min-width: 0;
  }
  .note b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .note span,
  time {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  time {
    align-self: start;
    font-variant-numeric: tabular-nums;
  }
  .how {
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--s4);
    margin: var(--s3) 0;
  }
  .how p {
    margin: 0;
    font-size: var(--t-sm);
    color: var(--mute);
    text-wrap: pretty;
  }
  .lk {
    display: block;
    width: fit-content;
    margin-top: 6px;
    padding: 0;
    font-size: var(--t-sm) !important;
  }
</style>
