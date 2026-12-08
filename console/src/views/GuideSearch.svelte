<script lang="ts">
  // The guide's search (E-427): opened by its field, Cmd or Ctrl K, or "/".
  // It answers as you type with the pages that hold every word, each at the
  // part that answers best; arrows move, Enter opens, Escape closes. With
  // nothing typed, the start path and the concepts.
  import { search, startPath, type Guide, type Hit } from "../lib/guide";
  import Icon from "../lib/ui/Icon.svelte";
  import type { IconName } from "../lib/ui/icons";
  import Tile from "../lib/ui/Tile.svelte";

  let { guide, admin, onclose, onpick }: { guide: Guide; admin: boolean; onclose: () => void; onpick: (href: string) => void } = $props();
  let dialog: HTMLDialogElement;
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
  $effect(() => {
    dialog.showModal();
  });
  const href = (h: Hit) => `/guide/${h.section.slug}${h.id ? `#${h.id}` : ""}`;
  function key(e: KeyboardEvent) {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      active = (active + (e.key === "ArrowDown" ? 1 : -1) + hits.length) % Math.max(1, hits.length);
      dialog.querySelector(`[data-i="${active}"]`)?.scrollIntoView({ block: "nearest" });
    } else if (e.key === "Enter" && hits[active]) {
      e.preventDefault();
      onpick(href(hits[active]!));
    }
  }
  let pressed = false;
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog
  bind:this={dialog}
  aria-label="Search the guide"
  oncancel={(e) => { e.preventDefault(); onclose(); }}
  onpointerdown={(e) => (pressed = e.target === dialog)}
  onclick={(e) => pressed && e.target === dialog && onclose()}
>
  <div class="box">
    <label class="field">
      <Icon name="search" size={18} />
      <!-- svelte-ignore a11y_autofocus -->
      <input
        type="search"
        bind:value={q}
        onkeydown={key}
        placeholder="What do you want to do?"
        aria-label="Search the guide"
        aria-controls="guide-hits"
        aria-activedescendant={hits.length ? `hit-${active}` : undefined}
        autocomplete="off"
        autofocus
      />
      <kbd>Esc</kbd>
    </label>
    {#if !q.trim()}<p class="hint">Start here</p>{/if}
    {#if hits.length}
      <ul id="guide-hits" role="listbox" aria-label="Pages">
        {#each hits as h, i (h.section.slug + (h.id ?? ""))}
          <li role="option" id="hit-{i}" aria-selected={i === active} data-i={i}>
            <a href={href(h)} class:on={i === active} onclick={(e) => { e.preventDefault(); onpick(href(h)); }} onmousemove={() => (active = i)}>
              <Tile icon={h.section.icon as IconName} size={32} />
              <span class="text">
                <strong>{h.section.title}</strong>
                <span class="where">{h.section.area}{#if h.heading}<Icon name="right" size={11} />{h.heading}{/if}</span>
                <small>{h.snippet}</small>
              </span>
              <Icon name="arrow" size={14} />
            </a>
          </li>
        {/each}
      </ul>
    {:else}
      <p class="none">
        Nothing in the guide holds all of "{q.trim()}". Try fewer or other words{#if admin}, or ask the agents in the ask box on <a href="/" onclick={(e) => { e.preventDefault(); onpick("/"); }}>Overview</a>{/if}.
      </p>
    {/if}
    <p class="keys" aria-hidden="true"><span><kbd><Icon name="up" size={11} /></kbd><kbd><Icon name="down" size={11} /></kbd>to move</span><span><kbd>Enter</kbd>to open</span></p>
  </div>
</dialog>

<style>
  dialog {
    width: min(640px, calc(100vw - 24px));
    max-height: min(620px, calc(100vh - 80px));
    margin: 10vh auto auto;
    padding: 0;
    border: 0;
    border-radius: var(--radius-panel);
    background: var(--color-surface);
    box-shadow: var(--shadow-menu), 0 0 0 1px var(--color-line);
    color: var(--color-text);
    overflow: hidden;
  }
  dialog::backdrop {
    background: color-mix(in srgb, var(--color-stack) 45%, transparent);
  }
  .box {
    display: flex;
    flex-direction: column;
    max-height: inherit;
  }
  .field {
    display: flex;
    align-items: center;
    gap: 12px;
    padding: 0 16px;
    height: 58px;
    border-bottom: 1px solid var(--color-hairline);
    color: var(--color-muted);
  }
  input {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: 16.5px;
    color: var(--color-ink);
    outline: none;
  }
  input::-webkit-search-cancel-button {
    display: none;
  }
  kbd {
    display: inline-flex;
    align-items: center;
    padding: 1px 6px;
    border-radius: 5px;
    box-shadow: 0 0 0 1px var(--color-line);
    font: inherit;
    font-size: 11.5px;
    color: var(--color-muted);
  }
  .hint {
    margin: 12px 18px 2px;
    font-size: 12px;
    font-weight: 600;
    color: var(--color-muted);
  }
  ul {
    margin: 0;
    padding: 6px;
    list-style: none;
    overflow-y: auto;
  }
  a {
    display: grid;
    grid-template-columns: 32px 1fr 14px;
    gap: 12px;
    align-items: start;
    padding: 10px 12px;
    border-radius: var(--radius-box);
    color: inherit;
    text-decoration: none;
  }
  a > :global(svg:last-child) {
    align-self: center;
    color: var(--color-muted);
    visibility: hidden;
  }
  a.on {
    background: var(--color-hover);
  }
  a.on > :global(svg:last-child) {
    visibility: visible;
  }
  .text {
    display: flex;
    flex-direction: column;
    gap: 1px;
    min-width: 0;
  }
  strong {
    font-size: 14.5px;
    color: var(--color-ink);
  }
  .where {
    display: block;
    font-size: 12px;
    font-weight: 550;
    color: var(--color-text);
  }
  .where :global(svg) {
    display: inline;
    margin: 0 3px;
    vertical-align: -1px;
    color: var(--color-muted);
  }
  small {
    font-size: 12.5px;
    line-height: 1.45;
    color: var(--color-muted);
    overflow-wrap: anywhere;
  }
  .none {
    margin: 0;
    padding: 22px 18px;
    font-size: 14px;
    color: var(--color-muted);
  }
  .none a {
    display: inline;
    padding: 0;
    color: var(--color-ink);
    text-decoration: underline;
  }
  .keys {
    display: flex;
    gap: 16px;
    margin: 0;
    padding: 10px 16px;
    border-top: 1px solid var(--color-hairline);
    font-size: 12px;
    color: var(--color-muted);
  }
  .keys span {
    display: flex;
    align-items: center;
    gap: 4px;
  }
  @media (max-width: 720px) {
    dialog {
      margin-top: 12px;
    }
    .keys {
      display: none;
    }
  }
</style>
