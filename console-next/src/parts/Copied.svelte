<script lang="ts">
  // Something to take along as it is: a line to run, a key, a password.
  import Tool from "./Tool.svelte";
  let { label, text }: { /** What copying it is called: "Copy the key". */ label: string; text: string } = $props();
</script>

<div class="flex min-w-0 items-center gap-1 rounded-lg bg-muted pl-2.5"><code class="min-w-0 flex-1 truncate font-mono text-xs" title={text}>{text}</code><Tool {label} copies={text} /></div>
