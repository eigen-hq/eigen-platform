<script lang="ts">
  // The doors for laptops, servers and tools (E-371, E-587): each shut until
  // it is opened for one; light falls through an open one. Beside them the apps whose ports or extra names
  // let devices in without a sign-in (ported).
  import { api, must } from "../../lib/api/client";
  import type { Mark } from "../../lib/logos";
  import { plural } from "../../lib/text";
  import Failure from "../../lib/ui/Failure.svelte";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";

  type Door = { key: string; title: string; icon?: IconName; mark?: Mark; note: string; open: boolean; /** Lets in without a sign-in. */ warn?: boolean; href?: string };
  let { admin, ported, onapp }: { admin: boolean; ported: { name: string; title: string; mark?: Mark; doors: number }[]; onapp: (name: string) => void } = $props();

  let ways = $state<Door[]>([]);
  let failed = $state<unknown>();
  const way = (w: { title: string; icon: IconName; n: number; unit: string; many?: string; href: string }): Door => ({ key: w.title, title: w.title, icon: w.icon, note: w.n ? plural(w.n, w.unit, w.many) : "shut", open: w.n > 0, href: w.href });
  async function load() {
    failed = undefined;
    try {
      const [s, k, m, c] = await Promise.all([api.GET("/v0/sso-clients"), api.GET("/v0/models/keys"), api.GET("/v0/mailboxes"), api.GET("/v0/databases/clients")]);
      ways = [
        way({ title: "Sign-in", icon: "key", n: must(s).length, unit: "service", href: "/access" }),
        way({ title: "Models", icon: "spark", n: must(k).length, unit: "key", href: "/ai" }),
        way({ title: "Mail", icon: "mail", n: must(m).mailboxes.length, unit: "mailbox", many: "mailboxes", href: "/mail" }),
        way({ title: "Databases", icon: "db", n: must(c).length, unit: "login", href: "/databases" }),
      ];
    } catch (e) {
      failed = e;
    }
  }
  $effect(() => {
    if (admin) load();
  });
  const all = $derived<Door[]>([...ported.map((a) => ({ key: `app:${a.name}`, title: a.title, mark: a.mark, note: plural(a.doors, "port"), open: true, warn: true })), ...ways]);
</script>

{#snippet door(d: Door, i: number)}
  <span class="f" class:open={d.open} class:warn={d.warn} style:--j={i}><i class="leaf"></i><span class="lo">{#if d.icon}<Icon name={d.icon} size={18} />{:else}<AppIcon title={d.title} mark={d.mark} size={28} />{/if}</span></span>
  <b>{d.title}</b><small>{d.note}</small>
{/snippet}

<div class="ds">
  {#each all as d, i (d.key)}
    {#if d.href}<a href={d.href}>{@render door(d, i)}</a>{:else}<button type="button" onclick={() => onapp(d.key.slice(4))}>{@render door(d, i)}</button>{/if}
  {/each}
</div>
{#if failed}<Failure error={failed} doing="reading what connects from outside" onretry={load} />{/if}

<style>
  .ds {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(5.25rem, 1fr));
    gap: var(--s3) 4px;
    margin-top: var(--s3);
  }
  .ds > * {
    display: grid;
    justify-items: center;
    gap: 2px;
    min-width: 0;
    padding: 8px 4px;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: var(--ink);
    font: inherit;
    text-decoration: none;
    cursor: pointer;
  }
  .ds > *:hover {
    background: var(--tint2);
  }
  /* A frame with its leaf: shut it fills the frame, open it stands ajar. */
  .f {
    position: relative;
    width: 46px;
    height: 64px;
    margin-bottom: 6px;
    border-radius: 6px 6px 0 0;
    background: var(--bg-page);
    perspective: 160px;
  }
  .f.open {
    --l: var(--ink);
    background: radial-gradient(120% 90% at 60% 100%, color-mix(in oklch, var(--l) 62%, transparent), transparent 78%), var(--bg-page);
    box-shadow: 0 8px 22px -6px color-mix(in oklch, var(--l) 50%, transparent);
  }
  :global(:root[data-lv]) .f.open {
    --l: var(--g2);
  }
  :global(:root) .f.open.warn {
    --l: var(--warn);
  }
  .leaf {
    position: absolute;
    inset: 4px 4px 2px;
    border-radius: 3px 3px 0 0;
    background: var(--tint2);
    transform-origin: left;
  }
  .leaf::after {
    content: "";
    position: absolute;
    right: 4px;
    top: 54%;
    width: 4px;
    height: 4px;
    border-radius: 50%;
    background: var(--mute);
  }
  .open .leaf {
    background: var(--hl3);
    transform: rotateY(-68deg);
  }
  .lo {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    color: var(--mute);
  }
  .open .lo {
    color: var(--ink);
    padding-left: 8px;
  }
  b {
    max-width: 100%;
    font-size: var(--t-cap);
    font-weight: 600;
    text-align: center;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    overflow: hidden;
    overflow-wrap: anywhere;
  }
  small {
    font-size: var(--t-micro);
    color: var(--mute);
  }
  @media (prefers-reduced-motion: no-preference) {
    .open .leaf {
      animation: swing 0.7s calc(0.2s + var(--j) * 60ms) var(--ease) backwards;
    }
    @keyframes swing {
      from {
        transform: rotateY(0);
      }
    }
  }
</style>
