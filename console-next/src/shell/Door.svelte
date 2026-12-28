<script lang="ts">
  // The page around it all: it lets in who is signed in, says why somebody is not,
  // and stands alone where the console cannot.
  import type { Component } from "svelte";
  import { Button } from "$lib/components/ui/button";
  import { arrive, confirmed, handsOver, signIn } from "$lib/api/auth";
  import { call } from "$lib/api/call";
  import type { Away } from "$lib/api/starts";
  import Busy from "../parts/Busy.svelte";
  import Raw from "../parts/Raw.svelte";
  import Alone from "./Alone.svelte";
  import Messages from "./Messages.svelte";
  import Newcomer from "./Newcomer.svelte";
  import { leave, refuse, session } from "./session.svelte";
  import { over, tell, type Told } from "./told.svelte";

  let App = $state.raw<Component>();
  /** The small window of somebody who signed in once more, and whether a page still waited for it. */
  let handed = $state<{ waited: boolean }>();

  /** Who looks after nothing here, as most people who were invited, begins at their apps (E-981). Only on a cell: they have an address of their own there. */
  async function elsewhere() {
    if (location.pathname !== "/" || !location.hostname.startsWith("console.")) return false;
    const me = await call("/v0/whoami").then((r) => (r.ok ? (r.json() as Promise<{ role?: string }>) : undefined)).catch(() => undefined);
    if (me?.role !== "none") return false;
    location.replace(`https://${location.hostname.replace("console.", "start.")}/`);
    return true;
  }

  async function open() {
    const here = arrive();
    // Its code comes along meanwhile. The address is the person's own by now, and that is the one it reads.
    const code = import("../App.svelte");
    code.catch(() => {});
    await here;
    if (await elsewhere()) return;
    App = (await code).default;
    if (confirmed()) tell({ title: "You are signed in again", text: "What you wanted to do is not done yet. Do it once more." });
  }
  /** The link of an invitation or of a new platform: nobody can sign in with it yet, whoever is signed in here. */
  const linked = () => (["/invite", "/welcome"].includes(location.pathname) ? { first: location.pathname === "/welcome", link: location.hash.slice(1) } : undefined);
  const handing = handsOver((waited) => (handed = { waited }));
  const link = handing ? undefined : linked();
  if (!handing && !link) open().catch(refuse);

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
  const away = $derived(!!out && !out.leave && out.why.code === "unavailable");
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

{#if link}
  <Newcomer {...link} />
{:else if title}
  <Alone
    {title}
    role={out ? "alert" : "status"}
    texts={out
      ? [[out.why.detail, out.why.next?.[0]?.text].filter(Boolean).join(" "), away && "This page also tries by itself, every ten seconds."]
      : [handed?.waited ? "Close this window. What you started goes on in the other one." : "The page you came from is not open any more, and nothing has changed there."]}
  >
    {#if out?.leave}
      <Button disabled={busy} onclick={() => go(leave)}>{#if busy}<Busy />{/if}Sign out</Button>
    {:else if away}
      <Button onclick={() => location.reload()}>Try again</Button>
    {:else if out && linked()}
      <Button onclick={() => location.reload()}>Open the link again</Button>
    {:else if out}
      <Button disabled={busy} onclick={() => go(() => signIn().catch(refuse))}>{#if busy}<Busy />{/if}Sign in again</Button>
    {:else if !handed?.waited}
      <Button href="/">Open the console</Button>
    {/if}
    <Raw text={out?.why.raw} />
  </Alone>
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
