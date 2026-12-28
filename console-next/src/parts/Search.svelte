<script lang="ts">
  // The search of a page, as Office's: its icon in the row, and the field that
  // comes out of it to the left, without a ground. What is typed keeps it open.
  import CloseIcon from "phosphor-svelte/lib/XIcon";
  import FindIcon from "phosphor-svelte/lib/MagnifyingGlassIcon";

  let { value = $bindable(), label, open = $bindable(false) }: { value: string; label: string; open?: boolean } = $props();
  let field: HTMLInputElement;
  let focused = $state(false);
  $effect(() => {
    open = focused || value !== "";
  });

  function onkeydown(e: KeyboardEvent) {
    if (e.key !== "Escape") return;
    e.preventDefault();
    if (value) value = "";
    else field.blur();
  }
</script>

<search class={["flex h-full items-center", open && "w-full min-w-0 sm:w-88"]}>
  <input
    bind:this={field}
    bind:value
    {onkeydown}
    onfocus={() => (focused = true)}
    onblur={() => (focused = false)}
    type="search"
    placeholder="{label}…"
    aria-label={label}
    class={["h-full min-w-0 bg-transparent text-right text-base outline-none placeholder:text-muted-foreground md:text-sm [&::-webkit-search-cancel-button]:hidden", open ? "flex-1 px-1.5" : "w-0 opacity-0"]}
  />
  <!-- Pressed, the field keeps the focus or gets it. -->
  <button
    type="button"
    tabindex={value ? 0 : -1}
    aria-label={value ? "Clear the search" : label}
    title={value ? "Clear the search" : label}
    onpointerdown={(e) => e.preventDefault()}
    onmousedown={(e) => e.preventDefault()}
    onclick={() => {
      value = "";
      field.focus();
    }}
    class={["flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-lg outline-none hover:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50 pointer-coarse:size-9 [&_svg]:size-4", open ? "text-foreground" : "text-foreground/60"]}
  >
    {#if value}<CloseIcon />{:else}<FindIcon />{/if}
  </button>
</search>
