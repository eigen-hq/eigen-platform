<script lang="ts">
  // The settings of someone from outside (E-939): how they sign in, where
  // mail reaches them, how it looks, what is kept about them, and the way out. What the agents know
  // or do for the people of the company has no place here.
  import { api, must } from "../../lib/api/client";
  import { fullName } from "../../lib/api/auth";
  import type { components } from "../../lib/api/schema";
  import type { MailAddress as Mail } from "../../lib/mailaddress";
  import { initials } from "../../lib/team";
  import Failure from "../../lib/ui/Failure.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Sheet from "../../ds/Sheet.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Row from "../../ds/page/Row.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Looks from "./Looks.svelte";
  import MailAddress from "./MailAddress.svelte";
  import MyData from "./MyData.svelte";
  import MySessions from "./MySessions.svelte";
  import MySignIn from "./MySignIn.svelte";
  import Fence from "../../ds/page/Fence.svelte";

  let { me, onsignout }: { me: components["schemas"]["Caller"]; onsignout: () => void } = $props();
  let mail = $state<Mail>();
  let failed = $state<unknown>(null);
  let open = $state(false);
  async function load() {
    try {
      mail = must(await api.GET("/v0/me/mail-address"));
      failed = null;
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => void load());
  const name = $derived(fullName() || me.username);
</script>

<Head title="Your account here." sub={me.outside?.company ? `It opens only what ${me.outside.company} let you in to.` : ""} />
<div class="dgrid">
  <MySignIn />
  <MySessions />
  <Section icon="mail" title="Where mail reaches you" statement={mail ? mail.address || "No mail address yet" : failed ? "Your mail address did not load" : "One moment"}>
    {#if failed}<Failure error={failed} doing="loading your mail address" onretry={load} />
    {:else if mail}<Row icon="key" title="A new password comes there too" note="Keep it one that only you read.">{#snippet trail()}<button type="button" class="b" onclick={() => (open = true)}>Change it</button>{/snippet}</Row>{/if}
  </Section>
  <Looks />
  <MyData guest />
  <section class="dsec wide you"><Fence>
    <span class="face" data-i={initials(name)}></span>
    <div><b>{name}</b><span>{me.outside?.company ? `Guest of ${me.outside.company}` : "Guest"}</span></div>
    <button type="button" class="b" onclick={onsignout}><Icon name="out" size={14} />Sign out</button>
  </Fence></section>
</div>

{#if open && mail}<Sheet title="Where mail reaches you" icon="mail" wide onclose={() => (open = false)}><MailAddress v={mail} admin={false} warned={false} channels={0} onchange={(v) => (mail = v)} /></Sheet>{/if}

<style>
  .you {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--s4);
  }
  .you > div {
    flex: 1 1 200px;
    display: grid;
    gap: 2px;
  }
  .you b {
    font-size: var(--t-title);
    font-weight: 600;
    letter-spacing: var(--tr-t);
  }
  .you div span {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .you .b {
    gap: 8px;
  }
  .face {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-weight: 600;
  }
</style>
