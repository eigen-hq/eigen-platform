<script lang="ts">
  // Asks somebody who has been signed in for a while to do it once more, before
  // what does lasting harm (E-1142). They do it at the sign-in, in a small window,
  // never in a field of ours: a password goes nowhere else. The page behind stays
  // as it is, and what they pressed goes on by itself.
  import { Button } from "$lib/components/ui/button";
  import * as Popover from "$lib/components/ui/popover";
  import { once, signInAgain, type Once } from "$lib/api/auth";
  import { asked } from "./asked.svelte";
  import { who } from "./who.svelte";

  let ready = $state.raw<Once>();
  let small = $state.raw<Window | null>(null);
  let failed = $state(false);
  // What it said stays while it goes.
  let last = $state.raw(who.now);
  $effect.pre(() => {
    if (who.now) last = who.now;
  });

  // Ready before the click: a browser opens a window only right at one.
  $effect(() => {
    const it = who.now;
    if (!it) return;
    let over = false;
    [failed, small, ready] = [false, null, undefined];
    const prepare = () =>
      void once(it.within).then(
        (o) => {
          if (over) return o.stop();
          ready = o;
          // As somebody else they are in another console, which opens anew.
          o.done.then((same) => (same ? it.answer(true) : location.replace("/")), () => over || ((failed = true), (small = null), prepare()));
        },
        () => (failed = true),
      );
    prepare();
    return () => ((over = true), ready?.stop());
  });
  // They closed it without signing in: back to the question. It also closes by
  // itself after they did, a moment before the new sign-in is here.
  $effect(() => {
    if (!small) return;
    let gone = 0;
    const t = setInterval(() => small?.closed && ++gone > 3 && (small = null), 400);
    return () => clearInterval(t);
  });

  function go() {
    failed = false;
    small = ready?.open() ?? null;
    // No small window opens here, as on a phone's home screen: the page itself goes there and comes back.
    if (!small) signInAgain(last!.within).catch(() => (failed = true));
  }
  const leave = () => (small?.close(), who.now?.answer(false));

  // It opens where they pressed, as every question; in the middle where that is gone, such as a menu's row.
  let pressed: Element | undefined;
  const middle = { getBoundingClientRect: () => new DOMRect(innerWidth / 2, innerHeight / 3, 0, 0) };
  const at = $derived.by(() => {
    const it = who.now && (asked.now?.at ?? pressed);
    return it?.isConnected && it.getBoundingClientRect().width ? it : middle;
  });
  const press = (e: Event) => (pressed = (e.target as Element).closest?.("button, a, input, [role]") ?? undefined);
</script>

<svelte:window onpointerdowncapture={press} onkeydowncapture={press} />

<Popover.Root bind:open={() => !!who.now, (open) => !open && leave()}>
  {#if last}
    <Popover.Content role="alertdialog" aria-label={last.why.error} customAnchor={at} collisionPadding={8} interactOutsideBehavior={small ? "ignore" : "close"} class="w-80 max-w-[calc(100vw-1rem)]">
      <div class="flex flex-col gap-0.5">
        <h2 class="font-medium">{last.why.error}</h2>
        {#if small}
          <p class="text-muted-foreground" role="status">Sign in in the small window. Then it closes, and what you started goes on by itself.</p>
        {:else}
          <p class="text-muted-foreground">{last.why.detail}</p>
        {/if}
      </div>
      {#if failed}<p role="alert" class="text-destructive">That did not work, and nothing has changed. Try it once more.</p>{/if}
      <div class="flex justify-end gap-2">
        <Button variant="ghost" class="pointer-coarse:h-9" onclick={leave}>Not now</Button>
        <Button class="pointer-coarse:h-9" disabled={!ready} onclick={go}>{small ? "Show the window" : "Sign in once more"}</Button>
      </div>
    </Popover.Content>
  {/if}
</Popover.Root>
