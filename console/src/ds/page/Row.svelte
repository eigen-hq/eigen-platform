<script lang="ts">
  // One row of a section (E-552): a lead (an icon, a face, an app's tile),
  // what it is, a note under it and what one can do with it on the right.
  import type { Snippet } from "svelte";
  import type { IconName } from "@cell/ui/icons";
  import Icon from "@cell/ui/Icon.svelte";

  let {
    icon,
    lead,
    title,
    note = "",
    href,
    away = false,
    trail,
    off = false,
  }: {
    icon?: IconName;
    /** Instead of the icon: a face, a tile, a mascot. */
    lead?: Snippet;
    title: string;
    note?: string;
    /** The whole row leads there. */
    href?: string;
    /** It leads out of the console, into an app: that opens beside it. */
    away?: boolean;
    trail?: Snippet;
    /** Dimmed: paused, gone, not in use. */
    off?: boolean;
  } = $props();
</script>

{#snippet body()}
  {#if lead}{@render lead()}{:else if icon}<span class="mt neu"><Icon name={icon} /></span>{:else}<span></span>{/if}
  <span class="nm">{title}{#if note}<small>{note}</small>{/if}</span>
  {#if trail}<span class="tr">{@render trail()}</span>{/if}
{/snippet}

{#if href}
  <a class="prow sr" class:off {href} target={away ? "_blank" : undefined} rel={away ? "noreferrer" : undefined}>{@render body()}</a>
{:else}
  <!-- What stands on the right (Change, Remove, a switch) is about this row: whoever hears it hears the row's title with it. -->
  <div class="prow" class:off role={trail ? "group" : undefined} aria-label={trail ? title : undefined}>{@render body()}</div>
{/if}

<style>
  a.prow {
    color: inherit;
    text-decoration: none;
  }
</style>
