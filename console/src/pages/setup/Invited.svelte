<script lang="ts">
  // What the link in an invitation's mail opens (E-1132), before the person
  // can sign in: who invited them, and the way to a password of their own. The
  // link works until they chose one, so a closed tab costs nothing; a newer
  // invitation ends it.
  import { onMount, tick } from "svelte";
  import { moves } from "../../ds/alive";
  import Icon from "@cell/ui/Icon.svelte";
  import { say, turned } from "@cell/ui/keyboard";
  import LivingCell from "../../ds/viz/LivingCell.svelte";
  import { signIn } from "../../lib/api/auth";
  import { ApiError, linked, must } from "../../lib/api/client";
  import type { components } from "../../lib/api/schema";
  import Failure from "../../lib/ui/Failure.svelte";
  import Frame from "./Frame.svelte";

  let { cell, token }: { cell: string; /** From the link, after its #. */ token: string } = $props();
  // svelte-ignore state_referenced_locally
  const api = linked(token);

  let who = $state<components["schemas"]["Invitation"] | null>(null);
  let over = $state<{ why: string; next: string } | null>(null);
  let busy = $state(false);
  let inside = $state(false);
  let failed = $state<unknown>(null);
  let pic = $state<LivingCell>();
  const first = $derived((who?.name || who?.username || "").trim().split(/\s+/)[0]!);
  const place = $derived(who?.company || cell);

  function wrong(e: unknown) {
    if (e instanceof ApiError && e.problem.code === "link-over") {
      over = { why: e.problem.detail ?? "", next: e.problem.next?.[0]?.text ?? "" };
      void tick().then(() => turned());
    } else failed = e;
  }
  async function look() {
    failed = null;
    try {
      who = must(await api.GET("/v0/invitation"));
      void tick().then(() => turned());
    } catch (e) {
      wrong(e);
    }
  }
  onMount(() => void look());

  async function come() {
    if (busy) return;
    busy = true;
    failed = null;
    try {
      const made = must(await api.POST("/v0/invitation"));
      inside = true;
      say(`Come in, ${first}.`);
      pic?.beat(3);
      // They see themselves come in before the page changes.
      if (moves()) await new Promise((r) => setTimeout(r, 900));
      await signIn(made, "/");
    } catch (e) {
      inside = busy = false;
      wrong(e);
    }
  }
</script>

<svelte:head><title>{over ? "A link that is over · " : who ? `Hello, ${first} · ` : ""}{cell}</title></svelte:head>
<Frame>
  {#snippet picture()}<LivingCell bind:this={pic} apps={[]} people={who && !over ? [{ id: "you", name: who.name || who.username, in: inside }] : []} mood={over ? "worry" : inside ? "happy" : "hello"} label={who && !over ? `${first} on the way to ${place}.` : `Invitation from ${place}.`} />{/snippet}
  {#if over}
    <section class="scene">
      <p class="over">Nothing is broken.</p>
      <h1>This link does not work any more.</h1>
      <p class="why">{over.why} {over.next}</p>
      <div class="act"><button class="b p big" onclick={() => location.assign("/")}>Sign in<Icon name="arrow" size={14} /></button></div>
    </section>
  {:else if who}
    <section class="scene">
      <p class="over">{who.again ? place : who.by ? `${who.by} invited you to ${place}.` : `You have an account at ${place}.`}</p>
      <h1>Hello, {first}.</h1>
      <p class="why">{who.again ? "Choose a new password here. Then you are back in." : "Choose a password, and you are in. One account opens all your apps here."}</p>
      <div class="act"><button class="b p big" disabled={busy} onclick={come}>{#if inside}Come in, {first}{:else}Choose a password<Icon name="arrow" size={14} />{/if}</button></div>
      <p class="note">Your username is <b>{who.username}</b>. {#if !who.again}You may also be asked to connect your phone. Have an authenticator app ready on it, such as Microsoft or Google Authenticator.{/if}</p>
      {#if failed}<Failure error={failed} doing="opening the invitation" />{/if}
    </section>
  {:else if failed}<Failure error={failed} doing="opening the link" onretry={look} />{:else}<h1 class="agentv" aria-busy="true">One moment</h1>{/if}
</Frame>
