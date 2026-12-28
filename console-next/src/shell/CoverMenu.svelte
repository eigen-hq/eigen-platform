<script lang="ts">
  // The picture over a page's head, to pick as in Eigen Office: one of the motifs,
  // each shown over the head while the menu is on it, or one from one's files.
  // The page's own and the files come first: under the motifs nobody would find them.
  import FilesIcon from "phosphor-svelte/lib/UploadSimpleIcon";
  import PictureIcon from "phosphor-svelte/lib/ImageIcon";
  import CloseIcon from "phosphor-svelte/lib/XIcon";
  import { Button } from "$lib/components/ui/button";
  import * as Menu from "$lib/components/ui/dropdown-menu";
  import { coverFile, ownOf, pick, pickFile, pickedOf, tryOn } from "./covers.svelte";
  import { MOTIFS } from "./motifs";

  let { place }: { place: string } = $props();
  let input: HTMLInputElement;
  /** The file that could not be shown. */
  let refused = $state("");

  async function take(e: Event & { currentTarget: HTMLInputElement }) {
    const file = e.currentTarget.files?.[0];
    // So the same one can be picked again.
    e.currentTarget.value = "";
    if (!file) return;
    refused = "";
    try {
      await pickFile(place, file);
    } catch (why) {
      console.error("The picture was not taken", why);
      refused = file.name;
    }
  }
  $effect(() => () => tryOn(place));
</script>

{#snippet choice(value: string, picture: string, label: string)}
  <!-- Pointer and keys alike put the focus on it. -->
  <Menu.RadioItem {value} closeOnSelect onfocus={() => tryOn(place, picture)} class="cursor-pointer gap-2.5 pointer-coarse:min-h-9">
    <span class="relative h-5 w-16 shrink-0 overflow-hidden rounded-sm bg-muted">
      <img src={coverFile(picture, "light", true)} alt="" loading="lazy" class="absolute inset-0 size-full object-cover dark:hidden" />
      <img src={coverFile(picture, "dark", true)} alt="" loading="lazy" class="absolute inset-0 hidden size-full object-cover dark:block" />
    </span>
    {label}
  </Menu.RadioItem>
{/snippet}

<div class="relative ml-auto shrink-0">
  <Menu.Root onOpenChange={(open) => (open ? (refused = "") : tryOn(place))}>
    <Menu.Trigger>
      {#snippet child({ props })}
        <Button {...props} variant="ghost" size="icon" title="Picture of this page" aria-label="Picture of this page" class="pointer-coarse:size-9"><PictureIcon /></Button>
      {/snippet}
    </Menu.Trigger>
    <Menu.Content align="end" class="max-h-[min(28rem,var(--bits-dropdown-menu-content-available-height))] w-64">
      <Menu.RadioGroup bind:value={() => pickedOf(place), (v) => pick(place, v)} aria-label="Picture of this page">
        {@render choice("", ownOf(place), "This page's own")}
        <Menu.Item onfocus={() => tryOn(place)} onSelect={() => input.click()} class="cursor-pointer gap-2.5 pointer-coarse:min-h-9"><span class="flex w-16 shrink-0 justify-center"><FilesIcon /></span>From your files…</Menu.Item>
        <Menu.Separator />
        {#each MOTIFS as m (m.name)}{@render choice(m.name, m.name, m.label)}{/each}
      </Menu.RadioGroup>
    </Menu.Content>
  </Menu.Root>
  <input bind:this={input} type="file" accept="image/*" class="hidden" tabindex="-1" aria-hidden="true" onchange={take} />

  {#if refused}
    <div role="alert" class="absolute top-full right-0 z-30 mt-1 w-80 max-w-[calc(100vw-1rem)] rounded-lg bg-popover p-3 text-sm text-popover-foreground shadow-md ring-1 ring-foreground/10">
      <div class="flex items-start gap-2">
        <p class="min-w-0 flex-1 font-medium">This picture cannot be shown</p>
        <Button variant="ghost" size="icon-xs" aria-label="Close" title="Close" onclick={() => (refused = "")}><CloseIcon /></Button>
      </div>
      <p class="mt-1 wrap-anywhere">This browser cannot open {refused}. Photos straight from an iPhone are often like that. Your page keeps the picture it had.</p>
      <Button class="mt-3" onclick={() => input.click()}>Choose a JPG or PNG</Button>
    </div>
  {/if}
</div>
