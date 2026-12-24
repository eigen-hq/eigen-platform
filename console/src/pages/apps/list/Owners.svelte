<script lang="ts">
  // What people run for themselves (E-189, E-552): each person's face with
  // their own apps beside it; a globe on one that reaches outside.
  import type { components } from "../../../lib/api/schema";
  import { logoKeys, mark } from "../../../lib/logos";
  import { initials } from "../../../lib/team";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";

  let { apps }: { apps: components["schemas"]["OwnApps"]["apps"] } = $props();
  const people = $derived([...new Set(apps.map((a) => a.owner))].map((o) => ({ o, apps: apps.filter((a) => a.owner === o) })).sort((x, y) => y.apps.length - x.apps.length));
</script>

<ul class="own">
  {#each people as p, i (p.o)}
    <li style:--i={i}>
      <span class="who"><span class="fa" data-i={initials(p.o)}></span><b>{p.o}</b></span>
      <span class="ap">
        {#each p.apps as a (a.name)}<a href="/apps/{encodeURIComponent(a.name)}" aria-label="{a.title}, {p.o}'s own{a.reaches.length ? `. ${a.reaches.join('. ')}` : ''}" title={[a.title, ...a.reaches].join("\n")}><AppIcon title={a.title} mark={mark(logoKeys({ name: a.name, title: a.title }))} size={40} />{#if a.reaches.length}<i aria-hidden="true"><Icon name="globe" size={12} /></i>{/if}</a>{/each}
      </span>
    </li>
  {/each}
</ul>

<style>
  .own {
    list-style: none;
    margin: var(--s4) 0 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: var(--s5) var(--s5);
  }
  li {
    display: grid;
    gap: var(--s3);
  }
  .who {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
    font-size: var(--t-sm);
  }
  .who b {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .who .fa {
    width: 32px;
    height: 32px;
    margin: 0;
    flex: none;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--tint2);
    font-weight: 600;
    text-transform: uppercase;
    font-size: var(--t-mark);
  }
  .ap {
    display: flex;
    flex-wrap: wrap;
    gap: 12px;
  }
  .ap a {
    position: relative;
    display: inline-flex;
    transition: transform var(--d2) var(--ease);
  }
  .ap a:hover {
    transform: translateY(-3px);
  }
  .ap i {
    position: absolute;
    right: -6px;
    bottom: -6px;
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border-radius: 50%;
    background: var(--bg-page);
    color: var(--ink);
    box-shadow: 0 0 0 2px var(--surface);
  }
  /* Narrow: one line per person, the apps at its end. */
  @container sec (max-width: 420px) {
    .own {
      grid-template-columns: minmax(0, 1fr);
      gap: var(--s4);
    }
    li {
      grid-template-columns: minmax(0, 1fr) auto;
      align-items: center;
    }
    .ap {
      justify-content: flex-end;
    }
  }
  @media (prefers-reduced-motion: no-preference) {
    .ap a {
      animation: pop 0.4s calc(0.15s + var(--i) * 90ms) var(--ease) backwards;
    }
  }
</style>
