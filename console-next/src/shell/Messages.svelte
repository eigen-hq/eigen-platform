<script lang="ts">
  import BadIcon from "phosphor-svelte/lib/XCircleIcon";
  import NewsIcon from "phosphor-svelte/lib/InfoIcon";
  import CloseIcon from "phosphor-svelte/lib/XIcon";
  import { Button } from "$lib/components/ui/button";
  import { read, told } from "./told.svelte";
</script>

<!-- There from the start: only then is what comes into it said aloud. -->
<div role="status" class="pointer-events-none fixed right-4 bottom-4 z-60 flex w-88 max-w-[calc(100vw-2rem)] flex-col gap-2">
  {#each told.all as t (t)}
    <div class="pointer-events-auto flex animate-in gap-3 rounded-lg bg-popover py-1 pr-1 pl-3 text-sm text-popover-foreground shadow-md ring-1 ring-foreground/10 fade-in-0 slide-in-from-bottom-2">
      <span class="flex h-8 shrink-0 items-center">{#if t.bad}<BadIcon class="size-4 text-destructive" />{:else}<NewsIcon class="size-4" />{/if}</span>
      <div class="min-w-0 flex-1 py-1.5 wrap-anywhere">
        <p class="font-medium">{t.title}</p>
        {#if t.text}<p class="text-muted-foreground">{t.text}</p>{/if}
      </div>
      <Button variant="ghost" size="icon" onclick={() => read(t)} aria-label="Close" title="Close"><CloseIcon /></Button>
    </div>
  {/each}
</div>
