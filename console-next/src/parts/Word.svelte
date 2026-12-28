<script lang="ts">
  // A value of a row that one types: no button and no box till one types in it. It
  // is kept as the field is left or with Enter, Escape brings the kept one back.
  import PenIcon from "phosphor-svelte/lib/PencilSimpleIcon";
  import { Input } from "$lib/components/ui/input";
  import Busy from "./Busy.svelte";
  let { label, value, placeholder, most = 60, long = false, onkeep }: { label: string; value: string; placeholder?: string; most?: number; /** It may take more than a line: Enter begins the next one. */ long?: boolean; /** False when it was refused: what was typed stays. */ onkeep: (value: string) => Promise<boolean> } = $props();
  let draft = $state<string>();
  let busy = $state(false);
  async function keep() {
    const next = draft?.trim();
    if (next === undefined || busy) return;
    if (next === value) return void (draft = undefined);
    busy = true;
    if (await onkeep(next)) draft = undefined;
    busy = false;
  }
  function escape(e: KeyboardEvent) {
    if (e.key !== "Escape" || draft === undefined) return;
    e.preventDefault();
    e.stopPropagation();
    draft = undefined;
  }
  const plain = "border-transparent bg-transparent pr-8 not-focus:hover:bg-muted dark:bg-transparent dark:not-focus:hover:bg-muted/50";
</script>

{#snippet mark()}{#if busy}<Busy />{:else}<PenIcon class="size-4 text-muted-foreground" />{/if}{/snippet}

{#if long}
<span class="relative -ml-[11px] flex max-w-full">
  <textarea
    aria-label={label}
    {placeholder}
    rows="1"
    maxlength={most}
    readonly={busy}
    bind:value={() => draft ?? value, (v) => (draft = v)}
    onblur={keep}
    onkeydown={escape}
    class="field-sizing-content max-h-80 min-h-8 max-w-full min-w-40 resize-none rounded-lg border px-2.5 py-1.5 text-base leading-5 outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 md:text-sm pointer-coarse:min-h-9 {plain}"
  ></textarea>
  <span class="pointer-events-none absolute top-2 right-2.5">{@render mark()}</span>
</span>
{:else}
<span class="group relative -ml-[11px] flex h-8 max-w-full items-center pointer-coarse:h-9">
  <Input
    aria-label={label}
    {placeholder}
    maxlength={most}
    readonly={busy}
    bind:value={() => draft ?? value, (v) => (draft = v)}
    onblur={keep}
    onkeydown={(e) => {
      if (e.key === "Enter") void keep();
      else escape(e);
    }}
    class="field-sizing-content h-full max-w-full min-w-40 pointer-coarse:h-9 {plain}"
  />
  <span class="pointer-events-none absolute right-2.5">{@render mark()}</span>
</span>
{/if}
