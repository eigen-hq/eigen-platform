<script lang="ts">
  // Where warnings reach the admins (E-267, E-556): from the cell to the
  // person's mail and to every channel, by logo. The switch with the moon
  // says whether an emergency also comes by mail in the quiet hours.
  import type { components } from "../../lib/api/schema";
  import { mark } from "../../lib/logos";
  import type { Mine, Preferences } from "../../lib/prefs.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Switch from "../deploy/Switch.svelte";
  import Result from "./Result.svelte";

  let { draft, mine, channels, username, result, save, onopen }: { draft: Preferences; mine: Mine; channels?: components["schemas"]["Channel"][]; username: string; result: { saved?: boolean; failed?: unknown; again: () => void } | null; save: (change: Partial<Preferences>) => void; onopen: () => void } = $props();
  const list = $derived(channels ?? []);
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
    <Mascot mood="neutral" size={40} />
    <div class="to">
      {#if mine.mail}
        <span class="w" class:strong={draft.emergency === "mail"}><i></i><span class="c"><Icon name="mail" size={18} /><b>{mine.mail}</b>{#if list.length}<span class="nt"><Icon name="moon" size={15} /><small>At night</small><Switch on={draft.emergency === "mail"} label="In your quiet hours, an emergency also comes by mail" onflip={() => save({ emergency: draft.emergency === "mail" ? "channels" : "mail" })} /></span>{/if}</span></span>
      {:else}
        <a class="w none" href="/team/{encodeURIComponent(username)}"><i></i><span class="c"><Icon name="mail" size={18} /><b>Add your mail address ›</b></span></a>
      {/if}
      {#each list.slice(0, 2) as c (c.name)}
        <button class="w strong" onclick={onopen}><i></i><span class="c"><AppIcon title={c.service} mark={mark([c.service])} size={28} /><b>{c.name}</b></span></button>
      {/each}
      {#if list.length > 2}<button class="lk more" onclick={onopen}>{list.length - 2} more ›</button>{/if}
      {#if !list.length}<button class="w none" onclick={onopen}><i></i><span class="c"><Icon name="plus" size={18} /><b>Add a second way ›</b></span></button>{/if}
    </div>
  </div>
  <Result {result} doing="saving how an emergency reaches you" />
  <Tech cells={[["Warnings go to", mine.mail || "no mail address"], ["Emergencies", draft.emergency === "channels" ? "the cell's channels only, while it has one" : "mail and the cell's channels"]]} />
</Section>

<style>
  .fan {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 14px;
    align-items: center;
    margin: var(--s4) 0 var(--s3);
  }
  .to {
    display: grid;
    gap: 8px;
    border-left: 1.5px solid var(--hl3);
  }
  .w {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr);
    align-items: center;
    padding: 0;
    background: none;
    color: inherit;
    text-align: left;
    text-decoration: none;
  }
  .w i {
    border-top: 1.5px solid var(--hl3);
    transform-origin: left;
  }
  .w.strong i {
    border-top: 2px solid var(--ink);
  }
  .w.none i {
    border-top: 1.5px dashed var(--hl3);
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
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--line);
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
    margin-left: 24px;
    font-size: var(--t-sm);
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .w i {
      animation: growx 0.5s var(--ease) 0.2s backwards;
    }
  }
</style>
