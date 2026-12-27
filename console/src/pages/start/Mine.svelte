<script lang="ts">
  // The start of someone who runs nothing here (E-870): the apps they were
  // invited for, each one tap away, and under them what the company knows.
  // Someone from outside (E-939) reads whose apps these are, until when they
  // get in and whom to ask instead.
  import { api, must } from "../../lib/api/client";
  import { called } from "../../lib/api/auth";
  import type { components } from "../../lib/api/schema";
  import { logoKeys, mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import First from "../../ds/page/First.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Unread from "../../ds/page/Unread.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import { ask } from "../../shell/ask.svelte";
  import type { PageProps } from "../page";

  let { me }: PageProps = $props();
  let apps = $state.raw<components["schemas"]["MyApp"][]>();
  let failed = $state<unknown>(null);
  async function load() {
    try {
      apps = must(await api.GET("/v0/me/apps"));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  // An app that is still being set up comes up here by itself.
  $effect(() => {
    void load();
    const t = setInterval(() => document.hidden || load(), 15_000);
    return () => clearInterval(t);
  });
  const h = new Date().getHours();
  const out = $derived(me.outside);
  const last = $derived(out?.until ? new Date(out.until).toLocaleDateString("en", { month: "long", day: "numeric", year: "numeric" }) : "");
  const open = $derived.by(() => {
    const n = apps?.length ?? 0;
    if (out) return n ? `${out.company || "Your host"} opened ${n === 1 ? "one app" : `${n} apps`} for you${last ? `, until ${last}` : ""}.` : "";
    return n ? `${n === 1 ? "One app is here for you. You are signed in to it" : `${n} apps are here for you. You are signed in to all of them`} already.` : "Your apps are on their way.";
  });
  const hello = $derived(`${h < 5 || h > 17 ? "Good evening" : h < 11 ? "Good morning" : "Hello"}, ${called() || me.username}.`);
</script>

{#if apps}<Head title={hello} sub={open} />{:else if !failed}<Waiting title="Fetching your apps" />{/if}
{#if failed}<Unread what="your apps" error={failed} stale={!!apps} onretry={load} />{/if}

{#if apps?.length}
  <ul class="dwrap apps">
    {#each apps as a, i (a.name)}
      {@const job = a.usedFor || a.capabilities[0]?.title}
      <li style:--i={i}>
        <a href={a.url} target="_blank" rel="noopener noreferrer">
          <AppIcon title={a.title} mark={mark(logoKeys({ name: a.name, title: a.title }))} size={56} />
          <b>{job ?? a.title}</b>
          <small>{job && job !== a.title ? a.title : "Open"}<Icon name="go" size={11} /></small>
        </a>
      </li>
    {/each}
  </ul>
{:else if apps && out}
  <div class="dwrap"><First title="No app is open to you right now" label="Someone gives you access, the app shows up here, you open it." why="{out.invitedBy || `Your contact at ${out.company || 'the company'}`} can let you in to one. It shows up here by itself." stops={[{ key: "in", title: `${out.invitedBy?.split(/\s+/)[0] || "Your contact"} gives you access`, icon: "team" }, { key: "here", title: "It shows up here", icon: "apps", empty: true }, { key: "open", title: "You open it, signed in already", icon: "check", empty: true }]} /></div>
{:else if apps}
  <div class="dwrap"><First title="Nothing to open yet" label="An admin adds an app, it shows up here, you open it." why="Your admins are still setting up the first apps. Each one shows up here by itself as soon as you can use it." stops={[{ key: "admin", title: "An admin adds an app", icon: "team" }, { key: "here", title: "It shows up here", icon: "apps", empty: true }, { key: "in", title: "You open it, signed in already", icon: "check", empty: true }]} /></div>
{/if}
{#if apps && out}
  <div class="dwrap more"><Row icon="chat" title="Something is missing, or does not work?" note="Ask {out.invitedBy ? `${out.invitedBy}, who invited you` : `your contact at ${out.company || 'the company'}`}. They can open more for you{last ? ' or move the end' : ''}." /></div>
{:else if apps}
  <div class="dwrap more">
    {#if ask.can}
      <Row icon="chat" title="Something does not work, or you need something?" note="Tell me in your own words. I look after it, and I bring in a person when it takes one.">
        {#snippet trail()}<button type="button" class="b" onclick={() => ask.open()}>Ask me</button>{/snippet}
      </Row>
    {/if}
    <Row icon="know" title="What your company knows" note="Search what others wrote down, or share something yourself." href="/knowledge" />
  </div>
{/if}

<style>
  .apps {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(148px, 1fr));
    gap: 12px;
    margin-block: var(--s5) 0;
    list-style: none;
  }
  li {
    animation: rise 0.5s var(--ease) both;
    animation-delay: calc(var(--i) * 60ms);
  }
  a {
    display: grid;
    justify-items: center;
    gap: 4px;
    height: 100%;
    padding: var(--s5) 12px;
    border-radius: var(--r-lg);
    background: var(--surface);
    text-align: center;
    transition: transform var(--d2) var(--ease), box-shadow var(--d2) var(--ease);
  }
  a:hover {
    transform: translateY(-3px);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  b {
    margin-top: 10px;
    font-size: var(--t-body);
  }
  small {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .more {
    margin-top: var(--s5);
  }
  @media (max-width: 720px) {
    .apps {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
