<script lang="ts">
  // A section of an area page (E-552): what it is about, one bold
  // statement, a caption, and the rows under it.
  import { getContext, type Snippet } from "svelte";
  import type { IconName } from "@cell/ui/icons";
  import Icon from "@cell/ui/Icon.svelte";
  import Gloss from "./Gloss.svelte";
  import { holds } from "@cell/ui/holds";
  import Fence from "./Fence.svelte";
  import Sheet from "../Sheet.svelte";
  import { INSIDE, phone } from "../phone.svelte";
  import Tap from "./Tap.svelte";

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
    main = false,
    is,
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
    /** The picture the page is there for: on a phone it stands open, where the others are lines that open (E-1613). */
    main?: boolean;
    /** What its line on a phone says instead of the statement. */
    is?: string;
    children?: Snippet;
  } = $props();
  const inside = getContext<boolean | undefined>(INSIDE);
  const line = $derived(phone.current && !main && !inside);
  let open = $state(false);
</script>

{#snippet body()}
  <div class="ds-b"><b>{statement}</b>{#if caption}<span><Gloss text={caption} /></span>{/if}</div>
  <Fence>{@render children?.()}</Fence>
{/snippet}

{#if line}
  <div class="taplist" {@attach hold ? holds(hold, ready) : undefined}><Tap {icon} name={title} is={is ?? statement} tone={need ? "wait" : undefined} onpress={() => (open = true)} /></div>
  {#if open}
    <Sheet {title} {icon} {wide} onclose={() => (open = false)}>
      <div class="bare"><section class="dsec">{#if link}<div class="ch"><span></span>{@render link()}</div>{/if}{@render body()}</section></div>
    </Sheet>
  {/if}
{:else}
  <section class="dsec" class:wide class:need {@attach hold ? holds(hold, ready) : undefined}>
    <div class="ch"><span class="ct"><Icon name={icon} /><h2>{title}</h2></span>{@render link?.()}</div>
    {@render body()}
  </section>
{/if}
