<script lang="ts">
  // A person: the platform keeps no pictures of them, so their initials.
  let { name, own = false, large = false }: { name: string; /** Oneself: in one's own color. */ own?: boolean; large?: boolean } = $props();
  const initials = $derived(name.split(/\s+/).slice(0, 2).map((w) => w.charAt(0).toUpperCase()).join(""));
</script>

<span class={["inline-flex shrink-0 items-center justify-center rounded-[25%] bg-muted font-medium text-muted-foreground ring-inset", own ? "ring-(--own)" : "ring-foreground/8", own && large ? "ring-3" : own ? "ring-2" : "ring-1", large ? "size-26 text-3xl" : "size-6 text-[0.625rem]"]} aria-hidden="true">{initials}</span>
