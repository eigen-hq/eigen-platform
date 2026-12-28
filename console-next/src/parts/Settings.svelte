<script lang="ts">
  // A part of a settings page: its name, its rows, a free row under it.
  import type { Snippet } from "svelte";
  let { title, children }: { title: string; children: Snippet } = $props();
</script>

<section aria-label={title} class="mb-9 flex flex-col gap-1 pl-1.5 text-sm">
  <h2 class="flex h-8 items-center px-1 font-medium">{title}</h2>
  {@render children()}
</section>
