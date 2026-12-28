<script lang="ts" generics="V extends string">
  // A value of a row that one can change: it is itself the button, and opens what
  // else it can be. Busy until what was picked is true.
  import MoreIcon from "phosphor-svelte/lib/CaretDownIcon";
  import { Button } from "$lib/components/ui/button";
  import * as Menu from "$lib/components/ui/dropdown-menu";
  import Busy from "./Busy.svelte";

  let { label, value, options, says, off = false, onpick }: {
    label: string;
    value: V;
    options: { value: V; label: string; /** What it means, where its name does not say. */ hint?: string }[];
    /** What stands there, where it is more than the picked one's name. */
    says?: string;
    /** It is not theirs to set. */
    off?: boolean;
    onpick: (value: V, at: HTMLElement) => Promise<unknown> | void;
  } = $props();
  let next = $state.raw<V>();
  let button = $state<HTMLElement | null>(null);
  const shown = $derived(next ?? value);
  async function pick(v: V) {
    if (v === value || next !== undefined) return;
    next = v;
    await onpick(v, button!);
    next = undefined;
  }
</script>

<Menu.Root>
  <Menu.Trigger bind:ref={button}>
    {#snippet child({ props })}
      <Button {...props} variant="ghost" disabled={off || next !== undefined} aria-label="{label}: {options.find((o) => o.value === shown)?.label ?? says}" class="-ml-[11px] h-auto min-h-8 max-w-full py-[5px] text-left font-normal whitespace-normal pointer-coarse:min-h-9">
        {(next === undefined && says) || options.find((o) => o.value === shown)?.label}
        {#if next !== undefined}<Busy />{:else}<MoreIcon data-icon="inline-end" class="text-muted-foreground" />{/if}
      </Button>
    {/snippet}
  </Menu.Trigger>
  <Menu.Content align="start" class="w-auto max-w-80">
    <Menu.RadioGroup bind:value={() => value as string, (v) => void pick(v as V)} aria-label={label}>
      {#each options as o (o.value)}
        <Menu.RadioItem value={o.value} closeOnSelect class="cursor-pointer pointer-coarse:min-h-9">
          <span>{o.label}{#if o.hint}<span class="block text-xs text-muted-foreground">{o.hint}</span>{/if}</span>
        </Menu.RadioItem>
      {/each}
    </Menu.RadioGroup>
  </Menu.Content>
</Menu.Root>
