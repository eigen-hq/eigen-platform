<script lang="ts">
  // What an assistant may do for the person and what stays with them
  // (E-141, E-142): the same for every assistant, drawn as two sides of one
  // line.
  import type { IconName } from "../../ds/icons";
  import Icon from "../../ds/Icon.svelte";
  import Section from "../../ds/page/Section.svelte";

  let { admin }: { admin: boolean } = $props();
  type Thing = readonly [icon: IconName, title: string, note: string];
  const does = $derived<Thing[]>([
    ["eye", "Reads what you may see", "Apps, machines, backups, changes"],
    ["know", "Searches what is shared with you", "Knowledge and the guide"],
    ["tools", "Works in your apps", "With the tools of the ones you may open"],
    ...(admin ? ([["robot", "Asks the cell's agents for work", "An app it brings in waits for an admin"]] as Thing[]) : []),
  ]);
  const stays: Thing[] = [
    ["check", "Your yes to a change", "It waits for you under Changes"],
    ["key", "Passwords, keys and settings", "It never sees or changes them"],
  ];
</script>

{#snippet things(list: Thing[])}
  {#each list as [icon, title, note] (title)}<li><span class="i"><Icon name={icon} size={16} /></span><span><b>{title}</b><small>{note}</small></span></li>{/each}
{/snippet}

<Section icon="sec" title="What it may do" wide statement="As much as you may, never more" caption="What it does carries your name, marked as done through your assistant.">
  <div class="two">
    <div><span class="cap2">It does for you</span><ul>{@render things(does)}</ul></div>
    <div class="st"><span class="cap2">Stays with you</span><ul>{@render things(stays)}</ul></div>
  </div>
</Section>

<style>
  .two {
    display: grid;
    grid-template-columns: minmax(0, 1.6fr) minmax(0, 1fr);
    gap: 8px;
  }
  .two > div {
    padding: 16px 18px 18px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .two > .st {
    background: none;
    border: 1.5px dashed var(--line);
  }
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
    gap: 16px 20px;
    margin: 14px 0 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: grid;
    grid-template-columns: 36px minmax(0, 1fr);
    gap: 12px;
    align-items: center;
  }
  .i {
    width: 36px;
    height: 36px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
  }
  .st .i {
    background: var(--surface);
    color: var(--ink);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  b {
    display: block;
    font-size: var(--t-sm);
    font-weight: 600;
    line-height: 1.3;
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .i {
      animation: pop 0.4s var(--ease) 0.2s backwards;
    }
  }
  @container sec (max-width: 620px) {
    .two {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
