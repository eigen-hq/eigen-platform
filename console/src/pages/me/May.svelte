<script lang="ts">
  // What an assistant may do for the person and what stays with them
  // (E-141, E-142): the same for every assistant, its way
  // ends at a lock.
  import type { IconName } from "@cell/ui/icons";
  import Icon from "@cell/ui/Icon.svelte";
  import Section from "../../ds/page/Section.svelte";
  import Thread from "../../ds/viz/Thread.svelte";

  let { admin }: { admin: boolean } = $props();
  type Thing = readonly [icon: IconName, title: string];
  const does = $derived<Thing[]>([
    ["eye", "See what you see"],
    ["know", "Search your knowledge"],
    ["tools", "Work in your apps"],
    ...(admin ? ([["robot", "Ask the cell's agents"]] as Thing[]) : []),
  ]);
  const stays: Thing[] = [
    ["check", "Your yes"],
    ["key", "Passwords and keys"],
    ["sliders", "Settings"],
  ];
</script>

{#snippet things(list: Thing[])}<ul>{#each list as [icon, title] (title)}<li><span class="i"><Icon name={icon} size={14} /></span>{title}</li>{/each}</ul>{/snippet}

<Section icon="sec" title="What it may do" statement="As much as you, never more">
  <div class="may">{@render things(does)}</div>
  <div class="cut"><Thread down /><span><Icon name="lock" size={14} /></span></div>
  <div class="may st"><span class="cap2">Only you</span>{@render things(stays)}</div>
</Section>

<style>
  .may {
    display: grid;
    gap: 10px;
    padding: 16px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .may.st {
    padding-top: 10px;
    background: none;
  }
  ul {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: inline-flex;
    align-items: center;
    gap: 10px;
    min-height: 32px;
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .i {
    width: 28px;
    height: 28px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .st .i {
    background: var(--bg-page);
    color: var(--ink);
  }
  /* Its way ends at the lock. */
  .cut {
    height: 60px;
    display: grid;
    grid-template-rows: 1fr auto;
    justify-items: center;
  }
  .cut > span:not(:global(.th)) {
    width: 28px;
    height: 28px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--ink);
    color: var(--surface);
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .i {
      animation: pop 0.4s var(--ease) 0.2s backwards;
    }
  }
</style>
