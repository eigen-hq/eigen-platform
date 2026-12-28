<script lang="ts">
  // A person: the platform keeps no pictures of them, so their initials.
  let { name }: { name: string } = $props();
  const initials = $derived(name.split(/\s+/).slice(0, 2).map((w) => w.charAt(0).toUpperCase()).join(""));
</script>

<span class="inline-flex size-6 shrink-0 items-center justify-center rounded-[25%] bg-muted text-[0.625rem] font-medium text-muted-foreground ring-1 ring-foreground/8 ring-inset" aria-hidden="true">{initials}</span>
