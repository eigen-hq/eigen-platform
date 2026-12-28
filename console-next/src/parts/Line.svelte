<script lang="ts">
  // A row of a part: a mark, its words, what else it says at the end. One that
  // leads somewhere is lit under the pointer.
  import type { Snippet } from "svelte";
  import { follow } from "../shell/router.svelte";
  import Stand, { type Standing } from "./Stand.svelte";
  let { mark, text, more, stands, href, tools }: { mark?: Snippet; text: string; more?: string; /** How it stands, where there is something to do. */ stands?: Standing; href?: string; /** What one does with it, at its very end. */ tools?: Snippet } = $props();
  const row = "flex min-h-8 gap-3 rounded-md px-1 pointer-coarse:min-h-9 pointer-coarse:items-center";
</script>

{#snippet inside()}
  {#if mark}<span class="flex h-8 w-6 shrink-0 items-center justify-center">{@render mark()}</span>{/if}
  <span class="min-w-0 flex-1 py-1.5">{text}{#if stands?.tone}<Stand {...stands} />{/if}</span>
  {#if more}<span class="shrink-0 py-1.5 text-xs leading-5 text-muted-foreground">{more}</span>{/if}
  {#if tools}<span class="-mr-1 flex shrink-0 items-start">{@render tools()}</span>{/if}
{/snippet}

{#if href}
  <a {href} onclick={follow} class="{row} keyed hover:bg-foreground/8">{@render inside()}</a>
{:else}
  <div class={row}>{@render inside()}</div>
{/if}
