<script lang="ts">
  // One icon from the set, in the text's color.
  import { icons, type IconName } from "./icons";
  let { name, size = 16 }: { name: IconName; size?: number } = $props();
</script>

<svg viewBox="0 0 256 256" width={size} height={size} fill="currentColor" aria-hidden="true"><path d={icons[name]} /></svg>

<style>
  svg {
    flex: none;
    display: block;
  }
</style>
