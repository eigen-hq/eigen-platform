<script lang="ts">
  // A field for more than a line; it grows with what is typed in it.
  let { label, value = $bindable(""), placeholder, most = 2000, rows = 3, exact = false }: { label: string; value?: string; placeholder?: string; most?: number; rows?: number; /** A key or a file: every sign counts. */ exact?: boolean } = $props();
</script>

<textarea
  aria-label={label}
  {placeholder}
  {rows}
  maxlength={most}
  bind:value
  autocomplete="off"
  autocapitalize={exact ? "none" : undefined}
  spellcheck={!exact}
  class={["field-sizing-content max-h-60 w-full resize-none rounded-lg border bg-transparent px-2.5 py-1.5 text-base leading-5 outline-none placeholder:text-muted-foreground focus-visible:border-ring md:text-sm dark:bg-input/30", exact && "font-mono md:text-xs"]}
></textarea>
