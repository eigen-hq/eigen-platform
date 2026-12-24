<script lang="ts">
  // The way mail takes between the house and the world, out and in, with
  // what other mail servers check on it as stops (E-587): light runs through
  // it as far as all is well; from a stop with a problem on it is orange and
  // still. Pressing a stop opens what it is about.
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import Chain from "./Chain.svelte";

  export type Station = { key: string; label: string; icon: IconName; tone: "ok" | "warn" | "neutral" };
  let { out, inn, selected = $bindable() }: { out: Station[]; inn: Station[]; selected?: string } = $props();
  let w = $state(0);
</script>

{#snippet lane(list: Station[], dir: "out" | "in")}
  {@const stop = list.findIndex((s) => s.tone === "warn")}
  <div class="lane" role="group" aria-label={dir === "out" ? "Mail that goes out" : "Mail that comes in"}>
    <span class="th"><Chain gap={w < 560 ? 22 : 28} links={Array.from({ length: list.length + 1 }, (_, i) => (stop >= 0 && i > stop ? "warn" : "works"))} /></span>
    <span class="end"><i><Icon name={dir === "out" ? "home" : "globe"} size={18} /></i></span>
    {#each list as s (s.key)}
      <button type="button" class={s.tone} class:on={selected === s.key} aria-pressed={selected === s.key} aria-label="{s.label}: {s.tone === 'ok' ? 'fine' : s.tone === 'warn' ? 'needs a look' : 'not checked'}" onclick={() => (selected = s.key)}>
        <i><Icon name={s.icon} size={18} />{#if s.tone === "warn"}<em>!</em>{:else if s.tone === "ok"}<em class="y"><Icon name="check" size={10} /></em>{/if}</i>
        <b>{s.label}</b>
      </button>
    {/each}
    <span class="end"><i><Icon name={dir === "out" ? "globe" : "home"} size={18} /></i></span>
  </div>
{/snippet}

<div class="mw" bind:clientWidth={w}>
  {#if out.length}{@render lane(out, "out")}{/if}
  {#if inn.length}{@render lane(inn, "in")}{/if}
</div>

<style>
  .mw {
    --o: 44px;
    display: grid;
    gap: var(--s5);
    margin: var(--s5) 0 var(--s4);
  }
  .lane {
    position: relative;
    display: flex;
    align-items: start;
    justify-content: space-between;
  }
  .th {
    position: absolute;
    inset: -12px calc(var(--o) / 2) auto;
    height: calc(var(--o) + 24px);
  }
  .end i,
  button i {
    position: relative;
    display: grid;
    place-items: center;
    width: var(--o);
    height: var(--o);
    border-radius: 50%;
    background: var(--bg-page);
    font-style: normal;
  }
  .end i {
    background: var(--tint2);
  }
  button {
    position: relative;
    display: grid;
    justify-items: center;
    gap: 8px;
    width: 84px;
    margin: 0 calc((var(--o) - 84px) / 2);
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    cursor: pointer;
  }
  button i {
    transition: box-shadow var(--d1) var(--ease);
  }
  button:hover i {
    box-shadow: 0 0 0 4px var(--tint2);
  }
  button.on i {
    box-shadow: 0 0 0 2px var(--surface), 0 0 0 4px var(--ink);
  }
  button.warn i {
    background: color-mix(in oklab, var(--warn) 18%, var(--bg-page));
    box-shadow: 0 0 22px color-mix(in oklch, var(--warn) 32%, transparent);
  }
  button.warn.on i {
    box-shadow: 0 0 0 2px var(--surface), 0 0 0 4px var(--warn), 0 0 26px color-mix(in oklch, var(--warn) 45%, transparent);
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
  @container sec (max-width: 560px) {
    .mw {
      --o: 36px;
    }
    button {
      width: 70px;
      margin: 0 calc((var(--o) - 70px) / 2);
    }
  }
</style>
