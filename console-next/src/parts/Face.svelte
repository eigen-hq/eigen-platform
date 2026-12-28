<script lang="ts">
  // A person: the platform keeps no pictures of them, so their initials.
  let { name, own = false }: { name: string; /** Oneself: in one's own color. */ own?: boolean } = $props();
  const initials = $derived(name.split(/\s+/).slice(0, 2).map((w) => w.charAt(0).toUpperCase()).join(""));
</script>

<span class={["inline-flex size-6 shrink-0 items-center justify-center rounded-[25%] text-[0.625rem] font-medium", own ? "bg-(--own)/35 text-foreground" : "bg-muted text-muted-foreground ring-1 ring-foreground/8 ring-inset"]} aria-hidden="true">{initials}</span>
