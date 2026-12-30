<script lang="ts">
  // How data is kept, as it is (E-1833): it comes in encrypted, each app
  // stands behind its own wall, and what leaves for a backup is locked.
  import type { Mark } from "../../lib/logos";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import Thread from "../../ds/viz/Thread.svelte";

  let { apps: all }: { apps: { title: string; mark?: Mark }[] } = $props();
  // One of each kind says it; the same logo twice says nothing more.
  const apps = $derived([...new Map(all.map((a) => [a.mark ? JSON.stringify(a.mark) : a.title, a])).values()].slice(0, 6));
</script>

{#snippet way()}<span class="way" aria-hidden="true"><Thread /><i><Icon name="lock" size={14} /></i></span>{/snippet}
<div class="kept">
  <span class="end"><i><Icon name="team" size={20} /></i><b>Your team</b></span>
  {@render way()}
  <span class="end"><span class="cell" aria-hidden="true">{#each apps as a, i (i)}<span><AppIcon title={a.title} mark={a.mark} size={24} /></span>{/each}</span><b>Your apps</b></span>
  {@render way()}
  <span class="end"><i><Icon name="backup" size={20} /></i><b>Backups</b></span>
</div>

<style>
  .kept {
    display: grid;
    grid-template-columns: 80px minmax(28px, 1fr) auto minmax(28px, 1fr) 80px;
    align-items: center;
    gap: 8px;
    padding: var(--s5) var(--s4) var(--s4);
    border-radius: var(--r-lg);
    background: var(--bg-page);
  }
  .end {
    display: grid;
    grid-template-rows: 88px auto;
    place-items: center;
    gap: 8px;
  }
  b {
    white-space: nowrap;
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .end > i {
    display: grid;
    place-items: center;
    width: 48px;
    height: 48px;
    border-radius: 50%;
    background: var(--raised);
  }
  .cell {
    display: grid;
    grid-template-columns: repeat(3, auto);
    gap: 4px;
  }
  .cell > span {
    display: grid;
    place-items: center;
    width: 40px;
    height: 40px;
    border-radius: 12px;
    background: var(--raised);
    box-shadow: inset 0 0 0 1.5px color-mix(in oklab, var(--ok) 55%, transparent);
  }
  .way {
    position: relative;
    margin-bottom: 28px;
  }
  .way > i {
    position: absolute;
    top: 50%;
    left: 50%;
    display: grid;
    place-items: center;
    width: 28px;
    height: 28px;
    border-radius: 50%;
    background: var(--ok);
    color: var(--bg-page);
    translate: -50% -50%;
  }
  @media (max-width: 720px) {
    .kept {
      gap: 4px;
      padding-inline: var(--s3);
    }
    .cell > span {
      width: 34px;
      height: 34px;
      border-radius: 10px;
    }
  }
</style>
