<script lang="ts">
  // An app's logo on a light tile, in both tones; without one, its initials.
  import { logo } from "@cell/ui/logos";
  let { names, title, large = false }: { names: (string | undefined)[]; title: string; large?: boolean } = $props();
  // Without what tells it from another of its kind: "Paperless-ngx (paperless-hr)".
  const kind = $derived(title.replace(/ \(.*\)$/, ""));
  const found = $derived(logo(...names, kind));
  const initials = $derived(kind.split(/\s+/).slice(0, 2).map((w) => w.charAt(0).toUpperCase()).join(""));
</script>

<span class={["inline-flex shrink-0 items-center justify-center rounded-[25%] bg-white font-medium text-neutral-600 ring-1 ring-black/8 ring-inset", large ? "size-(--tile-logo) text-base" : "size-6 text-[0.625rem]"]}>
  {#if found && "url" in found}
    <img src={found.url} alt="" class="size-3/5 object-contain" />
  {:else if found}
    <svg viewBox="0 0 24 24" class="size-3/5" aria-hidden="true"><path d={found.path} fill={found.hex.startsWith("#") ? found.hex : `#${found.hex}`} /></svg>
  {:else}
    <span aria-hidden="true">{initials}</span>
  {/if}
</span>
