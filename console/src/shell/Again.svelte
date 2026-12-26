<script lang="ts">
  // Asks somebody who has been signed in for a while to do it once more, before
  // what does lasting harm (E-1142). They do it at the sign-in, in a small
  // window, never in a field of ours: a password goes nowhere else. The page
  // behind stays as it is, and what they pressed goes on by itself.
  import Mascot from "@cell/ui/Mascot.svelte";
  import { dialog } from "@cell/ui/keyboard";
  import { once, signInAgain, type Once } from "../lib/api/auth";
  import type { Problem } from "../lib/api/client";

  let { why, within, answer }: { why: Problem; within: number; answer: (yes: boolean) => void } = $props();
  // Opened from the home screen of a phone there is no second window: the page itself goes there and comes back.
  const alone = matchMedia("(display-mode: standalone)").matches;
  let ready = $state.raw<Once>();
  let small = $state.raw<Window | null>(null);
  let failed = $state(false);

  // Ready before the click: a browser opens a window only right at one.
  $effect(() => {
    let over = false;
    const prepare = () =>
      void once(within).then(
        (o) => {
          if (over) return o.stop();
          ready = o;
          // As somebody else they are in another console, which opens anew.
          o.done.then((same) => (same ? answer(true) : location.replace("/")), () => over || ((failed = true), (small = null), prepare()));
        },
        () => (failed = true),
      );
    if (!alone) prepare();
    return () => ((over = true), ready?.stop());
  });
  // They closed it without signing in: back to the question. It also closes
  // by itself after they did, a moment before the new sign-in is here.
  $effect(() => {
    if (!small) return;
    let gone = 0;
    const t = setInterval(() => small?.closed && ++gone > 3 && (small = null), 400);
    return () => clearInterval(t);
  });

  function go() {
    failed = false;
    small = ready?.open() ?? null;
    if (!small) void signInAgain(within);
  }
  const leave = () => (small?.close(), answer(false));
</script>

<svelte:window onkeydowncapture={(e) => e.key === "Escape" && (e.stopPropagation(), leave())} />

<div class="back"></div>
<div class="again" role="dialog" aria-label={why.error} tabindex="-1" use:dialog>
  <Mascot mood={small ? "think" : failed ? "sorry" : "neutral"} size={56} />
  <h2>{why.error}</h2>
  {#if small}
    <p role="status">Sign in in the small window. Then it closes, and what you started goes on by itself.</p>
  {:else}
    <p>{why.detail}</p>
    {#if failed}<p class="no" role="alert">That did not work, and nothing has changed. Try it once more.</p>{/if}
  {/if}
  <div class="acts">
    <button type="button" class="b p" disabled={!alone && !ready} onclick={go}>{small ? "Show the window" : "Sign in once more"}</button>
    <button type="button" class="b" onclick={leave}>Not now</button>
  </div>
  {#if !small}<p class="how">{alone ? "Your sign-in opens and brings you back to this page. Then press it here once more." : "A small window opens for it. This page stays as it is."}</p>{/if}
</div>

<style>
  .back {
    position: fixed;
    inset: 0;
    z-index: 58;
    background: color-mix(in oklch, #000 34%, transparent);
    animation: fadein 0.25s var(--ease) both;
    touch-action: none;
  }
  .again {
    position: fixed;
    z-index: 59;
    top: 50%;
    left: 50%;
    translate: -50% -50%;
    width: min(420px, calc(100vw - 2 * var(--s4)));
    max-height: calc(100dvh - 2 * var(--s4));
    overflow: auto;
    display: grid;
    justify-items: center;
    gap: var(--s3);
    padding: var(--s6) var(--s5) var(--s5);
    border-radius: var(--r-screen);
    background: var(--surface);
    box-shadow: var(--shadow-lg);
    text-align: center;
    outline: 0;
    animation: rise 0.32s var(--ease) both;
  }
  h2 {
    margin: var(--s2) 0 0;
    font-size: var(--t-lead);
    font-weight: 600;
    text-wrap: balance;
  }
  p {
    margin: 0;
    color: var(--t2);
    line-height: var(--lh);
    text-wrap: pretty;
  }
  .acts {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: var(--s2);
    margin-top: var(--s2);
  }
  .how {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .no {
    color: var(--ink);
    font-weight: 500;
  }
</style>
