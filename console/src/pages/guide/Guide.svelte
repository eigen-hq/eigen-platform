<script lang="ts">
  // The guide inside the console (E-412, E-427): its front page or one of
  // its pages, and a search over all of it. For everyone: a person without
  // a role finds how to connect their assistant here too. The console's
  // own search (Cmd or Ctrl K) leads here; the guide's search opens from
  // its field.
  import type { Guide } from "../../lib/guide";
  import { readGuide } from "../../lib/guidestate";
  import Failure from "../../lib/ui/Failure.svelte";
  import Head from "../../ds/page/Head.svelte";
  import Waiting from "../../ds/page/Waiting.svelte";
  import Home from "./Home.svelte";
  import Page from "./Page.svelte";
  import Search from "./Search.svelte";

  let { open, admin, onnavigate }: { open?: string; admin: boolean; onnavigate: (href: string) => void } = $props();
  let guide = $state<Guide | null>(null);
  let failed = $state<unknown>(null);
  function load() {
    failed = null;
    readGuide()
      .then((g) => (guide = g))
      .catch((e: unknown) => (failed = e));
  }
  $effect(() => {
    load();
  });

  const section = $derived(open ? guide?.sections.find((s) => s.slug === open) : undefined);
  let searching = $state(false);
  // A hit at a part of the page on screen scrolls there; another page
  // opens at it by itself.
  function pick(href: string) {
    searching = false;
    onnavigate(href);
    const id = decodeURIComponent(href.split("#")[1] ?? "");
    if (!id) return;
    requestAnimationFrame(() => {
      const el = document.getElementById(id);
      if (el instanceof HTMLDetailsElement) el.open = true;
      el?.scrollIntoView({ block: "start" });
    });
  }
</script>

{#if failed}
  <Head title="The guide did not load." />
  <div class="dwrap fl"><Failure error={failed} doing="reading the guide" onretry={() => load()} /></div>
{:else if !guide}
  <Waiting title="Opening the guide" />
{:else if open && section}
  {#key section.slug}<Page {guide} {section} onsearch={() => (searching = true)} />{/key}
{:else if open}
  <Head title="This page is not in the guide." sub="It may have moved. The front page lists every page, and the search finds them by their words." />
  <div class="dwrap fl"><a class="b p" href="/guide">To the guide's front page</a></div>
{:else}
  <Home {guide} {admin} onsearch={() => (searching = true)} />
{/if}
{#if searching && guide}<Search {guide} {admin} onclose={() => (searching = false)} onpick={pick} />{/if}

<style>
  .fl {
    margin-top: var(--s6);
  }
  .b {
    text-decoration: none;
  }
</style>
