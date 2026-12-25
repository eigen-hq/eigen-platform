<script lang="ts">
  // The guide's search (E-427), as the console's own search looks: it
  // answers as you type with the pages that hold every word, each at the
  // part that answers best; arrows move, Enter opens, Escape closes. With
  // nothing typed, the start path and the concepts.
  import { type Guide, type Hit, search, startPath, WRITTEN } from "../../lib/guide";
  import { ask } from "../../shell/ask.svelte";
  import { dialog } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import { icon } from "./icons";

  let { guide, admin, onclose, onpick }: { guide: Guide; admin: boolean; onclose: () => void; onpick: (href: string) => void } = $props();
  let q = $state("");
  let active = $state(0);
  const hits = $derived<Hit[]>(
    q.trim()
      ? search(guide, q).slice(0, 12)
      : [...startPath(guide).map((p) => p.section), ...guide.sections.filter((s) => s.area === "How it works")].map((s) => ({ section: s, snippet: s.summary })),
  );
  $effect(() => {
    void q;
    active = 0;
  });
  const href = (h: Hit) => `/guide/${h.section.slug}${h.id ? `#${h.id}` : ""}`;
  function keys(e: KeyboardEvent) {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      active = (active + (e.key === "ArrowDown" ? 1 : -1) + hits.length) % Math.max(1, hits.length);
      document.getElementById(`ghit-${active}`)?.scrollIntoView({ block: "nearest" });
    } else if (e.key === "Enter" && hits[active]) {
      e.preventDefault();
      onpick(href(hits[active]!));
    }
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && onclose()} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="over" onclick={onclose}>
  <div class="box" role="dialog" aria-label="Search the guide" tabindex="-1" use:dialog onclick={(e) => e.stopPropagation()}>
    <label class="in">
      <Icon name="search" size={18} />
      <input data-first bind:value={q} onkeydown={keys} type="text" placeholder="What do you want to do?" autocomplete="off" spellcheck="false" aria-label="Search the guide" aria-controls="ghits" aria-activedescendant={hits.length ? `ghit-${active}` : undefined} />
      <kbd class="kbd">Esc</kbd>
      <button type="button" class="x" aria-label="Close" onclick={onclose}><Icon name="x" size={14} /></button>
    </label>
    <div id="ghits" role="listbox" aria-label="Pages">
      {#if !q.trim()}<span class="cap2">Start here</span>{/if}
      {#each hits as h, i (i)}
        <button id="ghit-{i}" role="option" aria-selected={i === active} class:act={i === active} onpointerenter={() => (active = i)} onclick={() => onpick(href(h))}>
          <span class="ic"><Icon name={icon(h.section.icon)} /></span>
          <span class="nm" lang={WRITTEN}>{h.section.title}<small class="where">{h.section.area}{#if h.heading} › {h.heading}{/if}</small><small>{h.snippet}</small></span>
        </button>
      {:else}
        <p class="none">Nothing found for "{q.trim()}".{#if admin}{" "}<button type="button" class="lk" onclick={() => ask.after(onclose, q.trim(), "the guide", true)}>Ask me ›</button>{/if}</p>
      {/each}
    </div>
  </div>
</div>

<style>
  .over {
    position: fixed;
    inset: 0;
    z-index: 70;
    display: flex;
    justify-content: center;
    align-items: flex-start;
    padding: 64px var(--s4) 0;
    background: rgba(0, 0, 0, 0.32);
    animation: fadein 0.18s ease both;
  }
  .box {
    width: min(600px, 100%);
    max-height: calc(100vh - 96px);
    display: flex;
    flex-direction: column;
    padding: 6px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
    box-shadow: var(--shadow-lg);
    outline: 0;
    animation: popin 0.22s var(--ease) both;
  }
  .in {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 48px;
    padding: 0 12px;
    color: var(--mute);
    flex: none;
    box-shadow: 0 1px 0 var(--edge);
  }
  .in input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: 0;
    background: transparent;
    font: inherit;
    font-size: var(--t-lead);
    color: var(--ink);
  }
  #ghits {
    display: grid;
    gap: 2px;
    padding: 6px 2px 2px;
    border-top: 1px solid var(--hl);
    overflow-y: auto;
  }
  .cap2 {
    padding: 6px 12px 2px;
  }
  #ghits > button {
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 12px;
    align-items: start;
    padding: 8px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: transparent;
    color: var(--ink);
    font: inherit;
    text-align: left;
    font-size: var(--t-sm);
    cursor: pointer;
  }
  #ghits > button.act {
    background: var(--tint-ink);
  }
  .ic {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    display: grid;
    place-items: center;
    background: var(--surface);
  }
  .nm {
    font-weight: 600;
    min-width: 0;
  }
  small {
    display: block;
    font-weight: 400;
    color: var(--mute);
    font-size: var(--t-cap);
    line-height: 1.4;
    overflow-wrap: anywhere;
  }
  small:not(.where) {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
  }
  small.where {
    color: var(--t2);
    font-weight: 500;
  }
  .none .lk {
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    cursor: pointer;
  }
  .none {
    margin: 0;
    padding: 16px 12px;
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .x {
    display: none;
  }
  /* On a phone it starts at the top, over the keyboard, and closes with a tap, as the search does. */
  @media (max-width: 720px) {
    .over {
      padding: var(--s2) var(--s2) 0;
    }
    .box {
      max-height: calc(100dvh - 2 * var(--s2));
    }
    kbd {
      display: none;
    }
    .x {
      flex: none;
      width: 32px;
      height: 32px;
      border: 0;
      border-radius: 50%;
      display: grid;
      place-items: center;
      background: var(--surface);
      color: var(--ink);
    }
  }
</style>
