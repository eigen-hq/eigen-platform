<script lang="ts">
  // A technical word, explained without lecturing (E-552): the first time a
  // word of the guide's glossary appears on a view it is underlined dotted,
  // and a tap explains it in one sentence. People who chose technical
  // detail see plain text.
  import { glossary, pieces } from "../../lib/gloss.svelte";
  import { prefs } from "../../lib/prefs.svelte";

  let { text }: { text: string } = $props();
  const me = {};
  const parts = $derived(prefs.tech ? [{ text }] : pieces(text, glossary.terms, me));
  let open = $state<number>();
</script>

{#each parts as p, i (i)}{#if p.term}<button type="button" class="gls" aria-expanded={open === i} onclick={() => (open = open === i ? undefined : i)}>{p.text}</button>{#if open === i}<span class="gtip" role="note">{p.term.says}</span>{/if}{:else}{p.text}{/if}{/each}

<style>
  .gls {
    border: 0;
    background: none;
    padding: 0;
    font: inherit;
    color: inherit;
    cursor: help;
    text-decoration: underline dotted;
    text-decoration-color: var(--mute);
    text-underline-offset: 3px;
  }
  .gtip {
    display: block;
    margin: 6px 0;
    padding: 8px 12px;
    border-radius: var(--r-md);
    background: var(--raised);
    color: var(--ink);
    font-size: var(--t-cap);
    max-width: 48ch;
  }
</style>
