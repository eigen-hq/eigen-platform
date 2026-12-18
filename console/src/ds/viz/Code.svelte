<script lang="ts">
  // A QR code of an address, for a phone's camera. Always dark on light,
  // since some cameras read nothing else. Draws nothing for a text too long.
  import { qr } from "../../lib/qr";
  let { text, size = 88 }: { text: string; size?: number } = $props();
  const code = $derived(qr(text));
  const path = $derived(code?.flatMap((row, y) => row.flatMap((on, x) => (on ? [`M${x} ${y}h1v1h-1z`] : []))).join("") ?? "");
</script>

{#if code}<svg class="qr" viewBox="-2 -2 {code.length + 4} {code.length + 4}" width={size} height={size} shape-rendering="crispEdges" role="img" aria-label="A code for the phone's camera: it opens {text}"><path d={path} /></svg>{/if}

<style>
  .qr {
    flex: none;
    border-radius: var(--r-sm);
    background: var(--white);
    fill: oklch(0.16 0 0);
  }
</style>
