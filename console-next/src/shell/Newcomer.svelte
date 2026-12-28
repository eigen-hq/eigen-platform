<script lang="ts">
  // What a link opens for somebody who has no password yet: an invitation's
  // (E-1132), or the one a new platform's installation ends with (E-681). It says
  // who they are here and hands them to the sign-in, where they choose a password.
  // The link works until they did, so a closed tab costs nothing.
  import { onMount } from "svelte";
  import { Button } from "$lib/components/ui/button";
  import { Input } from "$lib/components/ui/input";
  import { comeIn, LoginError, type Newcomer } from "$lib/api/auth";
  import { byLink } from "$lib/api/call";
  import type { Failure } from "$lib/api/read.svelte";
  import type { components } from "$lib/api/schema";
  import Busy from "../parts/Busy.svelte";
  import Raw from "../parts/Raw.svelte";
  import Alone from "./Alone.svelte";
  import { session } from "./session.svelte";

  type S = components["schemas"];
  let { first, link }: { /** They are the first one here. */ first: boolean; /** What stands behind the "#". */ link: string } = $props();
  const path = $derived(first ? "/v0/first-account" : "/v0/invitation");

  let invited = $state.raw<S["Invitation"]>();
  let account = $state<{ name: string; email: string; /** Made with this link before. */ back: boolean }>();
  let failed = $state.raw<Failure>();
  let busy = $state(false);
  const over = $derived(failed?.code === "link-over");
  const texts = (f: Failure) => [f.detail, f.next?.[0]?.text].filter(Boolean).join(" ");
  const called = (name: string) => name.trim().split(/\s+/)[0]!;

  async function trying(what: () => Promise<unknown>) {
    if (busy) return;
    busy = true;
    failed = undefined;
    try {
      await what();
    } catch (e) {
      console.error("The link did not lead on", e);
      failed = e instanceof LoginError ? e.failure : { error: "That did not work", detail: "Your link still works.", next: [{ text: "Try again in a minute." }], raw: String(e) };
    }
    busy = false;
  }
  const look = () =>
    trying(async () => {
      if (!first) return void (invited = await byLink<S["Invitation"]>("GET", path, link));
      const { name = "", email = "" } = await byLink<S["FirstAccount"]>("GET", path, link);
      account = { name, email, back: !!email };
    });
  onMount(look);
  const go = () => trying(async () => comeIn(await byLink<Newcomer>("POST", path, link, account && { name: account.name.trim(), email: account.email.trim() })));

  /** Where typing opens no keyboard over the page. */
  const begin = (el: HTMLElement) => {
    if (account?.name === "" && matchMedia("(pointer: fine)").matches) el.querySelector("input")?.focus();
  };
</script>

{#snippet trouble()}
  {#if failed}
    <div class="flex max-w-md flex-col items-center gap-1" role="alert">
      <p class="font-medium text-destructive">{failed.error}</p>
      <p class="text-balance text-muted-foreground">{texts(failed)}</p>
      <Raw text={failed.raw} />
    </div>
  {:else if session.starts}
    <p class="max-w-md text-balance text-muted-foreground" role="status">The sign-in is restarting. That takes a minute or two, then it goes on by itself.</p>
  {/if}
{/snippet}

{#if failed && over}
  <Alone role="alert" title={failed.error} texts={[texts(failed), first && "No account yet? Run the installation on the server once more. As long as nobody has come in, it shows a new link."]}>
    <Button href="/">Sign in</Button>
  </Alone>
{:else if invited}
  {@const name = called(invited.name || invited.username)}
  <Alone
    title="Hello, {name}"
    texts={[
      invited.again ? false : invited.by && invited.company ? `${invited.by} invited you to ${invited.company}.` : invited.by ? `${invited.by} invited you.` : invited.company ? `You have an account at ${invited.company}.` : "You have an account here.",
      invited.again ? "Choose a new password, and you are back in." : "Choose a password, and you are in. One account opens all your apps here.",
    ]}
  >
    <Button disabled={busy} onclick={go}>{#if busy}<Busy />{/if}Choose a password</Button>
    <div class="flex max-w-md flex-col gap-1 text-balance text-muted-foreground">
      <p>Your username is <span class="font-medium text-foreground">{invited.username}</span>.</p>
      {#if !invited.again}<p>You may also be asked to connect your phone. Have an authenticator app ready on it.</p>{/if}
    </div>
    {@render trouble()}
  </Alone>
{:else if account}
  <Alone title={account.back ? `Welcome back, ${called(account.name)}` : "Who are you?"} texts={[account.back ? "Your account is here. You go on where you left it." : "This platform is ready, and it is yours. You get an account of your own that looks after it and opens every app."]}>
    <form class="flex w-full max-w-80 flex-col items-center gap-4" onsubmit={(e) => (e.preventDefault(), void go())} {@attach begin}>
      <label class="flex w-full flex-col gap-1.5 text-left font-medium">Your name<Input bind:value={account.name} required maxlength={100} autocomplete="name" readonly={busy} class="font-normal pointer-coarse:h-9" /></label>
      <label class="flex w-full flex-col gap-1.5 text-left font-medium">Your mail address<Input type="email" bind:value={account.email} required maxlength={200} autocomplete="email" spellcheck={false} readonly={busy} class="font-normal pointer-coarse:h-9" /></label>
      <Button type="submit" class="mt-2" disabled={busy}>{#if busy}<Busy />{/if}{account.back ? "Continue" : "Create my account"}</Button>
    </form>
    <p class="max-w-md text-balance text-muted-foreground">Next you choose a password and connect an authenticator app on your phone. That takes a minute.</p>
    {@render trouble()}
  </Alone>
{:else if failed}
  <Alone role="alert" title={failed.error} texts={[texts(failed)]}>
    <Button disabled={busy} onclick={look}>Try again</Button>
    <Raw text={failed.raw} />
  </Alone>
{:else}
  <main class="flex min-h-svh animate-in flex-col items-center justify-center gap-6 fill-mode-backwards p-4 text-center text-sm delay-500 fade-in-0" role="status" aria-label="Opening your link" aria-busy="true"><Busy />{@render trouble()}</main>
{/if}
