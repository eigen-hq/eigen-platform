<script lang="ts">
  // What an export is (E-507, E-587), as it travels: all apps, the people
  // and the settings into one box of open files, and the box out of the
  // door. Light runs in while an export is written, and out once it is
  // ready; the box fills meanwhile.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Wires from "../../ds/viz/Wires.svelte";

  let {
    apps,
    says,
    note,
    done,
    ready,
    to = { icons: ["server", "desktop"], label: "Wherever you like" },
  }: { apps: { title: string; mark?: Mark }[]; says: string; note: string; /** How much of it is written, 0 to 1, while it is. */ done?: number; ready: boolean; /** Where it goes. */ to?: { icons: IconName[]; label: string } } = $props();
</script>

<div class="al" role="img" aria-label="Every app's data, the people and the settings, {says.toLowerCase()}{note ? `, ${note}` : ''}, to {to.label.toLowerCase()}">
  <Wires wires={[{ from: "all", to: "box", state: done !== undefined || ready ? "works" : "rest" }, { from: "box", to: "to", state: ready ? "works" : "rest", dashed: !ready }]} />
  <span class="all" data-at="all">
    {#each apps.slice(0, 9) as a, i (a.title)}<span style:--i={i}><AppIcon title={a.title} mark={a.mark} size={28} /></span>{/each}
    {#if apps.length > 9}<em>+{apps.length - 9}</em>{/if}
    <span class="s" style:--i={9}><Icon name="team" size={15} /></span><span class="s" style:--i={10}><Icon name="sliders" size={15} /></span>
  </span>
  <span class="box" data-at="box">
    {#if done !== undefined}<u style:height="{Math.round(done * 100)}%"></u>{/if}
    <Icon name="files" size={26} /><b>{says}</b>{#if note}<small>{note}</small>{/if}
  </span>
  <span class="to" data-at="to" class:dim={!ready} class:one={to.icons.length === 1}>{#each to.icons as i (i)}<span><Icon name={i} size={18} /></span>{/each}<b>{to.label}</b></span>
</div>

<style>
  .al {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, auto) auto auto;
    align-items: center;
    justify-content: space-between;
    gap: 36px clamp(48px, 14cqw, 170px);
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
  .box {
    position: relative;
    display: grid;
    justify-items: center;
    gap: 2px;
    min-width: 132px;
    padding: var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
    overflow: hidden;
    text-align: center;
  }
  .box > * {
    position: relative;
  }
  .box u {
    position: absolute;
    inset: auto 0 0;
    background: color-mix(in oklch, var(--g2) 35%, transparent);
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
  .to.one {
    grid-template-columns: auto;
  }
  .to.dim {
    color: var(--t2);
  }
  @media (prefers-reduced-motion: no-preference) {
    .all > span {
      animation: pop 0.35s calc(var(--i) * 30ms) var(--ease) backwards;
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
  }
  /* A phone (E-592): from top to bottom, the apps over the box over where it goes. */
  @media (max-width: 640px) {
    .al {
      grid-template-columns: minmax(0, 1fr);
      justify-items: center;
      gap: 28px;
    }
    .all {
      justify-content: center;
    }
  }
</style>
