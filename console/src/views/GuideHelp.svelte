<script lang="ts">
  // Help right where the question comes up (E-412, E-427): a quiet button
  // on a page or section that opens the matching page of the guide in
  // place, with its state, its steps and the ask box with it as context.
  import type { Section } from "../lib/guide";
  import { readGuide } from "../lib/guidestate";
  import Drawer from "../lib/ui/Drawer.svelte";
  import Icon from "../lib/ui/Icon.svelte";
  import GuideSection from "./GuideSection.svelte";

  let { slug, here = "", admin = false, label = "How it works" }: { slug: string; here?: string; admin?: boolean; label?: string } = $props();
  let open = $state(false);
  let section = $state<Section | null>(null);
  let more = $state<Section[]>([]);
  let failed = $state("");
  async function show() {
    open = true;
    try {
      const g = await readGuide();
      section = g.sections.find((s) => s.slug === slug) ?? null;
      more = g.sections.filter((s) => s.area === section?.area && s.slug !== slug);
      failed = section ? "" : `The guide has no section ${slug}.`;
    } catch (e) {
      failed = e instanceof Error ? e.message : String(e);
    }
  }
</script>

<button type="button" class="help" onclick={show} aria-haspopup="dialog"><Icon name="help" size={15} />{label}</button>

{#if open}
  <Drawer title={section?.title ?? "The guide"} subtitle={section?.summary ?? ""} onclose={() => (open = false)}>
    {#if failed}<p class="fail" role="alert">{failed}</p>{/if}
    {#if section}<GuideSection {section} {here} {admin} {more} head={false} />{/if}
  </Drawer>
{/if}

<style>
  .help {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 5px 10px 5px 8px;
    border: 0;
    border-radius: 999px;
    background: none;
    box-shadow: inset 0 0 0 1px var(--color-line);
    color: var(--color-muted);
    font: inherit;
    font-size: 12.5px;
    font-weight: 550;
    cursor: pointer;
    white-space: nowrap;
  }
  .help:hover,
  .help:focus-visible {
    color: var(--color-ink);
    box-shadow: inset 0 0 0 1px var(--color-line-strong);
  }
  .fail {
    color: var(--color-warn-text);
  }
</style>
