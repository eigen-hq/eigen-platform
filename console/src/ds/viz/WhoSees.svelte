<script lang="ts">
  // Who sees what after signing in (E-552): each role with its faces, an
  // arrow, and what lies in front of them.
  import Icon from "../Icon.svelte";
  import type { IconName } from "../icons";

  let { rows }: { rows: { who: string; faces: { initials: string; name: string }[]; icon: IconName; sees: string; note: string }[] } = $props();
</script>

<div class="see">
  {#each rows as r (r.who)}
    <div class="see-r">
      <span class="see-w">
        <span class="fs">{#each r.faces.slice(0, 5) as f, i (i)}<span class="fa" title={f.name}>{f.initials}</span>{/each}{#if r.faces.length > 5}<em>+{r.faces.length - 5}</em>{/if}</span>
        <b>{r.who}</b>
      </span>
      <i class="fl-a" aria-hidden="true"></i>
      <span class="see-t">
        <span class="ic"><Icon name={r.icon} size={17} /></span>
        <span class="nm">{r.sees}<small>{r.note}</small></span>
      </span>
    </div>
  {/each}
</div>

<style>
  .see {
    display: grid;
    gap: var(--s2);
    margin-top: var(--s3);
  }
  .see-r {
    display: grid;
    grid-template-columns: minmax(0, 0.9fr) auto minmax(0, 1.2fr);
    align-items: center;
    gap: 4px;
    padding: 12px;
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .see-w {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    font-size: var(--t-sm);
  }
  .see-w b {
    font-weight: 600;
    white-space: nowrap;
  }
  .fs {
    display: flex;
    align-items: center;
    flex: none;
  }
  .fa {
    width: 24px;
    height: 24px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    font-size: var(--t-mark);
    font-weight: 600;
    background: var(--surface);
    box-shadow: 0 0 0 2px var(--bg-page);
  }
  .fa + .fa {
    margin-left: -4px;
  }
  .fs em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
    margin-left: 4px;
  }
  .see-t {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    font-size: var(--t-sm);
  }
  .nm {
    font-weight: 600;
    min-width: 0;
  }
  .nm small {
    display: block;
    font-weight: 400;
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
  }
  .ic {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    background: var(--surface);
    display: grid;
    place-items: center;
    flex: none;
  }
  .fl-a {
    flex: none;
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
  @container sec (max-width: 480px) {
    .see-r {
      grid-template-columns: minmax(0, 1fr);
      gap: 8px;
    }
    .fl-a {
      display: none;
    }
  }
</style>
