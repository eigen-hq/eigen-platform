<script lang="ts">
  // Everything there is, on one screen (E-1612): on a phone it stands behind
  // "All" in the bar, as signs like the apps on its own start screen, with a
  // mark at the one that needs somebody.
  import Icon from "@cell/ui/Icon.svelte";
  import { initials } from "../lib/team";
  import { search } from "./chrome.svelte";
  import { dots as marks } from "./dots.svelte";
  import { areaOf, everything, SETTINGS, type Place, type Role } from "./nav";

  let { role, name, roleLine, dots = {} }: { role: Role; name: string; roleLine: string; dots?: Record<string, "warn" | "bad" | undefined> } = $props();
  const groups = $derived(everything(role));
  // What only its area is known to have shows at the page the area opens with.
  const dot = (p: Place) => marks.get(p.href) ?? (areaOf(p.href, role)?.href === p.href ? dots[p.href] : undefined);
</script>

<h1 class="vh">All</h1>
<div class="all">
  <button type="button" class="find" onclick={() => (search.open = true)}><Icon name="search" size={18} />An app, a place or a question</button>
  {#each groups as g (g.name)}
    <section>
      <h2>{g.name}</h2>
      <div class="ps">
        {#each g.places as p (p.href)}
          {@const d = dot(p)}
          <a href={p.href}><span class="ic"><Icon name={p.icon} size={24} />{#if d}<i class={d}></i>{/if}</span><span class="nm">{p.label}</span>{#if d}<span class="vh">{d === "bad" ? "needs you" : "the agent is working on it"}</span>{/if}</a>
        {/each}
      </div>
    </section>
  {/each}
  <a class="me" href={SETTINGS.href}><span class="fa" data-i={initials(name)}></span><span><b>{name}</b><small>{roleLine}</small></span><i aria-hidden="true">›</i></a>
</div>

<style>
  .all {
    display: grid;
    gap: var(--s5);
    max-width: 720px;
    padding: var(--s5) var(--pad) var(--s8);
  }
  .find {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 48px;
    padding: 0 16px;
    border: 0;
    border-radius: var(--r-pill);
    background: var(--surface);
    color: var(--mute);
    font: inherit;
    text-align: left;
  }
  h2 {
    margin: 0 0 var(--s3);
    font-size: var(--t-sm);
    font-weight: 600;
    color: var(--mute);
  }
  .ps {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    gap: var(--s4) var(--s1);
  }
  .ps a {
    display: grid;
    justify-items: center;
    align-content: start;
    gap: 6px;
    color: inherit;
    text-decoration: none;
    text-align: center;
  }
  .ic {
    position: relative;
    width: 56px;
    height: 56px;
    display: grid;
    place-items: center;
    border-radius: 18px;
    background: var(--surface);
    transition: transform var(--d1) var(--ease);
  }
  a:active .ic {
    transform: scale(0.94);
  }
  .ic i {
    position: absolute;
    top: -2px;
    right: -2px;
    width: 14px;
    height: 14px;
    border-radius: 50%;
    border: 3px solid var(--bg-page);
    background: var(--bad);
  }
  .ic i.warn {
    background: var(--grad);
  }
  .nm {
    max-width: 100%;
    font-size: var(--t-cap);
    font-weight: 500;
    line-height: 1.25;
    hyphens: auto;
    hyphenate-limit-chars: 10 5 4;
    overflow-wrap: break-word;
  }
  .me {
    display: grid;
    grid-template-columns: 44px minmax(0, 1fr) auto;
    gap: 12px;
    align-items: center;
    padding: 12px 16px;
    border-radius: var(--r-lg);
    background: var(--surface);
    color: inherit;
    text-decoration: none;
  }
  .me b {
    display: block;
    font-weight: 600;
  }
  .me small,
  .me > i {
    font-size: var(--t-sm);
    font-style: normal;
    color: var(--mute);
  }
  .fa {
    width: 44px;
    height: 44px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .vh {
    position: absolute;
    width: 1px;
    height: 1px;
    margin: 0;
    overflow: hidden;
    clip-path: inset(50%);
  }
  @media (max-width: 720px) {
    .all {
      padding: var(--s3) var(--s4) 0;
    }
  }
</style>
