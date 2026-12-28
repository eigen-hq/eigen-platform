<script lang="ts">
  // Where one answers in one's own words: it grows with them, and Enter sends.
  import SendIcon from "phosphor-svelte/lib/PaperPlaneRightIcon";
  import { Button } from "$lib/components/ui/button";
  import Busy from "./Busy.svelte";
  let { label, placeholder, onsend }: { label: string; placeholder?: string; /** False when it did not go: what was typed stays. */ onsend: (text: string) => Promise<boolean> } = $props();
  let text = $state(""), busy = $state(false);
  async function send() {
    if (busy || !text.trim()) return;
    busy = true;
    if (await onsend(text.trim())) text = "";
    busy = false;
  }
</script>

<form class="flex w-full items-end gap-1 rounded-lg border bg-transparent py-0 pr-0 pl-2.5 focus-within:border-ring dark:bg-input/30" onsubmit={(e) => (e.preventDefault(), void send())}>
  <textarea
    bind:value={text}
    rows="1"
    aria-label={label}
    placeholder={placeholder ?? `${label}…`}
    readonly={busy}
    onkeydown={(e) => {
      if (e.key !== "Enter" || e.shiftKey || e.isComposing) return;
      e.preventDefault();
      void send();
    }}
    class="field-sizing-content max-h-40 min-h-8 min-w-0 flex-1 resize-none bg-transparent py-1.5 text-base leading-5 outline-none placeholder:text-muted-foreground md:text-sm pointer-coarse:min-h-9"
  ></textarea>
  <Button type="submit" variant="ghost" size="icon" disabled={busy || !text.trim()} aria-label="Send" title="Send" class="pointer-coarse:size-9">{#if busy}<Busy />{:else}<SendIcon />{/if}</Button>
</form>
