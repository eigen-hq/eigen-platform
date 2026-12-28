<script lang="ts">
  // A page that stands alone, where the console is not open: the mark, what it is
  // about, and what to do.
  import type { Snippet } from "svelte";
  import Mark from "./Mark.svelte";
  let { title, texts = [], role, children }: { title: string; texts?: (string | false | undefined)[]; role?: "alert" | "status"; children?: Snippet } = $props();
</script>

<svelte:head><title>{title} | Console</title></svelte:head>
<main class="flex min-h-svh flex-col items-center justify-center gap-6 p-4 text-center text-sm" {role}>
  <span class="size-10"><Mark /></span>
  <div class="flex max-w-md flex-col gap-2 text-balance">
    <h1 class="text-2xl font-semibold tracking-tight">{title}</h1>
    {#each texts.filter(Boolean) as text}<p class="text-muted-foreground">{text}</p>{/each}
  </div>
  {@render children?.()}
</main>
