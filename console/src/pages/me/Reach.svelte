<script lang="ts">
  // Where warnings reach the admins (E-267, E-556): threads from the
  // agent to the person's mail and to every channel, by logo. The switch with the moon
  // says whether an emergency also comes by mail in the quiet hours.
  import type { components } from "../../lib/api/schema";
  import { mark } from "../../lib/logos";
  import type { Mine, Preferences } from "../../lib/prefs.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Wires, { type Wire } from "../../ds/viz/Wires.svelte";
  import Switch from "../deploy/Switch.svelte";
  import Result from "./Result.svelte";

  let { draft, mine, channels, username, result, save, onopen }: { draft: Preferences; mine: Mine; channels?: components["schemas"]["Channel"][]; username: string; result: { saved?: boolean; failed?: unknown; again: () => void } | null; save: (change: Partial<Preferences>) => void; onopen: () => void } = $props();
  const list = $derived(channels ?? []);
  // Light runs where an emergency comes through at night, too.
  const wires = $derived<Wire[]>([
    { from: "me", to: "mail", state: mine.mail && (draft.emergency === "mail" || !list.length) ? "works" : "rest" },
    ...list.slice(0, 2).map((c): Wire => ({ from: "me", to: c.name })),
    ...(list.length ? [] : [{ from: "me", to: "more", state: "rest" } as Wire]),
  ]);
  const places = $derived((mine.mail ? 1 : 0) + list.length);
</script>

<Section
  icon="bell"
  title="Where warnings reach you"
  need={!places}
  statement={!places ? "No warning can reach you" : !mine.mail ? "In your channels, not by mail" : list.length ? `By mail and in ${list.length === 1 ? "one more place" : `${list.length} more places`}` : "By mail only"}
>
  {#snippet link()}<button class="lk" onclick={onopen}>Channels ›</button>{/snippet}
  <div class="fan">
    <Wires {wires} />
    <span data-at="me"><Mascot mood="neutral" size={40} /></span>
    <div class="to">
      {#if mine.mail}
        <span class="w"><span class="c" data-at="mail"><Icon name="mail" size={18} /><b>{mine.mail}</b>{#if list.length}<span class="nt"><Icon name="moon" size={15} /><small>At night</small><Switch on={draft.emergency === "mail"} label="In your quiet hours, an emergency also comes by mail" onflip={() => save({ emergency: draft.emergency === "mail" ? "channels" : "mail" })} /></span>{/if}</span></span>
      {:else}
        <a class="w none" href="/team/{encodeURIComponent(username)}"><span class="c" data-at="mail"><Icon name="mail" size={18} /><b>Add your mail address ›</b></span></a>
      {/if}
      {#each list.slice(0, 2) as c (c.name)}
        <button class="w" onclick={onopen}><span class="c" data-at={c.name}><AppIcon title={c.service} mark={mark([c.service])} size={28} /><b>{c.name}</b></span></button>
      {/each}
      {#if list.length > 2}<button class="lk more" onclick={onopen}>{list.length - 2} more ›</button>{/if}
      {#if !list.length}<button class="w none" onclick={onopen}><span class="c" data-at="more"><Icon name="plus" size={18} /><b>Add a second way ›</b></span></button>{/if}
    </div>
  </div>
  <Result {result} doing="saving how an emergency reaches you" />
  <Tech cells={[["Warnings go to", mine.mail || "no mail address"], ["Emergencies", draft.emergency === "channels" ? "the cell's channels only, while it has one" : "mail and the cell's channels"]]} />
</Section>

<style>
  .fan {
    position: relative;
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 14px clamp(28px, 12cqw, 64px);
    align-items: center;
    margin: var(--s4) 0 var(--s3);
  }
  .to {
    display: grid;
    gap: 8px;
  }
  .w {
    display: grid;
    padding: 0;
    background: none;
    color: inherit;
    text-align: left;
    text-decoration: none;
  }
  .c {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
    min-height: 52px;
    padding: 8px 14px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    transition: box-shadow var(--d1) var(--ease);
  }
  .w.none .c {
    color: var(--mute);
  }
  :is(a, button).w:hover .c,
  :is(a, button).w:focus-visible .c {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .w:focus-visible {
    outline: 0;
  }
  .nt {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-left: auto;
  }
  b {
    flex: 1 1 140px;
    min-width: 0;
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    white-space: nowrap;
  }
  .more {
    justify-self: start;
    font-size: var(--t-sm);
  }
</style>
