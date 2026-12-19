<script lang="ts">
  // The way mail takes between the house and the world, out and in, with
  // what other mail servers check on it as stations. One that fails breaks
  // the line behind it. Pressing a station opens what it is about.
  import Icon from "../Icon.svelte";
  import type { IconName } from "../icons";

  export type Station = { key: string; label: string; icon: IconName; tone: "ok" | "warn" | "neutral" };
  let { out, inn, selected = $bindable() }: { out: Station[]; inn: Station[]; selected?: string } = $props();
</script>

{#snippet lane(list: Station[], dir: "out" | "in")}
  {@const stop = list.findIndex((s) => s.tone === "warn")}
  <div class="lane {dir}" role="group" aria-label={dir === "out" ? "Mail that goes out" : "Mail that comes in"}>
    <span class="end"><i><Icon name={dir === "out" ? "home" : "globe"} size={18} /></i></span>
    {#each list as s, i (s.key)}
      <i class="ln" class:off={stop >= 0 && i > stop} style:--j={i} aria-hidden="true"></i>
      <button type="button" class={s.tone} class:on={selected === s.key} aria-pressed={selected === s.key} aria-label="{s.label}: {s.tone === 'ok' ? 'fine' : s.tone === 'warn' ? 'needs a look' : 'not checked'}" onclick={() => (selected = s.key)}>
        <i><Icon name={s.icon} size={18} />{#if s.tone === "warn"}<em>!</em>{:else if s.tone === "ok"}<em class="y"><Icon name="check" size={10} /></em>{/if}</i>
        <b>{s.label}</b>
      </button>
    {/each}
    <i class="ln last" class:off={stop >= 0} style:--j={list.length} aria-hidden="true"></i>
    <span class="end"><i><Icon name={dir === "out" ? "globe" : "home"} size={18} /></i></span>
  </div>
{/snippet}

<div class="mw">
  {#if out.length}{@render lane(out, "out")}{/if}
  {#if inn.length}{@render lane(inn, "in")}{/if}
</div>

<style>
  .mw {
    display: grid;
    gap: var(--s5);
    margin: var(--s5) 0 var(--s4);
  }
  .lane {
    display: flex;
    align-items: start;
  }
  .end i,
  button i {
    position: relative;
    display: grid;
    place-items: center;
    width: 44px;
    height: 44px;
    border-radius: 50%;
    font-style: normal;
  }
  .end i {
    background: var(--ink);
    color: var(--bg-page);
  }
  button {
    display: grid;
    justify-items: center;
    gap: 8px;
    width: 84px;
    margin: 0 -14px;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  button i {
    background: var(--bg-page);
    transition: box-shadow var(--d1) var(--ease);
  }
  button.on i {
    box-shadow: 0 0 0 2px var(--surface), 0 0 0 4px var(--ink);
  }
  button.warn i {
    box-shadow: inset 0 0 0 2px var(--warn);
  }
  button.warn.on i {
    box-shadow: inset 0 0 0 2px var(--warn), 0 0 0 2px var(--surface), 0 0 0 4px var(--warn);
  }
  button.neutral i {
    color: var(--mute);
  }
  button b {
    font-size: var(--t-cap);
    font-weight: 500;
    text-align: center;
  }
  button.warn b {
    font-weight: 600;
  }
  em {
    position: absolute;
    right: -3px;
    top: -3px;
    display: grid;
    place-items: center;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    background: var(--warn);
    color: #000;
    font-size: var(--t-micro);
    font-style: normal;
    font-weight: 700;
    box-shadow: 0 0 0 2px var(--surface);
  }
  em.y {
    background: var(--ink);
    color: var(--bg-page);
  }
  .ln {
    flex: 1 1 12px;
    position: relative;
    height: 2px;
    margin: 21px 6px 0;
    background: var(--ink);
    transform-origin: left;
  }
  .ln.off {
    background: repeating-linear-gradient(90deg, var(--warn) 0 6px, transparent 6px 12px);
  }
  .last::after {
    content: "";
    position: absolute;
    right: -2px;
    top: -4px;
    border: 5px solid transparent;
    border-left: 8px solid var(--ink);
    border-right: 0;
  }
  .last.off::after {
    border-left-color: var(--warn);
  }
  @media (prefers-reduced-motion: no-preference) {
    .ln {
      animation: growx 0.4s calc(0.1s + var(--j) * 120ms) var(--ease) backwards;
    }
  }
  @container sec (max-width: 560px) {
    button {
      width: 70px;
      margin: 0 -14px;
    }
    .end i,
    button i {
      width: 36px;
      height: 36px;
    }
    .ln {
      margin: 17px 3px 0;
    }
  }
</style>
