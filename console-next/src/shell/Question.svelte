<script lang="ts">
  import { Button } from "$lib/components/ui/button";
  import * as Popover from "$lib/components/ui/popover";
  import { isLeft } from "$lib/api/call";
  import { Refused, why } from "$lib/api/write";
  import Busy from "../parts/Busy.svelte";
  import { untrack } from "svelte";
  import { router } from "./router.svelte";
  import { answered, asked, type Asked } from "./asked.svelte";
  import { who } from "./who.svelte";

  // What it said stays while it goes.
  let last = $state.raw<(Asked & { at: HTMLElement }) | undefined>();
  let busy = $state(false);
  let failed = $state.raw<Refused>();
  $effect.pre(() => {
    if (asked.now) [last, failed] = [asked.now, undefined];
  });
  // What it is about left the page: nothing is asked any more.
  let from = "";
  $effect.pre(() => {
    const at = [router.path, router.open, router.view].join(" ");
    if (at !== from && untrack(() => asked.now)) answered();
    from = at;
  });
  /** To where there is room for it: from a button at the left it opens to the right. */
  const align = $derived(last && last.at.getBoundingClientRect().left + 400 < innerWidth ? "start" : "end");
  async function yes() {
    const it = asked.now;
    if (busy || !it || it.ready?.() === false) return;
    busy = true;
    failed = undefined;
    try {
      await it.does();
      if (asked.now === it) answered();
    } catch (e) {
      if (!(e instanceof Refused)) throw e;
      if (!isLeft(e.failure)) failed = e;
    } finally {
      busy = false;
    }
  }
</script>

<!-- It makes way while it is asked whether it is still them. -->
<Popover.Root bind:open={() => !!asked.now && !who.now, (open) => !open && answered()}>
  {#if last}
    <Popover.Content role="alertdialog" aria-label={last.title} customAnchor={last.at} {align} collisionPadding={8} class={last.fields ? "w-96 max-w-[calc(100vw-1rem)]" : "w-80 max-w-[calc(100vw-1rem)]"}>
      <form class="contents" onsubmit={(e) => (e.preventDefault(), void yes())}>
      <div class="flex flex-col gap-0.5">
        <h2 class="font-medium">{last.title}</h2>
        {#if last.text}<p class="text-muted-foreground">{last.text}</p>{/if}
      </div>
      {#if last.fields}<div class="flex flex-col gap-1">{@render last.fields()}</div>{/if}
      {#if failed}<p role="alert" class="text-destructive">{failed.failure.error}. {why(failed)}</p>{/if}
      <div class="flex justify-end gap-2">
        <Button variant="ghost" class="pointer-coarse:h-9" onclick={answered}>Cancel</Button>
        <Button type="submit" variant={last.bad ? "destructive" : "default"} class="pointer-coarse:h-9" disabled={busy || last.ready?.() === false}>{#if busy}<Busy />{/if}{last.yes}</Button>
      </div>
      </form>
    </Popover.Content>
  {/if}
</Popover.Root>
