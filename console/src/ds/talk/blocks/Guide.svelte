<script lang="ts">
  // A page of the guide as an agent's how-to answer (E-412, E-427): what it
  // is about, its state in this cell with the page that does it, its
  // picture and the steps with this cell's values; the whole page is one
  // tap away.
  import { kindOf, measure, type Section } from "../../../lib/guide";
  import Body from "../../../pages/guide/Body.svelte";
  import { icon } from "../../../pages/guide/icons";
  import Picture from "../../../pages/guide/Picture.svelte";
  import State from "../../../pages/guide/State.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Row from "../../page/Row.svelte";

  let { section }: { section: Section } = $props();
  const size = $derived(measure(section));
  // The page that does the step, unless it is the guide itself.
  const page = $derived(section.page && section.page !== "/guide" ? section.page : "");
</script>

<Row title={section.title} note={[kindOf(section.area), size.steps ? `${size.steps} ${size.steps === 1 ? "step" : "steps"}` : "", `${size.minutes} min read`].filter(Boolean).join(" · ")} href="/guide/{section.slug}">
  {#snippet lead()}<span class="mt neu"><Icon name={icon(section.icon)} /></span>{/snippet}
  {#snippet trail()}<span class="lk">Open ›</span>{/snippet}
</Row>
<div class="gd">
  <State slug={section.slug} {page} live />
  {#if section.picture}<Picture name={section.picture} />{/if}
  <Body body={section.body} compact />
</div>

<style>
  .gd {
    display: grid;
    gap: var(--s4);
    min-width: 0;
    padding: var(--s2) 0 var(--s2);
    color: var(--ink);
  }
</style>
