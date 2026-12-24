<script lang="ts">
  // Before a move (E-960): what it brings, and the one question there is,
  // where the company is today. The domain usually says it already.
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";
  import First from "../../ds/page/First.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Passage, { type Load } from "../../ds/viz/Passage.svelte";
  import { mark } from "../../lib/logos";
  import { PROVIDERS, providerOf, type Provider } from "../../lib/switchover";

  let { found, mail, company, busy, onstart }: { found?: Provider; /** The cell has a mail server, so mail can come along. */ mail: boolean; company: string; busy: boolean; onstart: (p: Provider) => void } = $props();
  const at = $derived(found && providerOf(found));
  const logos = $derived((at ? [at] : PROVIDERS).map((p) => ({ title: p.title, mark: mark([p.logo]) })));
  const loads = $derived<Load[]>([
    { key: "people", icon: "team", title: "Everyone", note: "with their account", state: "runs" },
    { key: "mail", icon: "mail", title: "Mail", note: mail ? "every folder, and the rules" : "stays where it is", state: mail ? "runs" : "waits" },
    { key: "dates", icon: "clock", title: "Calendars, contacts", note: "with everything in them", state: "runs" },
    { key: "files", icon: "files", title: "Files", note: "of people and of teams", state: "runs" },
  ]);
  const HOW: [IconName, string, string][] = [
    ["login", "You let me in", "An administrator signs in there once. I only read."],
    ["team", "You see who comes along", "Everyone who works there, with what they have. You change what you like."],
    ["cloud", "I copy in the background", "Everyone goes on working as before. Nobody notices anything."],
    ["good", "You say when", "Then everyone gets an invite in the mailbox they know, and works here from the next morning."],
  ];
</script>

<Head title={at ? `Bring your company here from ${at.title}.` : "Bring your company here."} sub="All of it comes along: people, mail, calendars, contacts and files. Nothing is lost, and nothing is deleted there." dot="none" />
<div class="dgrid begin">
  <First title={at ? `You are at ${at.title}, right?` : "Where are you today?"} why={at ? "The mail of your domain arrives there. I would begin with a look at what you have; that changes nothing." : "I begin with a look at what you have there. That changes nothing, and you decide afterwards."} label="What comes along: everyone with their account, mail, calendars, contacts and files, from {at?.title ?? 'Microsoft 365 or Google Workspace'} into your cell">
    {#snippet picture()}<Passage from={{ title: at?.title ?? "Where you are", note: "stays as it is", marks: logos }} to={{ title: company || "Your cell", note: "yours" }} {loads} label="" />{/snippet}
    <div class="pick">
      {#each at ? [at, ...PROVIDERS.filter((p) => p !== at)] : PROVIDERS as p (p.id)}
        <button type="button" class="from" class:main={p === at} disabled={busy} onclick={() => onstart(p.id)}>
          <AppIcon title={p.title} mark={mark([p.logo])} size={36} />
          <span><b>{p === at ? `Yes, start with ${p.title}` : p.title}</b>{#if p !== at}<small>{at ? "No, we are there" : p.id === "microsoft" ? "Outlook, Teams, OneDrive" : "Gmail, Calendar, Drive"}</small>{/if}</span>
          <Icon name="arrow" size={14} />
        </button>
      {/each}
    </div>
  </First>
  {#if !mail}<Section icon="mail" title="Mail" statement="Your mail would stay where it is" caption="This cell has no mail server of its own yet. Switch it on first, and the mailboxes come along too." wide><div class="act"><a class="b p" href="/mail">Set up mail</a></div></Section>{/if}
  <Section icon="map" title="How it goes" statement="Three small steps for you, the work is mine" wide>
    <ol class="how">
      {#each HOW as [icon, t, note], i (t)}<li style:--i={i}><span class="ic"><Icon name={icon} size={18} /></span><b>{t}</b><small>{note}</small></li>{/each}
    </ol>
  </Section>
</div>

<style>
  .begin {
    margin-top: var(--s8);
  }
  .pick {
    display: grid;
    gap: 8px;
  }
  .from {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 14px;
    padding: 12px 16px 12px 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    text-align: left;
    transition: background var(--d1) var(--ease), transform var(--d1) var(--ease);
  }
  .from:hover:not(:disabled) {
    background: var(--hl2, var(--tint2));
  }
  .from.main {
    background: var(--primary);
    color: var(--on-primary);
  }
  .from.main:hover:not(:disabled) {
    background: var(--primary);
    transform: translateY(-1px);
  }
  .from:disabled {
    opacity: 0.6;
    cursor: default;
  }
  .from b {
    display: block;
    font-size: var(--t-body);
    font-weight: 600;
  }
  .from small {
    display: block;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .how {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: var(--s5);
    margin: var(--s5) 0 var(--s2);
    padding: 0;
    list-style: none;
  }
  .how li {
    display: grid;
    align-content: start;
    gap: 4px;
  }
  .ic {
    display: grid;
    place-items: center;
    width: 36px;
    height: 36px;
    margin-bottom: 8px;
    border-radius: 50%;
    background: var(--bg-page);
  }
  .how b {
    font-size: var(--t-body);
    font-weight: 600;
  }
  .how small {
    font-size: var(--t-sm);
    line-height: 1.4;
    color: var(--mute);
    text-wrap: pretty;
  }
  @container sec (max-width: 760px) {
    .how {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
  @container sec (max-width: 460px) {
    .how {
      grid-template-columns: minmax(0, 1fr);
      gap: var(--s4);
    }
    .how li {
      grid-template-columns: 36px minmax(0, 1fr);
      column-gap: 14px;
    }
    .ic {
      grid-row: 1 / 3;
      margin: 0;
    }
  }
</style>
