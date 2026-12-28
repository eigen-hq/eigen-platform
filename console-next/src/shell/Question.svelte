<script lang="ts">
  import { Button } from "$lib/components/ui/button";
  import * as Popover from "$lib/components/ui/popover";
  import { Refused, why } from "$lib/api/write";
  import Busy from "../parts/Busy.svelte";
  import { untrack } from "svelte";
  import { router } from "./router.svelte";
  import { answered, asked, type Asked } from "./asked.svelte";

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
  async function yes() {
    const it = asked.now;
    if (busy || !it) return;
    busy = true;
    failed = undefined;
    try {
      await it.does();
      if (asked.now === it) answered();
    } catch (e) {
      if (!(e instanceof Refused)) throw e;
      failed = e;
    } finally {
      busy = false;
    }
  }
</script>

<Popover.Root bind:open={() => !!asked.now, (open) => !open && answered()}>
  {#if last}
    <Popover.Content role="alertdialog" aria-label={last.title} customAnchor={last.at} align="end" collisionPadding={8} class="w-80 max-w-[calc(100vw-1rem)]">
      <div class="flex flex-col gap-0.5">
        <h2 class="font-medium">{last.title}</h2>
        {#if last.text}<p class="text-muted-foreground">{last.text}</p>{/if}
      </div>
      {#if failed}<p role="alert" class="text-destructive">{failed.failure.error}. {why(failed)}</p>{/if}
      <div class="flex justify-end gap-2">
        <Button variant="ghost" class="pointer-coarse:h-9" onclick={answered}>Cancel</Button>
        <Button variant={last.bad ? "destructive" : "default"} class="pointer-coarse:h-9" disabled={busy} onclick={yes}>{#if busy}<Busy />{/if}{last.yes}</Button>
      </div>
    </Popover.Content>
  {/if}
</Popover.Root>
