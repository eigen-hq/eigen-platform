<script lang="ts">
  // What an export is (E-507), as it travels: all apps, the people and the
  // settings into one box of open files, and the box out of the door. The
  // box fills while an export is written.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";

  let { apps, says, note, done, ready }: { apps: { title: string; mark?: Mark }[]; says: string; note: string; /** How much of it is written, 0 to 1, while it is. */ done?: number; ready: boolean } = $props();
</script>

<div class="al" role="img" aria-label="Every app's data, the people and the settings, {says.toLowerCase()}{note ? `, ${note}` : ''}, for another cell or any other tool">
  <span class="all">
    {#each apps.slice(0, 9) as a, i (a.title)}<span style:--i={i}><AppIcon title={a.title} mark={a.mark} size={28} /></span>{/each}
    {#if apps.length > 9}<em>+{apps.length - 9}</em>{/if}
    <span class="s" style:--i={9}><Icon name="team" size={15} /></span><span class="s" style:--i={10}><Icon name="sliders" size={15} /></span>
  </span>
  <i class="ln" class:go={done !== undefined}></i>
  <span class="box" class:ready class:on={done !== undefined}>
    {#if done !== undefined}<u style:height="{Math.round(done * 100)}%"></u>{/if}
    <Icon name="files" size={26} /><b>{says}</b>{#if note}<small>{note}</small>{/if}
  </span>
  <i class="ln" class:dim={!ready}></i>
  <span class="to" class:dim={!ready}><span><Icon name="server" size={18} /></span><span><Icon name="desktop" size={18} /></span><b>Wherever you like</b></span>
</div>

<style>
  .al {
    display: grid;
    grid-template-columns: minmax(0, 1.2fr) minmax(24px, 0.5fr) auto minmax(24px, 0.5fr) auto;
    align-items: center;
    gap: 10px;
    margin: var(--s4) 0;
  }
  .all {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px;
  }
  .all > span {
    display: grid;
  }
  .s {
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 8px;
    background: var(--bg-page);
  }
  em {
    font: 600 var(--t-cap) var(--font);
    color: var(--mute);
  }
  .ln {
    position: relative;
    border-top: 1.5px solid var(--ink);
    transform-origin: 0 50%;
  }
  .ln::after {
    content: "";
    position: absolute;
    right: 0;
    top: -5px;
    width: 7px;
    height: 7px;
    border: solid var(--ink);
    border-width: 1.5px 1.5px 0 0;
    rotate: 45deg;
  }
  .ln.dim {
    border-top: 1.5px dashed var(--hl3);
  }
  .ln.dim::after {
    border-color: var(--mute);
  }
  .box {
    position: relative;
    display: grid;
    justify-items: center;
    gap: 2px;
    min-width: 132px;
    padding: var(--s4);
    border: 1.5px dashed var(--hl3);
    border-radius: var(--r-lg);
    overflow: hidden;
    text-align: center;
  }
  .box.ready,
  .box.on {
    border: 1.5px solid var(--ink);
  }
  .box > * {
    position: relative;
  }
  .box u {
    position: absolute;
    inset: auto 0 0;
    background: var(--hl);
    transition: height var(--d3) var(--ease);
  }
  .box b,
  .to b {
    margin-top: 6px;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .box small {
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .to {
    display: grid;
    grid-template-columns: auto auto;
    justify-content: center;
    justify-items: center;
    gap: 6px;
  }
  .to > span {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .to b {
    grid-column: 1 / -1;
    margin: 0;
  }
  .to.dim {
    color: var(--t2);
  }
  @media (prefers-reduced-motion: no-preference) {
    .all > span {
      animation: pop 0.35s calc(var(--i) * 30ms) var(--ease) backwards;
    }
    .ln {
      animation: growx 0.5s 0.3s var(--ease) backwards;
    }
  }
  @container sec (max-width: 640px) {
    .al {
      grid-template-columns: minmax(0, 1fr);
      justify-items: center;
    }
    .all {
      justify-content: center;
    }
    .ln {
      width: 22px;
      transform-origin: 50% 50%;
      rotate: 90deg;
      margin: 8px 0;
    }
  }
</style>
