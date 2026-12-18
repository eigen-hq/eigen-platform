<script lang="ts">
  // What an app comes with, as one picture (E-577): the people on the left,
  // through the door they sign in at, to the app under its own address; on
  // the right what it keeps, each thing with its size, and the copy of it
  // every night.
  import type { components } from "../../../lib/api/schema";
  import { mark, type Mark as M } from "../../../lib/logos";
  import { initials } from "../../../lib/team";
  import { quantity } from "../../../lib/text";
  import Mark from "../../../lib/ui/Mark.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";

  type S = components["schemas"];
  let { e, logo, people, groups, cell }: { e: S["CatalogEntry"]; logo?: M; people: S["User"][]; /** Who may open it; empty: everyone. */ groups: string[]; cell: string } = $props();

  const who = $derived(people.filter((u) => u.active && !u.machine && (!groups.length || u.groups.some((g) => groups.includes(g)))));
  const ENGINE = { postgres: "PostgreSQL", mariadb: "MariaDB", mysql: "MySQL" };
  const keeps = $derived(
    [
      e.database && { icon: "db" as IconName, mark: mark([e.database === "postgres" ? "postgresql" : e.database]), name: "Database", size: ENGINE[e.database] },
      e.storage && { icon: "files" as IconName, name: "Files", size: quantity(e.storage) },
      e.bucket && { icon: "cloud" as IconName, name: "Uploads", size: "grows" },
      e.knowledge && { icon: "know" as IconName, name: "Knowledge", size: "searchable" },
    ].filter((x) => !!x),
  );
  const devices = $derived([...new Set(e.downloads.map((d) => d.platform))]);
</script>

<div class="kit" role="img" aria-label="{e.perPerson ? 'Each person gets their own' : groups.length ? `${groups.join(', ')} may open it` : 'Everyone may open it'}, {e.auth === 'none' ? 'without signing in' : 'with their account'}, at {e.subdomain}.{cell}.{keeps.length ? ` It keeps: ${keeps.map((k) => `${k.name} ${k.size}`).join(', ')}, copied every night.` : ''}">
  <div class="side">
    <span class="fs">{#each who.slice(0, 5) as u, i (u.username)}<span class="fa" style:--j={i}>{initials(u.name || u.username)}</span>{/each}{#if who.length > 5}<em>+{who.length - 5}</em>{/if}</span>
    <b>{e.perPerson ? "One each" : groups.length ? groups.join(", ") : "Everyone"}</b>
  </div>
  <span class="ln"><i class:open={e.auth === "none"}><Icon name={e.auth === "none" ? "globe" : "lock"} size={14} /></i></span>
  <div class="mid">
    <AppIcon title={e.title} mark={logo} size={76} />
    <b class="ad">{e.subdomain}.{cell}</b>
    {#if devices.length}<span class="dv">{#if devices.includes("desktop")}<Icon name="desktop" size={15} />{/if}{#if devices.some((d) => d !== "desktop")}<Icon name="phone" size={15} />{/if}</span>{/if}
  </div>
  {#if keeps.length}
    <span class="ln"></span>
    <div class="keep">
      {#each keeps as k, i (k.name)}<span class="k" style:--j={i}>{#if k.mark}<Mark mark={k.mark} size={16} />{:else}<Icon name={k.icon} size={16} />{/if}<b>{k.name}</b><small>{k.size}</small></span>{/each}
      <span class="nt"><Icon name="moon" size={13} />Copied every night</span>
    </div>
  {/if}
</div>

<style>
  .kit {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 0;
    padding: var(--s8) var(--s4);
    border-radius: var(--r-md);
    background: var(--bg-page);
  }
  .side,
  .mid {
    display: grid;
    justify-items: center;
    gap: 10px;
    text-align: center;
  }
  .side b,
  .k b {
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .side .fa {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    margin: 0 0 0 -5px;
    border-radius: 50%;
    background: color-mix(in oklch, var(--ink) 14%, var(--bg-page));
    box-shadow: 0 0 0 2px var(--bg-page);
    font-size: var(--t-mark);
    font-weight: 600;
  }
  .side .fa:first-child {
    margin-left: 0;
  }
  .fs {
    display: flex;
    align-items: center;
  }
  .fs em {
    margin-left: 6px;
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  .ln {
    position: relative;
    flex: 1 0 52px;
    max-width: 110px;
    height: 1.5px;
    margin: 0 10px 34px;
    background: var(--ink);
    transform-origin: 0 50%;
  }
  .ln i {
    position: absolute;
    left: 50%;
    top: 50%;
    display: grid;
    place-items: center;
    width: 30px;
    height: 30px;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    transform: translate(-50%, -50%);
  }
  .ln i.open {
    background: var(--warn);
    color: var(--ink);
  }
  .ad {
    max-width: 100%;
    font-size: var(--t-cap);
    font-weight: 500;
    color: var(--mute);
    overflow-wrap: anywhere;
  }
  .dv {
    display: flex;
    gap: 8px;
    color: var(--mute);
  }
  .keep {
    display: grid;
    gap: 6px;
  }
  .k {
    display: grid;
    grid-template-columns: 18px auto 1fr;
    align-items: center;
    gap: 8px;
    padding: 7px 12px;
    border-radius: var(--r-sm);
    background: var(--surface);
  }
  .k small {
    font-size: var(--t-cap);
    color: var(--mute);
    text-align: right;
  }
  .nt {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 4px 12px 0;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  @media (prefers-reduced-motion: no-preference) {
    .side .fa,
    .k {
      animation: pop 0.4s calc(0.1s + var(--j) * 60ms) var(--ease) backwards;
    }
    .ln {
      animation: growx 0.5s 0.25s var(--ease) backwards;
    }
  }
  @container sheet (max-width: 560px) {
    .kit {
      flex-direction: column;
      gap: 10px;
    }
    .ln {
      flex: none;
      width: 1.5px;
      height: 34px;
      margin: 0;
    }
  }
  @media (max-width: 560px) {
    .kit {
      flex-direction: column;
      gap: 10px;
    }
    .ln {
      flex: none;
      width: 1.5px;
      height: 34px;
      margin: 0;
    }
  }
</style>
