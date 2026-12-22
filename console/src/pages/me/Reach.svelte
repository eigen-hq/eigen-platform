<script lang="ts">
  // Where the platform reaches the person (E-267, E-556, E-785): threads
  // from the agent to their mail, which a tap changes, and for admins to
  // every channel, by logo. The switch with the moon says whether an
  // emergency also comes by mail in the quiet hours.
  import type { components } from "../../lib/api/schema";
  import { mark } from "../../lib/logos";
  import { atMailbox, mailService, type MailAddress } from "../../lib/mailaddress";
  import type { Mine, Preferences } from "../../lib/prefs.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Tech from "../../ds/page/Tech.svelte";
  import Wires, { type Wire } from "../../ds/viz/Wires.svelte";
  import Switch from "../deploy/Switch.svelte";
  import Result from "./Result.svelte";

  let { draft, mail, mine, admin, channels, result, save, onopen, onmail }: { draft: Preferences; mail: MailAddress; mine: Mine; admin: boolean; channels?: components["schemas"]["Channel"][]; result: { saved?: boolean; failed?: unknown; again: () => void } | null; save: (change: Partial<Preferences>) => void; onopen: () => void; onmail: () => void } = $props();
  const list = $derived(channels ?? []);
  // Light runs where an emergency comes through at night, too.
  const wires = $derived<Wire[]>([
    { from: "me", to: "mail", state: mail.address && (draft.emergency === "mail" || !list.length) ? "works" : "rest" },
    ...list.slice(0, 2).map((c): Wire => ({ from: "me", to: c.name })),
    ...(list.length || !admin ? [] : [{ from: "me", to: "more", state: "rest" } as Wire]),
  ]);
  const places = $derived((mail.address ? 1 : 0) + list.length);
  const logo = $derived(mark([mailService(mail.address)]));
</script>

<Section
  icon="bell"
  title="Where I reach you"
  need={!places && mine.warned}
  statement={!places ? (mine.warned ? "No warning can reach you" : "Only in here so far") : !admin ? (atMailbox(mail) ? "In your mailbox here" : "By mail") : !mail.address ? "In your channels, not by mail" : list.length ? `By mail and in ${list.length === 1 ? "one more place" : `${list.length} more places`}` : "By mail only"}
>
  {#snippet link()}{#if admin}<button class="lk" onclick={onopen}>Channels ›</button>{/if}{/snippet}
  <div class="fan">
    <Wires {wires} />
    <span data-at="me"><Mascot mood="neutral" size={40} /></span>
    <div class="to">
      {#if mail.address}
        <span class="w"><span class="c" data-at="mail">{#if logo}<AppIcon title={mail.address} mark={logo} size={28} />{:else}<Icon name={atMailbox(mail) ? "mx" : "mail"} size={18} />{/if}<b>{mail.address}</b><button class="b sm" aria-label="Change where I write you" onclick={onmail}>Change</button>{#if list.length}<span class="nt"><Icon name="moon" size={15} /><small>At night</small><Switch on={draft.emergency === "mail"} label="In your quiet hours, an emergency also comes by mail" onflip={() => save({ emergency: draft.emergency === "mail" ? "channels" : "mail" })} /></span>{/if}</span></span>
      {:else}
        <button class="w none" onclick={onmail}><span class="c" data-at="mail"><Icon name="mail" size={18} /><b>Add your mail address ›</b></span></button>
      {/if}
      {#each list.slice(0, 2) as c (c.name)}
        <button class="w" onclick={onopen}><span class="c" data-at={c.name}><AppIcon title={c.service} mark={mark([c.service])} size={28} /><b>{c.name}</b></span></button>
      {/each}
      {#if list.length > 2}<button class="lk more" onclick={onopen}>{list.length - 2} more ›</button>{/if}
      {#if !list.length && admin}<button class="w none" onclick={onopen}><span class="c" data-at="more"><Icon name="plus" size={18} /><b>Add a second way ›</b></span></button>{/if}
    </div>
  </div>
  <Result {result} doing="saving how an emergency reaches you" />
  <Tech cells={[["Mail goes to", mail.address || "nowhere"], ["Apps know you as", mail.apps || "not yet"], ...(mine.warned ? [["Emergencies", draft.emergency === "channels" ? "the cell's channels only, while it has one" : "mail and the cell's channels"] as [string, string]] : [])]} />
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
  button.w:hover .c,
  button.w:focus-visible .c {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .w:focus-visible {
    outline: 0;
  }
  .nt {
    flex: 1 0 100%;
    display: flex;
    align-items: center;
    gap: 8px;
    padding-left: 30px;
  }
  .c .b {
    background: var(--surface);
  }
  b {
    flex: 1 1 140px;
    min-width: 0;
    font-size: var(--t-sm);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  @container (max-width: 380px) {
    .c .b {
      margin-left: 30px;
    }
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
