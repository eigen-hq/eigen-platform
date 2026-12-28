<script lang="ts">
  // At the right of an app one can get: a button that brings it, and once it is
  // here the way to it. In a narrow tile the button is its icon alone. A small one stands in a
  // row of the grid as Office's in the first row of an area: 24px, as far from the edge
  // as from the row's top. There getting it stands on
  // one's own colour, and going to it in full contrast.
  import GoIcon from "phosphor-svelte/lib/ArrowRightIcon";
  import HereIcon from "phosphor-svelte/lib/CheckIcon";
  import GetIcon from "phosphor-svelte/lib/DownloadSimpleIcon";
  import { Button } from "$lib/components/ui/button";
  import { follow } from "../shell/router.svelte";
  import Busy from "./Busy.svelte";
  let { name, href, here, comes = false, does, small = false, wide = false }: {
    name: string;
    /** Where it is, once it is here. */
    href?: string;
    /** Who has it, where there is no page of it to go to. */
    here?: string;
    /** It is on its way. */
    comes?: boolean;
    /** Brings it, where one may. */
    does?: (at: HTMLElement) => Promise<unknown> | unknown;
    small?: boolean;
    /** Over the whole row, with its word: in the panel of what is open. */
    wide?: boolean;
  } = $props();
  let busy = $state(false);
  async function get(e: MouseEvent & { currentTarget: HTMLElement }) {
    busy = true;
    await does!(e.currentTarget);
    busy = false;
  }
</script>

{#if wide}
  {#if href}
    <Button class="w-full bg-foreground text-background hover:bg-foreground/80 focus-visible:bg-foreground/80 pointer-coarse:h-9" {href} onclick={follow as never} aria-label="Open {name} in My apps" title="Open in My apps">Open</Button>
  {:else if comes || busy}
    <Button variant="secondary" class="w-full pointer-coarse:h-9" disabled><Busy />Being installed</Button>
  {:else if does}
    <Button class="w-full bg-(--own) text-(--on-own) hover:bg-(--own)/80 focus-visible:bg-(--own)/80 pointer-coarse:h-9" onclick={get as never} aria-label="Install {name}" title="Install {name}"><GetIcon data-icon="inline-start" />Get</Button>
  {/if}
{:else if href}
  {#if small}
    <Button size="xs" class="relative bg-foreground bg-clip-border text-background after:absolute after:-inset-1.25 hover:bg-foreground/80 focus-visible:bg-foreground/80 @max-[14rem]:w-6 @max-[14rem]:px-0!" {href} onclick={follow as never} aria-label="Open {name} in My apps" title="Open in My apps"><span class="@max-[14rem]:hidden">Open</span><GoIcon class="size-3.5 @min-[14rem]:hidden" /></Button>
  {:else}
    <Button variant="ghost" size="icon" class="pointer-coarse:size-9" {href} onclick={follow as never} aria-label="Show {name} in My apps" title="Show in My apps"><GoIcon /></Button>
  {/if}
{:else if here}
  <span class="flex size-8 items-center justify-center" title={here}><HereIcon class="size-4" role="img" aria-label={here} /></span>
{:else if comes || busy}
  <span class={["flex items-center justify-center", small ? "size-6" : "size-8"]} title="Being installed"><Busy /></span>
{:else if does && small}
  <Button size="xs" class="relative bg-(--own) bg-clip-border text-(--on-own) after:absolute after:-inset-1.25 hover:bg-(--own)/80 focus-visible:bg-(--own)/80 @max-[14rem]:w-6 @max-[14rem]:px-0!" onclick={get as never} aria-label="Install {name}" title="Install {name}"><GetIcon data-icon="inline-start" class="size-3.5" /><span class="@max-[14rem]:hidden">Get</span></Button>
{:else if does}
  <Button variant="ghost" class="bg-foreground/8 hover:bg-foreground/15 pointer-coarse:h-9 @max-xs:size-8 @max-xs:px-0 pointer-coarse:@max-xs:size-9" onclick={get as never} aria-label="Install {name}" title="Install {name}"><GetIcon class="@xs:hidden" /><span class="@max-xs:hidden">Install</span></Button>
{/if}
