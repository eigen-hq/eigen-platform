<script lang="ts">
  // At the right of an app one can get: a button that brings it, and once it is
  // here the way to it. In a narrow tile the button is its icon alone.
  import GoIcon from "phosphor-svelte/lib/ArrowRightIcon";
  import HereIcon from "phosphor-svelte/lib/CheckIcon";
  import GetIcon from "phosphor-svelte/lib/DownloadSimpleIcon";
  import { Button } from "$lib/components/ui/button";
  import { follow } from "../shell/router.svelte";
  import Busy from "./Busy.svelte";
  let { name, href, here, comes = false, does }: {
    name: string;
    /** Where it is, once it is here. */
    href?: string;
    /** Who has it, where there is no page of it to go to. */
    here?: string;
    /** It is on its way. */
    comes?: boolean;
    /** Brings it, where one may. */
    does?: (at: HTMLElement) => Promise<unknown> | unknown;
  } = $props();
  let busy = $state(false);
  async function get(e: MouseEvent & { currentTarget: HTMLElement }) {
    busy = true;
    await does!(e.currentTarget);
    busy = false;
  }
</script>

{#if href}
  <Button variant="ghost" size="icon" class="pointer-coarse:size-9" {href} onclick={follow as never} aria-label="Show {name} in My apps" title="Show in My apps"><GoIcon /></Button>
{:else if here}
  <span class="flex size-8 items-center justify-center" title={here}><HereIcon class="size-4" role="img" aria-label={here} /></span>
{:else if comes || busy}
  <span class="flex size-8 items-center justify-center" title="Being installed"><Busy /></span>
{:else if does}
  <Button variant="ghost" class="bg-foreground/8 hover:bg-foreground/15 pointer-coarse:h-9 @max-xs:size-8 @max-xs:px-0 pointer-coarse:@max-xs:size-9" onclick={get as never} aria-label="Install {name}" title="Install {name}"><GetIcon class="@xs:hidden" /><span class="@max-xs:hidden">Install</span></Button>
{/if}
