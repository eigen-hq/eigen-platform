<script lang="ts">
  // What the link of a new cell opens (E-681), before anyone can sign in: who
  // is here first. The cell makes their account and hands its one-time
  // password to the sign-in, which asks for one of their own; from there they
  // are in the setup. The link works until then, so a closed tab costs nothing.
  import { onMount, tick } from "svelte";
  import { moves } from "../../ds/alive";
  import Icon from "@cell/ui/Icon.svelte";
  import { say, turned } from "@cell/ui/keyboard";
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
    void tick().then(() => turned());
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
      void tick().then(() => turned());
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
      say(`Come in, ${first}.`);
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

<svelte:head><title>{kind === "over" ? "A link that is over · " : kind === "who" ? (back ? "Welcome back · " : "Who are you? · ") : ""}{cell}</title></svelte:head>
<Frame>
  {#snippet picture()}<LivingCell bind:this={pic} apps={[]} people={name.trim() && kind === "who" ? [{ id: "you", name: name.trim(), in: inside }] : []} mood={kind === "over" ? "worry" : inside ? "happy" : name ? "listen" : "hello"} label={inside ? `Your cell, with ${first} in it.` : "Your cell, still empty."} />{/snippet}
  {#if kind === "wait"}
    {#if failed}<Failure error={failed} doing="opening the link" onretry={look} />{:else}<h1 class="agentv" aria-busy="true">Waking up your cell</h1>{/if}
  {:else if kind === "over"}
    <section class="scene">
      <p class="over">Nothing is broken.</p>
      <h1>This link does not work any more.</h1>
      <p class="why">{why} If you have an account, sign in with it.</p>
      <div class="act"><button class="b p big" onclick={() => location.assign("/")}>Sign in<Icon name="arrow" size={14} /></button></div>
      <p class="note">No account yet? Run the installation again on the server. As long as nobody has come in, it shows a new link.</p>
    </section>
  {:else}
    <section class="scene">
      <p class="over">{back ? "You were here before." : `${cell} is up, and it is yours.`}</p>
      <h1>{back ? `Welcome back, ${first}.` : "Who are you?"}</h1>
      <p class="why">{back ? "Your account is here. You go on where you left it." : "I make you an account of your own. It runs this cell, and opens every app in it."}</p>
      <form class="dsec frm" onsubmit={come}>
        <div class="two">
          <label>Your name<!-- svelte-ignore a11y_autofocus --><input bind:value={name} required maxlength="100" autocomplete="name" autofocus={!back} disabled={inside} /></label>
          <label>Your mail address<input type="email" bind:value={email} required maxlength="200" autocomplete="email" spellcheck="false" disabled={inside} /></label>
        </div>
        <div class="act"><button class="b p big" disabled={busy}>{#if inside}Come in, {first}{:else if busy}Making your account …{:else}{back ? "Continue" : "Create my account"}<Icon name="arrow" size={14} />{/if}</button></div>
      </form>
      <p class="note">Next you link an authenticator app on your phone and choose a password. That takes a minute.</p>
      {#if failed}<Failure error={failed} doing="creating the first account" />{/if}
    </section>
  {/if}
</Frame>
