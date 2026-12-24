<script lang="ts">
  // Steps as connected stations (E-552, E-587): left to right, top to bottom
  // on a narrow screen, numbered, with light running from one to the next;
  // the key one stands out.
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Wires from "./Wires.svelte";

  let { steps, label }: { steps: { icon: IconName; title: string; note: string; key?: boolean }[]; label: string } = $props();
</script>

<div class="way">
<Wires wires={steps.slice(1).map((_, i) => ({ from: `s${i}`, to: `s${i + 1}` }))} />
<ol class="flw" aria-label={label}>
  {#each steps as s, i (i)}
    <li class="fl-n" class:key={s.key} data-at="s{i}">
      <span class="mt neu"><Icon name={s.icon} /></span>
      <b><span class="n">{i + 1} · </span>{s.title}</b>
      <small>{s.note}</small>
    </li>
  {/each}
</ol>
</div>

<style>
  .way {
    position: relative;
  }
  .flw {
    display: flex;
    align-items: stretch;
    gap: 40px;
    margin: var(--s4) 0 var(--s2);
    padding: 0;
    list-style: none;
  }
  .fl-n {
    flex: 1 1 0;
    min-width: 0;
    display: grid;
    align-content: start;
    justify-items: start;
    gap: 4px;
    padding: 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .fl-n b {
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    margin-top: 8px;
  }
  .n {
    margin-right: 0.3em;
    color: var(--mute);
    font-weight: 500;
  }
  .fl-n small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .mt.neu {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    background: var(--surface);
  }
  .fl-n.key {
    box-shadow: inset 0 0 0 1px var(--hl3);
  }
  :global(:root[data-lv]) .fl-n.key {
    box-shadow: inset 0 0 0 1px color-mix(in oklch, var(--g2) 60%, transparent), 0 0 30px -6px color-mix(in oklch, var(--g2) 70%, transparent);
  }
  @container (max-width: 560px) {
    .flw {
      flex-direction: column;
      gap: 28px;
    }
  }
</style>
