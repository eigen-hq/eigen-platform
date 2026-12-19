<script lang="ts">
  // One way on out of a decision: its picture, its name, what it means in a
  // few words, and the tap that takes it. The recommended one is dark.
  import Icon from "../../ds/Icon.svelte";
  import type { IconName } from "../../ds/icons";

  let { icon, title, note = "", risk, pick = false, go, disabled = false, href, onclick }: { icon: IconName; title: string; note?: string; /** How much can go wrong. */ risk?: string; pick?: boolean; /** The button's words. */ go: string; disabled?: boolean; href?: string; onclick?: () => void } = $props();
</script>

<div class="ch2" class:pick>
  <span class="ci"><Icon name={icon} size={20} /></span>
  {#if pick}<em>My pick</em>{/if}
  <b>{title}</b>
  {#if note}<small title={note}>{note}</small>{/if}
  {#if risk}<span class="rk" aria-label="Risk {risk}">{#each ["low", "medium", "high"] as r, i (r)}<i class:on={i <= ["low", "medium", "high"].indexOf(risk)}></i>{/each}{risk} risk</span>{/if}
  {#if href}<a class="b" {href}>{go}</a>{:else}<button type="button" class="b" {disabled} {onclick}>{go}</button>{/if}
</div>

<style>
  .ch2 {
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
    padding: var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
    min-width: 0;
  }
  .pick {
    background: var(--ink);
    color: var(--bg-page);
  }
  .ci {
    margin-bottom: var(--s2);
  }
  em {
    position: absolute;
    top: var(--s4);
    right: var(--s4);
    font-style: normal;
    font-size: var(--t-cap);
    font-weight: 600;
    opacity: 0.7;
  }
  b {
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    overflow-wrap: anywhere;
  }
  small {
    margin-bottom: var(--s3);
    font-size: var(--t-cap);
    line-height: 1.4;
    color: var(--mute);
    text-wrap: pretty;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 4;
    line-clamp: 4;
    overflow: hidden;
  }
  .rk {
    display: flex;
    align-items: center;
    gap: 3px;
    margin-bottom: var(--s3);
    font-size: var(--t-cap);
    font-weight: 600;
  }
  .rk i {
    width: 14px;
    height: 5px;
    border-radius: 2px;
    background: currentColor;
    opacity: 0.2;
  }
  .rk i.on {
    opacity: 1;
  }
  .rk i:last-of-type {
    margin-right: 5px;
  }
  .pick small {
    color: color-mix(in oklch, var(--bg-page) 72%, transparent);
  }
  .b {
    height: 32px;
    padding: 0 14px;
    margin-top: auto;
    text-decoration: none;
  }
  .ch2:not(.pick) .b {
    background: var(--tint2);
  }
  .pick .b {
    background: var(--bg-page);
    color: var(--ink);
  }
  .b:disabled {
    opacity: 0.5;
    cursor: default;
  }
</style>
