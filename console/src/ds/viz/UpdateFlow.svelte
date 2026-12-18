<script lang="ts">
  // Steps as connected phases, numbered, the last one the result (E-552).
  // Narrow, they stack with the arrows pointing down.
  import Icon from "../Icon.svelte";
  import type { IconName } from "../icons";

  let { steps }: { steps: { icon: IconName; title: string; note: string }[] } = $props();
</script>

<ol class="flw">
  {#each steps as s, i (s.title)}
    {#if i}<li class="fl-a" aria-hidden="true"></li>{/if}
    <li class="fl-n" class:key={i === steps.length - 1}>
      <span class="mt neu"><Icon name={s.icon} /></span>
      <b><span class="n">{i + 1} ·&nbsp;</span>{s.title}</b>
      <small>{s.note}</small>
    </li>
  {/each}
</ol>

<style>
  .flw {
    display: flex;
    align-items: stretch;
    margin: var(--s4) 0 var(--s2);
    padding: 0;
    list-style: none;
  }
  .fl-n {
    flex: 1 1 0;
    min-width: 0;
    display: grid;
    align-content: start;
    gap: 4px;
    padding: 16px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .fl-n > b {
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    margin-top: 8px;
  }
  .n {
    color: var(--mute);
    font-weight: 500;
  }
  .fl-n > small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .fl-n .mt {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    background: var(--surface);
  }
  .fl-n.key {
    background: var(--ink);
    color: var(--bg-page);
  }
  .fl-n.key > small,
  .fl-n.key .n {
    color: color-mix(in oklch, var(--bg-page) 66%, transparent);
  }
  .fl-n.key .mt {
    background: color-mix(in oklch, var(--bg-page) 16%, transparent);
    color: var(--bg-page);
  }
  .fl-a {
    flex: none;
    align-self: center;
    width: 28px;
    height: 1.5px;
    background: var(--line);
    position: relative;
    margin: 0 4px;
  }
  .fl-a::after {
    content: "";
    position: absolute;
    right: -1px;
    top: 50%;
    width: 7px;
    height: 7px;
    border-top: 1.5px solid var(--hl3);
    border-right: 1.5px solid var(--hl3);
    transform: translateY(-50%) rotate(45deg);
  }
  @container sec (max-width: 640px) {
    .flw {
      flex-direction: column;
    }
    .fl-a {
      width: 1.5px;
      height: 20px;
      margin: 4px 0 4px 30px;
      align-self: flex-start;
    }
    .fl-a::after {
      right: auto;
      left: 50%;
      top: auto;
      bottom: -1px;
      transform: translateX(-50%) rotate(135deg);
    }
    .fl-n {
      grid-template-columns: auto minmax(0, 1fr);
      column-gap: 12px;
      align-items: center;
    }
    .fl-n > b {
      margin-top: 0;
      align-self: end;
    }
    .fl-n > small {
      grid-column: 2;
    }
    .fl-n > .mt {
      grid-row: 1 / span 2;
    }
  }
</style>
