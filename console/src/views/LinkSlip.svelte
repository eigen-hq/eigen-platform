<script lang="ts">
  // One row of what waits for the admin on Home: a picture, what it is
  // about, a sentence, and where it leads.
  import type { Snippet } from "svelte";
  import Icon from "../lib/ui/Icon.svelte";

  let { href, title, text, go, pic }: { href: string; title: string; text: string; go: string; pic: Snippet } = $props();
</script>

<a class="slip row" {href}>
  {@render pic()}
  <span class="txt">
    <strong>{title}</strong>
    <small>{text}</small>
  </span>
  <span class="go">{go}<Icon name="right" size={13} stroke={2} /></span>
</a>

<style>
  .slip {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr) auto;
    align-items: center;
    gap: 16px;
    padding: 18px 22px;
  }
  strong,
  small {
    display: block;
    overflow-wrap: anywhere;
  }
  strong {
    font-size: 15px;
    font-weight: 500;
    color: var(--color-ink);
  }
  small {
    margin-top: 2px;
    font-size: 13px;
    color: var(--color-text);
  }
  @media (max-width: 640px) {
    .slip {
      grid-template-columns: auto minmax(0, 1fr);
    }
    .go {
      grid-column: 2;
    }
  }
</style>
