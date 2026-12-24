<script lang="ts">
  // What stays in the cell and what leaves it: the house with what lives
  // inside, a thread of light with what goes out, and where it goes.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../AppIcon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Icon from "@cell/ui/Icon.svelte";
  import Thread from "./Thread.svelte";

  let {
    stays,
    arrow,
    out,
  }: {
    stays: { icon: IconName; title: string }[];
    /** What goes out and is answered; sealed when the way there is encrypted. */
    arrow?: { title: string; note: string; sealed: boolean };
    /** Where it goes, each by its logo. */
    out: { title: string; mark?: Mark }[];
  } = $props();
  let w = $state(0);
</script>

<div class="hs" class:alone={!out.length} bind:clientWidth={w}>
  <div class="hs-in">
    <span class="cap2">Stays with you</span>
    <div class="hs-c">{#each stays as s, i (i)}<span><span class="mt neu"><Icon name={s.icon} /></span>{s.title}</span>{/each}</div>
  </div>
  {#if out.length && arrow}
    <div class="hs-x"><b>{arrow.title}</b><i class="way" aria-hidden="true">{#if w}<Thread down={w < 640} both dashed size={32} />{/if}{#if arrow.sealed}<span><Icon name="lock" size={14} /></span>{/if}</i><small>{arrow.note}{#if arrow.sealed}<span class="vh">, encrypted</span>{/if}</small></div>
    <div class="hs-out">
      {#each out as o, i (i)}<div><AppIcon title={o.title} mark={o.mark} size={36} /><b>{o.title}</b></div>{/each}
    </div>
  {/if}
</div>

<style>
  .hs {
    display: grid;
    grid-template-columns: minmax(0, 1.5fr) auto minmax(168px, 0.7fr);
    align-items: center;
    margin-top: var(--s4);
  }
  .hs.alone {
    grid-template-columns: minmax(0, 1fr);
  }
  .hs-in {
    display: grid;
    gap: 12px;
    padding: var(--s5);
    border-radius: var(--r-lg);
    background: var(--bg-page);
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
    background: var(--surface);
    font-size: var(--t-sm);
    font-weight: 500;
  }
  .hs-c .mt {
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--bg-page);
  }
  small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .hs-x {
    display: grid;
    justify-items: center;
    gap: 18px;
    padding: 0 var(--s3);
    text-align: center;
    width: 200px;
  }
  .hs-x b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .way {
    position: relative;
    display: flex;
    width: 100%;
    height: 8px;
  }
  /* The lock sits on the thread: nobody on the way reads along. */
  .way > span {
    position: absolute;
    left: 50%;
    top: 50%;
    width: 32px;
    height: 32px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--ink);
    color: var(--surface);
    transform: translate(-50%, -50%);
  }
  .hs-out {
    display: grid;
    gap: 14px;
    padding: var(--s3);
  }
  .hs-out div {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .hs-out b {
    min-width: 0;
    overflow-wrap: anywhere;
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
    .way {
      justify-content: center;
      height: 88px;
    }
  }
</style>
