<script lang="ts" module>
  /** How something stands: a color only where there is something to do. */
  export type Standing = { say: string; tone?: "look" | "bad"; /** As it should be, so where little room is nothing is said of it. */ well?: true };
</script>

<script lang="ts">
  let { say, tone, dot = false }: Standing & { /** Its sign alone, the words for whoever cannot see it. */ dot?: boolean } = $props();
</script>

<span class="flex min-w-0 items-center gap-2">
  {#if tone}<span class={["size-2 shrink-0 rounded-full", tone === "bad" ? "bg-destructive" : "bg-amber-500"]} aria-hidden="true"></span>{/if}
  <span class={dot ? "sr-only" : ["truncate", tone && "text-foreground"]}>{say}</span>
</span>
