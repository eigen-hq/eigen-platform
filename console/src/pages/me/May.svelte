<script lang="ts">
  // What an assistant may do for the person and what stays with them
  // (E-141, E-142): the same for every assistant, drawn as two sides of a
  // line with a lock on it.
  import type { IconName } from "../../ds/icons";
  import Icon from "../../ds/Icon.svelte";
  import Section from "../../ds/page/Section.svelte";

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
  <div class="cut"><span><Icon name="lock" size={14} /></span></div>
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
    background: none;
    border: 1.5px dashed var(--hl3);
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
    background: none;
    color: var(--ink);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  /* Its way ends at the lock. */
  .cut {
    height: 44px;
    display: grid;
    justify-items: center;
  }
  .cut::before {
    content: "";
    height: 16px;
    border-left: 1.5px solid var(--ink);
  }
  .cut span {
    width: 28px;
    height: 28px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .i {
      animation: pop 0.4s var(--ease) 0.2s backwards;
    }
  }
</style>
