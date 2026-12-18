<script lang="ts">
  // Steps as connected stations (E-552): left to right, top to bottom on a
  // narrow screen, numbered; the key one dark.
  import Icon from "../Icon.svelte";
  import type { IconName } from "../icons";

  let { steps, label }: { steps: { icon: IconName; title: string; note: string; key?: boolean }[]; label: string } = $props();
</script>

<ol class="flw" aria-label={label}>
  {#each steps as s, i (i)}
    {#if i}<li class="fl-a" aria-hidden="true"></li>{/if}
    <li class="fl-n" class:key={s.key}>
      <span class="mt neu"><Icon name={s.icon} /></span>
      <b><span class="n">{i + 1} · </span>{s.title}</b>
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
    background: var(--ink);
    color: var(--bg-page);
  }
  .fl-n.key small,
  .fl-n.key .n {
    color: color-mix(in oklch, var(--bg-page) 66%, transparent);
  }
  .fl-n.key .mt.neu {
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
  @container sec (max-width: 560px) {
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
  }
</style>
