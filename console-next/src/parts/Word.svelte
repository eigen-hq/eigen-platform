<script lang="ts">
  // A value of a row that one types: no button and no box till one types in it. It
  // is kept as the field is left or with Enter, Escape brings the kept one back.
  import PenIcon from "phosphor-svelte/lib/PencilSimpleIcon";
  import { Input } from "$lib/components/ui/input";
  import Busy from "./Busy.svelte";
  let { label, value, placeholder, most = 60, onkeep }: { label: string; value: string; placeholder?: string; most?: number; /** False when it was refused: what was typed stays. */ onkeep: (value: string) => Promise<boolean> } = $props();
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
</script>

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
      else if (e.key === "Escape" && draft !== undefined) {
        e.preventDefault();
        e.stopPropagation();
        draft = undefined;
      }
    }}
    class="field-sizing-content h-full max-w-full min-w-40 border-transparent bg-transparent pr-8 pointer-coarse:h-9 not-focus:hover:bg-muted dark:bg-transparent dark:not-focus:hover:bg-muted/50"
  />
  <span class="pointer-events-none absolute right-2.5">{#if busy}<Busy />{:else}<PenIcon class="size-4 text-muted-foreground" />{/if}</span>
</span>
