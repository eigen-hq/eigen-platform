<script lang="ts">
  // On to the app something is about, open among the apps; nothing where it is not here.
  import AppIcon from "phosphor-svelte/lib/SquaresFourIcon";
  import { appAt, type App } from "$lib/say";
  import Tool from "./Tool.svelte";
  let { apps, app }: { apps?: App[]; app?: string } = $props();
  const href = $derived(appAt(apps, app));
</script>

{#if href}<Tool label="Show the app" icon={AppIcon} {href} />{/if}
