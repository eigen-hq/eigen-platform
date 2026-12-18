<script lang="ts">
  // What stays in the cell and what leaves it: the house with what lives
  // inside, the arrow with what goes out, and where it goes.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";
  import type { IconName } from "../icons";
  import Icon from "../Icon.svelte";

  let {
    stays,
    note = "",
    arrow,
    out,
  }: {
    stays: { icon: IconName; title: string }[];
    note?: string;
    arrow?: { title: string; note: string };
    /** Where it goes, each by its logo. */
    out: { title: string; note: string; mark?: Mark }[];
  } = $props();
</script>

<div class="hs" class:alone={!out.length}>
  <div class="hs-in">
    <span class="cap2">Stays with you</span>
    <div class="hs-c">{#each stays as s, i (i)}<span><span class="mt neu"><Icon name={s.icon} /></span>{s.title}</span>{/each}</div>
    {#if note}<small>{note}</small>{/if}
  </div>
  {#if out.length && arrow}
    <div class="hs-x"><b>{arrow.title}</b><i class="fl-a" aria-hidden="true"></i><small>{arrow.note}</small></div>
    <div class="hs-out">
      {#each out as o, i (i)}<div><AppIcon title={o.title} mark={o.mark} size={36} /><span><b>{o.title}</b><small>{o.note}</small></span></div>{/each}
    </div>
  {/if}
</div>

<style>
  .hs {
    display: grid;
    grid-template-columns: minmax(0, 1.5fr) auto minmax(0, 0.7fr);
    align-items: center;
    margin-top: var(--s4);
  }
  .hs.alone {
    grid-template-columns: minmax(0, 1fr);
  }
  .hs-in {
    display: grid;
    gap: 12px;
    padding: var(--s4);
    border-radius: var(--r-lg);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .hs-c {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }
  .hs-c > span {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    height: 36px;
    padding: 0 16px 0 4px;
    border-radius: var(--r-pill);
    background: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .hs-c .mt {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--surface);
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .hs-x {
    display: grid;
    justify-items: center;
    gap: 6px;
    padding: 0 var(--s3);
    text-align: center;
    width: 200px;
  }
  .hs-x b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .fl-a {
    display: block;
    width: 100%;
    height: 1.5px;
    background: var(--ink);
    position: relative;
  }
  .fl-a::after {
    content: "";
    position: absolute;
    right: -1px;
    top: -4px;
    border: 5px solid transparent;
    border-left: 7px solid var(--ink);
    border-right: 0;
  }
  .hs-out {
    display: grid;
    gap: 14px;
    padding: var(--s4);
    border-radius: var(--r-lg);
    border: 1.5px dashed var(--hl3);
  }
  .hs-out div {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .hs-out div > span:last-child {
    display: grid;
    min-width: 0;
  }
  .hs-out b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  @container sec (max-width: 640px) {
    .hs {
      grid-template-columns: minmax(0, 1fr);
      gap: 8px;
    }
    .hs-x {
      width: auto;
    }
    .fl-a {
      width: 1.5px;
      height: 24px;
    }
    .fl-a::after {
      right: -4px;
      top: auto;
      bottom: -1px;
      border: 5px solid transparent;
      border-top: 7px solid var(--ink);
      border-bottom: 0;
    }
  }
</style>
