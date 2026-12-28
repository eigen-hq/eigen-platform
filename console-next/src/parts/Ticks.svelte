<script lang="ts" module>
  export type Tick = { value: string; label: string; hint?: string };
</script>

<script lang="ts">
  // Several of many, ticked and then set at once: as a value of a row, or behind an
  // icon that adds to a list.
  import type { Component } from "svelte";
  import MoreIcon from "phosphor-svelte/lib/CaretDownIcon";
  import FindIcon from "phosphor-svelte/lib/MagnifyingGlassIcon";
  import { Button } from "$lib/components/ui/button";
  import { Checkbox } from "$lib/components/ui/checkbox";
  import * as Popover from "$lib/components/ui/popover";
  import { holds } from "$lib/words";
  import Busy from "./Busy.svelte";

  let { label, says, icon: Icon, parts, picked = [], yes = "Save", least, onset }: {
    /** What it is about, and what the search is called by: "Groups". */
    label: string;
    /** What stands there now, in words. */
    says?: string;
    icon?: Component;
    parts: Tick[][];
    picked?: string[];
    yes?: string;
    /** Why there has to be one, where there has to be. */
    least?: string;
    onset: (to: string[]) => Promise<unknown> | void;
  } = $props();
  let open = $state(false), busy = $state(false), find = $state("");
  let to = $state.raw<string[]>([]);
  const all = $derived(parts.reduce((n, p) => n + p.length, 0));
  const shown = $derived(parts.map((p) => p.filter((t) => holds(find, t.label, t.hint))).filter((p) => p.length));
  const same = $derived(to.length === picked.length && to.every((v) => picked.includes(v)));
  const flip = (v: string) => (to = to.includes(v) ? to.filter((x) => x !== v) : [...to, v]);
  async function keep() {
    open = false;
    if (same) return;
    busy = true;
    await onset(to);
    busy = false;
  }
</script>

<Popover.Root bind:open={() => open, (v) => ((open = v), v && ([to, find] = [picked, ""]))}>
  <Popover.Trigger>
    {#snippet child({ props })}
      {#if Icon}
        <Button {...props} variant="ghost" size="icon" disabled={busy} aria-label={label} title={label} class="pointer-coarse:size-9">{#if busy}<Busy />{:else}<Icon />{/if}</Button>
      {:else}
        <Button {...props} variant="ghost" disabled={busy} aria-label="{label}: {says}" class="-ml-[11px] h-auto min-h-8 max-w-full py-[5px] text-left font-normal whitespace-normal pointer-coarse:min-h-9">
          {says}{#if busy}<Busy />{:else}<MoreIcon data-icon="inline-end" class="text-muted-foreground" />{/if}
        </Button>
      {/if}
    {/snippet}
  </Popover.Trigger>
  <Popover.Content align={Icon ? "end" : "start"} collisionPadding={8} aria-label={label} class="gap-1 p-1">
    {#if all > 7}
      <label class="flex h-8 items-center gap-2 px-1.5 pointer-coarse:h-9"><FindIcon class="size-4 shrink-0 text-muted-foreground" /><input bind:value={find} aria-label="Search" placeholder="Search…" class="min-w-0 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground md:text-sm" /></label>
    {/if}
    <div class="max-h-64 overflow-y-auto">
      {#each shown as part, i (i)}
        {#if i}<div class="mx-1 my-1 h-px bg-border"></div>{/if}
        {#each part as t (t.value)}
          <label class="flex min-h-8 cursor-pointer items-center gap-2 rounded-md px-1.5 py-1 hover:bg-accent pointer-coarse:min-h-9">
            <Checkbox checked={to.includes(t.value)} onCheckedChange={() => flip(t.value)} />
            <span class="min-w-0 flex-1"><span class="block truncate">{t.label}</span>{#if t.hint}<span class="block text-xs text-muted-foreground">{t.hint}</span>{/if}</span>
          </label>
        {/each}
      {:else}
        <p class="px-1.5 py-1.5 text-muted-foreground">{find ? "Nothing by that name" : "There is nothing to pick yet"}</p>
      {/each}
    </div>
    <div class="flex items-center gap-2 p-1.5">
      {#if least && !to.length}<span class="flex-1 text-xs text-muted-foreground">{least}</span>{/if}
      <Button variant="ghost" class="ml-auto pointer-coarse:h-9" onclick={() => (open = false)}>Cancel</Button>
      <Button class="pointer-coarse:h-9" disabled={same || (!!least && !to.length)} onclick={keep}>{yes}</Button>
    </div>
  </Popover.Content>
</Popover.Root>
