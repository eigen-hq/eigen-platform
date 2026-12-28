<script lang="ts">
  // What one can do with what is open, at the panel's foot: an icon, its name said
  // on hover. It leads somewhere, or copies something.
  import type { Component } from "svelte";
  import DoneIcon from "phosphor-svelte/lib/CheckIcon";
  import CopyIcon from "phosphor-svelte/lib/CopyIcon";
  import { Button } from "$lib/components/ui/button";
  import { follow } from "../shell/router.svelte";

  let { label, ...does }: { label: string } & ({ icon: Component; href: string } | { copies: string }) = $props();
  let copied = $state(false);
  let over: ReturnType<typeof setTimeout>;
  async function copy(text: string) {
    await navigator.clipboard.writeText(text);
    copied = true;
    clearTimeout(over);
    over = setTimeout(() => (copied = false), 2000);
  }
  $effect(() => () => clearTimeout(over));
</script>

{#if "href" in does}
  <Button variant="ghost" size="icon" class="pointer-coarse:size-9" href={does.href} onclick={does.href.startsWith("/") ? (follow as never) : undefined} aria-label={label} title={label}><does.icon /></Button>
{:else}
  <Button variant="ghost" size="icon" class="pointer-coarse:size-9" onclick={() => copy(does.copies)} aria-label={label} title={copied ? "Copied" : label}>{#if copied}<DoneIcon />{:else}<CopyIcon />{/if}</Button>
  <span class="sr-only" role="status">{copied ? "Copied" : ""}</span>
{/if}
