<script lang="ts">
  // What one can do with something, as an icon, its name said on hover: at a
  // panel's foot, or at the end of a row. It leads somewhere, copies something, or
  // does something.
  import type { Component } from "svelte";
  import DoneIcon from "phosphor-svelte/lib/CheckIcon";
  import CopyIcon from "phosphor-svelte/lib/CopyIcon";
  import { Button } from "$lib/components/ui/button";
  import { follow } from "../shell/router.svelte";
  import Busy from "./Busy.svelte";

  type Icon = Component<{ weight?: "fill" | "regular" }>;
  let { label, bad = false, ...is }: { label: string; /** It takes something away: at the foot it stands apart, at the right. */ bad?: boolean } & (
    | { icon: Icon; href: string }
    | { copies: string }
    | { icon: Icon; does: (at: HTMLElement) => unknown; /** It is so already. */ on?: boolean }
  ) = $props();
  let copied = $state(false), busy = $state(false);
  let over: ReturnType<typeof setTimeout>;
  async function copy(text: string) {
    await navigator.clipboard.writeText(text);
    copied = true;
    clearTimeout(over);
    over = setTimeout(() => (copied = false), 2000);
  }
  $effect(() => () => clearTimeout(over));
  const look = $derived(["pointer-coarse:size-9", bad && "ml-auto text-destructive hover:text-destructive"]);
</script>

{#if "href" in is}
  <Button variant="ghost" size="icon" class={look as never} href={is.href} target={is.href.startsWith("http") ? "_blank" : undefined} rel="noreferrer" onclick={is.href.startsWith("/") ? (follow as never) : undefined} aria-label={label} title={label}><is.icon /></Button>
{:else if "copies" in is}
  <Button variant="ghost" size="icon" class={look as never} onclick={() => copy(is.copies)} aria-label={label} title={copied ? "Copied" : label}>{#if copied}<DoneIcon />{:else}<CopyIcon />{/if}</Button>
  <span class="sr-only" role="status">{copied ? "Copied" : ""}</span>
{:else}
  <Button
    variant="ghost"
    size="icon"
    class={look as never}
    disabled={busy}
    aria-label={label}
    title={label}
    onclick={(async (e: MouseEvent & { currentTarget: HTMLElement }) => {
      busy = true;
      await is.does(e.currentTarget);
      busy = false;
    }) as never}>{#if busy}<Busy />{:else}<is.icon weight={is.on ? "fill" : "regular"} />{/if}</Button
  >
{/if}
