<script lang="ts">
  // What was made a moment ago and is shown only now (shell/once.svelte.ts).
  import KeyIcon from "phosphor-svelte/lib/KeyIcon";
  import { upper } from "$lib/words";
  import { had, onceOf } from "../shell/once.svelte";
  import Copied from "./Copied.svelte";
  import Go from "./Go.svelte";
  let { about }: { about: string } = $props();
  const it = $derived(onceOf(about));
</script>

{#if it}
  <section aria-label={it.title} class="flex gap-3 px-1">
    <span class="flex h-8 w-6 shrink-0 items-center justify-center"><KeyIcon class="size-5" /></span>
    <div class="flex min-w-0 flex-1 flex-col gap-2 py-1.5">
      <div>
        <p class="font-medium">{it.title}</p>
        {#if it.text}<p class="text-muted-foreground">{it.text}</p>{/if}
      </div>
      {#each it.lines as l (l.label)}
        <div class="flex flex-col gap-1"><span class="text-xs text-muted-foreground">{upper(l.label)}</span><Copied label="Copy the {l.label}" text={l.text} /></div>
      {/each}
      <div><Go variant="secondary" does={() => had(about)}>I have it</Go></div>
    </div>
  </section>
{/if}
