<script lang="ts">
  // The page around it all: it lets in who is signed in, says why somebody is not,
  // and stands alone where the console cannot.
  import type { Component } from "svelte";
  import { Button } from "$lib/components/ui/button";
  import { arrive, confirmed, handsOver, signIn } from "$lib/api/auth";
  import type { Away } from "$lib/api/starts";
  import Busy from "../parts/Busy.svelte";
  import Raw from "../parts/Raw.svelte";
  import Mark from "./Mark.svelte";
  import Messages from "./Messages.svelte";
  import { leave, refuse, session } from "./session.svelte";
  import { over, tell, type Told } from "./told.svelte";

  let App = $state.raw<Component>();
  /** The small window of somebody who signed in once more, and whether a page still waited for it. */
  let handed = $state<{ waited: boolean }>();

  async function open() {
    const here = arrive();
    // Its code comes along meanwhile. The address is the person's own by now, and that is the one it reads.
    const code = import("../App.svelte");
    code.catch(() => {});
    await here;
    App = (await code).default;
    if (confirmed()) tell({ title: "You are signed in again", text: "What you wanted to do is not done yet. Do it once more." });
  }
  if (!handsOver((waited) => (handed = { waited }))) open().catch(refuse);

  const NEWS: Record<Away, Told> = {
    signin: { title: "The sign-in is restarting", text: "That takes a minute or two. You stay signed in, and it goes on by itself." },
    mail: { title: "Your mail server is starting", text: "The first time takes up to two minutes. Keep this page open, it goes on by itself." },
  };
  const starts = $derived(session.starts);
  $effect(() => {
    if (!App || !starts) return;
    const news = NEWS[starts];
    tell(news);
    return () => over(news.title);
  });

  const out = $derived(session.out);
  const away = $derived(!!out && !out.still && out.why.code === "unavailable");
  $effect(() => {
    if (!away) return;
    const again = setInterval(() => fetch("/v0/login").then((r) => r.ok && location.reload(), () => {}), 10_000);
    return () => clearInterval(again);
  });
  let busy = $state(false);
  async function go(does: () => Promise<unknown>) {
    busy = true;
    await does();
    busy = false;
  }
  const title = $derived(out ? out.why.error : handed && "You are signed in");
</script>

<svelte:head>{#if title}<title>{title} | Console</title>{/if}</svelte:head>

{#if title}
  <main class="flex min-h-svh flex-col items-center justify-center gap-6 p-4 text-center text-sm" role={out ? "alert" : "status"}>
    <span class="size-10"><Mark /></span>
    <div class="flex max-w-md flex-col gap-2 text-balance">
      <h1 class="text-2xl font-semibold tracking-tight">{title}</h1>
      {#if out}
        <p class="text-muted-foreground">{[out.why.detail, out.why.next?.[0]?.text].filter(Boolean).join(" ")}</p>
        {#if away}<p class="text-muted-foreground">This page also tries by itself, every ten seconds.</p>{/if}
      {:else if handed?.waited}
        <p class="text-muted-foreground">Close this window. What you started goes on in the other one.</p>
      {:else}
        <p class="text-muted-foreground">The page you came from is not open any more, and nothing has changed there.</p>
      {/if}
    </div>
    {#if out?.still}
      <Button disabled={busy} onclick={() => go(leave)}>{#if busy}<Busy />{/if}Sign out</Button>
    {:else if away}
      <Button onclick={() => location.reload()}>Try again</Button>
    {:else if out}
      <Button disabled={busy} onclick={() => go(() => signIn().catch(refuse))}>{#if busy}<Busy />{/if}Sign in again</Button>
    {:else if !handed?.waited}
      <Button href="/">Open the console</Button>
    {/if}
    {#if out?.why.raw}<Raw text={out.why.raw} />{/if}
  </main>
{:else if App}
  <App />
{:else}
  <!-- Mostly over before anybody sees it. -->
  <main class="flex min-h-svh animate-in flex-col items-center justify-center gap-6 fill-mode-backwards p-4 text-center text-sm delay-500 fade-in-0" role="status" aria-label={starts ? undefined : "Signing you in"} aria-busy="true">
    <Busy />
    {#if starts}
      <div class="flex max-w-md flex-col gap-2 text-balance">
        <h1 class="text-2xl font-semibold tracking-tight">The sign-in is restarting</h1>
        <p class="text-muted-foreground">That takes a minute or two. Then the console opens by itself.</p>
      </div>
    {/if}
  </main>
{/if}
<Messages />
