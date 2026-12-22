<script lang="ts">
  // What the link of a new cell opens (E-681), before anyone can sign in: who
  // is here first. The cell makes their account and hands its one-time
  // password to the sign-in, which asks for one of their own; from there they
  // are in the setup. The link works until then, so a closed tab costs nothing.
  import { onMount } from "svelte";
  import { moves } from "../../ds/alive";
  import Icon from "../../ds/Icon.svelte";
  import LivingCell from "../../ds/viz/LivingCell.svelte";
  import { signIn } from "../../lib/api/auth";
  import { ApiError, linked, must } from "../../lib/api/client";
  import Failure from "../../lib/ui/Failure.svelte";
  import Frame from "./Frame.svelte";

  let { cell, token }: { cell: string; /** From the link, after its #. */ token: string } = $props();
  // svelte-ignore state_referenced_locally
  const api = linked(token);

  let kind = $state<"wait" | "who" | "over">("wait");
  let name = $state("");
  let email = $state("");
  /** Their account is there already, but they were never in. */
  let back = $state(false);
  let busy = $state(false);
  let inside = $state(false);
  let why = $state("");
  let failed = $state<unknown>(null);
  let pic = $state<LivingCell>();
  const first = $derived(name.trim().split(/\s+/)[0]);

  const over = (e: unknown) => {
    if (!(e instanceof ApiError && e.problem.code === "link-over")) return false;
    why = e.problem.detail ?? "";
    kind = "over";
    return true;
  };
  async function look() {
    failed = null;
    try {
      const a = must(await api.GET("/v0/first-account"));
      name = a.name ?? "";
      email = a.email ?? "";
      back = !!a.email;
      kind = "who";
    } catch (e) {
      if (!over(e)) failed = e;
    }
  }
  onMount(() => void look());

  async function come(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    busy = true;
    failed = null;
    try {
      const made = must(await api.POST("/v0/first-account", { body: { name, email } }));
      inside = true;
      pic?.beat(3);
      // They see themselves come in before the page changes.
      if (moves()) await new Promise((r) => setTimeout(r, 900));
      await signIn(made);
    } catch (e) {
      inside = busy = false;
      if (!over(e)) failed = e;
    }
  }
</script>

<Frame>
  {#snippet picture()}<LivingCell bind:this={pic} apps={[]} people={name.trim() && kind === "who" ? [{ id: "you", name: name.trim(), in: inside }] : []} mood={kind === "over" ? "worry" : inside ? "happy" : name ? "listen" : "hello"} label={inside ? `Your cell, with ${first} in it.` : "Your cell, still empty."} />{/snippet}
  {#if kind === "wait"}
    {#if failed}<Failure error={failed} doing="opening the link" onretry={look} />{:else}<h1 class="agentv" aria-busy="true">Waking up your cell</h1>{/if}
  {:else if kind === "over"}
    <section class="scene" role="alert">
      <h1>This link does not work any more.</h1>
      <p class="why">{why} If you have an account, sign in with it.</p>
      <div class="act"><button class="b p big" onclick={() => location.assign("/")}>Sign in<Icon name="go" size={14} /></button></div>
      <p class="note">No account yet? Run the installation again on the server. As long as nobody has come in, it shows a new link.</p>
    </section>
  {:else}
    <section class="scene">
      <p class="over">{back ? "You were here before." : `${cell} is up, and it is yours.`}</p>
      <h1>{back ? `Welcome back, ${first}.` : "Who are you?"}</h1>
      <p class="why">{back ? "Your account is here. You go on where you left it." : "I make you an account of your own. It runs this cell, and opens every app in it."}</p>
      <form onsubmit={come}>
        <label>Your name<!-- svelte-ignore a11y_autofocus --><input bind:value={name} required maxlength="100" autocomplete="name" autofocus={!back} disabled={inside} /></label>
        <label>Your mail address<input type="email" bind:value={email} required maxlength="200" autocomplete="email" spellcheck="false" disabled={inside} /></label>
        <div class="act"><button class="b p big" disabled={busy}>{inside ? `Come in, ${first}` : busy ? "Making your account …" : back ? "Go on" : "Make my account"}<Icon name="go" size={14} /></button></div>
      </form>
      <p class="note">Next you link an authenticator app on your phone and choose a password. That takes a minute.</p>
      {#if failed}<Failure error={failed} doing="making the first account" />{/if}
    </section>
  {/if}
</Frame>

<style>
  form {
    display: grid;
    gap: var(--s4);
    margin-top: var(--s5);
    max-width: 440px;
  }
  form .act {
    margin-top: var(--s2);
  }
  label {
    display: grid;
    gap: 6px;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  input {
    width: 100%;
    min-width: 0;
    height: 48px;
    padding: 0 16px;
    border: 0;
    border-radius: var(--r-md);
    background: var(--surface);
    box-shadow: inset 0 0 0 1px var(--line);
    color: var(--ink);
    font: inherit;
    font-size: var(--t-lead);
    font-weight: 500;
    transition: box-shadow var(--d2) var(--ease);
  }
  input:focus {
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--g2) 70%, var(--hl)), 0 18px 60px -30px var(--g2);
  }
</style>
