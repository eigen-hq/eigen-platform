<script lang="ts">
  // A section of an area page (E-552): what it is about, one bold
  // statement, a caption, and the rows under it.
  import type { Snippet } from "svelte";
  import type { IconName } from "@cell/ui/icons";
  import Icon from "@cell/ui/Icon.svelte";
  import Gloss from "./Gloss.svelte";
  import { holds } from "@cell/ui/holds";
  import Fence from "./Fence.svelte";

  let {
    icon,
    title,
    statement,
    caption = "",
    wide = false,
    need = false,
    link,
    hold = "",
    ready = true,
    children,
  }: {
    icon: IconName;
    title: string;
    statement: string;
    caption?: string;
    /** Takes the whole width of the grid. */
    wide?: boolean;
    /** Something here waits for the person (the red edge). */
    need?: boolean;
    /** The link at the right of the title, such as "Open ›". */
    link?: Snippet;
    /** Its place under this name until ready (holds.ts). */
    hold?: string;
    ready?: boolean;
    children?: Snippet;
  } = $props();
</script>

<section class="dsec" class:wide class:need {@attach hold ? holds(hold, ready) : undefined}>
  <div class="ch"><span class="ct"><Icon name={icon} /><h2>{title}</h2></span>{@render link?.()}</div>
  <div class="ds-b"><b>{statement}</b>{#if caption}<span><Gloss text={caption} /></span>{/if}</div>
  <Fence>{@render children?.()}</Fence>
</section>
