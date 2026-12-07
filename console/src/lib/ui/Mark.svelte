<script lang="ts">
  // A project's mark inline, without a tile: in its brand color where both
  // tones read it, else in the text's (inkOf).
  import { inkOf, type Mark } from "../logos";
  let { mark, size = 14, title = "" }: { mark: Mark; size?: number; title?: string } = $props();
</script>

{#if "url" in mark}
  <img src={mark.url} alt={title} width={size} height={size} />
{:else}
  <svg width={size} height={size} viewBox="0 0 24 24" role={title ? "img" : undefined} aria-label={title || undefined} aria-hidden={title ? undefined : "true"}>
    <path d={mark.path} fill={inkOf(mark.hex)} />
  </svg>
{/if}

<style>
  img,
  svg {
    flex: none;
    display: block;
    object-fit: contain;
  }
</style>
