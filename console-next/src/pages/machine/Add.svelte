<script lang="ts">
  // One more machine: one line to run on it, and the key that line asks for. It
  // shows up in the list by itself.
  import AddIcon from "phosphor-svelte/lib/PlusIcon";
  import { Button } from "$lib/components/ui/button";
  import * as Popover from "$lib/components/ui/popover";
  import type { components } from "$lib/api/schema";
  import { read } from "$lib/api/read.svelte";
  import { make, send } from "$lib/api/write";
  import { stamp } from "$lib/words";
  import Busy from "../../parts/Busy.svelte";
  import Go from "../../parts/Go.svelte";
  import Tool from "../../parts/Tool.svelte";
  import { go } from "../../shell/router.svelte";

  const nodes = read("/v0/nodes");
  let open = $state(false);
  let join = $state.raw<components["schemas"]["Join"]>();
  /** The machines there were before. */
  let before = $state.raw<string[]>([]);
  const came = $derived(join && nodes.value?.find((n) => !before.includes(n.name)));
  const begin = () =>
    make(async () => {
      before = (nodes.value ?? []).map((n) => n.name);
      join = await send("post", "/v0/nodes/joins");
    });
  // It is looked for as long as one waits for it here.
  $effect(() => {
    if (!open || !join || came) return;
    const again = setInterval(nodes.again, 4000);
    return () => clearInterval(again);
  });
  const show = () => {
    const name = came!.name;
    open = false;
    join = undefined;
    go(`/machines?open=${encodeURIComponent(name)}`);
  };
</script>

{#snippet line(label: string, text: string)}
  <div class="flex items-center gap-1 rounded-lg bg-muted pl-2.5"><code class="min-w-0 flex-1 truncate font-mono text-xs" title={text}>{text}</code><Tool {label} copies={text} /></div>
{/snippet}

<Popover.Root bind:open>
  <Popover.Trigger>
    {#snippet child({ props })}<Button {...props} variant="ghost" size="icon" aria-label="One more machine" title="One more machine" class="pointer-coarse:size-9"><AddIcon /></Button>{/snippet}
  </Popover.Trigger>
  <Popover.Content align="start" collisionPadding={8} aria-label="One more machine" class="w-96 max-w-[calc(100vw-1rem)]">
    {#if came}
      <h2 class="font-medium">{came.name} is here</h2>
      <p class="text-muted-foreground">Apps can run on it from now on.</p>
      <Button class="self-end pointer-coarse:h-9" onclick={show}>Show it</Button>
    {:else if join}
      <h2 class="font-medium">Run this on the new machine</h2>
      <p class="text-muted-foreground">Open its command window as its administrator (root). Most providers have a button for it, often called Console. Paste the first line, then the key when it asks. The key stays invisible there.</p>
      {@render line("Copy the line", join.command)}
      {@render line("Copy the key", join.key)}
      <p class="flex items-center gap-2 text-muted-foreground"><Busy />It shows up here by itself. The key works once, until {stamp(join.expiresAt)}.</p>
    {:else}
      <h2 class="font-medium">One more machine</h2>
      <p class="text-muted-foreground">Rented or your own, with Ubuntu LTS on it, and able to reach the others. More machines give your apps more room, and somewhere to go when one fails.</p>
      <div class="flex justify-end"><Go does={begin}>I have one</Go></div>
    {/if}
  </Popover.Content>
</Popover.Root>
