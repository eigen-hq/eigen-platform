<script lang="ts">
  // Help right where the question comes up (E-412, E-427): a quiet button
  // on a page or section that opens the matching page of the guide in a
  // sheet, with its state, its steps and the ask box with it as context.
  import Failure from "../lib/ui/Failure.svelte";
  import type { Section } from "../lib/guide";
  import { readGuide } from "../lib/guidestate";
  import Icon from "../ds/Icon.svelte";
  import Sheet from "../ds/Sheet.svelte";
  import GuideSection from "./GuideSection.svelte";

  let { slug, here = "", label = "How it works" }: { slug: string; here?: string; admin?: boolean; label?: string } = $props();
  let open = $state(false);
  let section = $state<Section | null>(null);
  let more = $state<Section[]>([]);
  let failed = $state<unknown>(null);
  async function show() {
    open = true;
    failed = null;
    try {
      const g = await readGuide();
      section = g.sections.find((s) => s.slug === slug) ?? null;
      more = g.sections.filter((s) => s.area === section?.area && s.slug !== slug);
      if (!section) failed = new Error(`The guide has no page ${slug}.`);
    } catch (e) {
      failed = e;
    }
  }
</script>

<button type="button" class="b sm" onclick={show} aria-haspopup="dialog"><Icon name="book" size={14} />{label}</button>

{#if open}
  <Sheet title={section?.title ?? "The guide"} icon="book" wide onclose={() => (open = false)}>
    {#if failed}<Failure error={failed} doing="opening the guide" onretry={show} />{/if}
    {#if section}
      <p class="sum">{section.summary}</p>
      <GuideSection {section} {here} {more} head={false} />
    {/if}
  </Sheet>
{/if}

<style>
  .sum {
    margin: 0 0 var(--s4);
    font-size: var(--t-sm);
    color: var(--t2);
  }
</style>
