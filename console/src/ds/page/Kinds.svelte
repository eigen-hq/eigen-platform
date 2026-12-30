<script lang="ts" generics="T extends string">
  // The first choice of a form, as cards one recognizes: where something
  // comes from or goes to, by its logo or sign, with a word on what it means.
  import { mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";

  type Kind = { v: T; title: string; note?: string; logos?: string[]; icon?: IconName };
  let { value = $bindable(), options, label, onchange }: { value: T; options: Kind[]; label: string; onchange?: () => void } = $props();
  const name = $props.id();
</script>

<!-- Three stand side by side, two or four in pairs. -->
<div class="kinds" class:three={options.length === 3} role="radiogroup" aria-label={label}>
  {#each options as k (k.v)}
    <label class:on={value === k.v}>
      <input type="radio" {name} value={k.v} bind:group={value} {onchange} />
      <span class="lg">{#each k.logos ?? [] as l (l)}<AppIcon title={k.title} mark={mark([l])} size={32} />{:else}<span class="sign"><Icon name={k.icon ?? "home"} size={18} /></span>{/each}</span>
      <span class="t"><b>{k.title}</b>{#if k.note}<small>{k.note}</small>{/if}</span>
    </label>
  {/each}
</div>

<style>
  .kinds {
    display: grid;
    /* In pairs, and one below the other where a pair has no room, as beside a conversation. */
    grid-template-columns: repeat(auto-fit, minmax(min(100%, max(210px, 50% - 8px)), 1fr));
    gap: 8px;
  }
  .kinds label {
    position: relative;
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--mute);
    cursor: pointer;
    transition: box-shadow var(--d2) var(--ease);
  }
  @media (hover: hover) {
    .kinds label:hover {
      box-shadow: inset 0 0 0 1px var(--hl3);
    }
  }
  .kinds label.on {
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .kinds label:has(:focus-visible) {
    outline: 2px solid var(--focus);
    outline-offset: 2px;
  }
  input {
    position: absolute;
    width: 1px;
    height: 1px;
    opacity: 0;
  }
  .lg {
    display: flex;
    flex: none;
    gap: 6px;
  }
  .sign {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    background: var(--surface);
    color: var(--ink);
  }
  .t {
    display: grid;
    gap: 2px;
    min-width: 0;
    line-height: 1.35;
  }
  .t b {
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--ink);
  }
  .t small {
    font-size: var(--t-cap);
    color: var(--mute);
    text-wrap: pretty;
  }
  @media (min-width: 721px) {
    .three {
      grid-template-columns: repeat(3, minmax(0, 1fr));
    }
    .three label {
      flex-direction: column;
      align-items: flex-start;
    }
  }
  @media (max-width: 720px) {
    .kinds {
      grid-template-columns: minmax(0, 1fr);
    }
    /* The words begin at one edge, however many logos there are. */
    .kinds.three label {
      flex-direction: row-reverse;
      justify-content: space-between;
    }
  }
</style>
