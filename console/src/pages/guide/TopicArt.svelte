<script lang="ts" module>
  import { api, must } from "../../lib/api/client";
  import { mark, type Mark } from "../../lib/logos";

  // The person's own apps on the topic about apps; read once, and without
  // them it shows blank tiles.
  let apps: Promise<{ title: string; mark?: Mark }[]> | null = null;
  const own = () =>
    (apps ??= api
      .GET("/v0/me/apps")
      .then(must)
      .then((l) => l.map((a) => ({ title: a.title, mark: mark([a.name, a.title]) })))
      .catch((e: unknown) => {
        console.warn("the guide shows its picture without your apps", e);
        apps = null;
        return [];
      }));
</script>

<script lang="ts">
  // What a topic of the guide is about, as one small picture in black and
  // white: the same on its card and on each of its pages.
  import { clients } from "../../lib/clients";
  import AppIcon from "../../ds/AppIcon.svelte";
  import Icon from "../../ds/Icon.svelte";
  import Mascot from "../../ds/Mascot.svelte";

  let { area, done }: { area: string; /** The steps of the start path this cell has done. */ done?: boolean[] } = $props();
  const steps = $derived(done?.length ? done : [true, true, true, false, false]);
  let tiles = $state<{ title: string; mark?: Mark }[]>([]);
  $effect(() => {
    if (area === "Apps") own().then((l) => (tiles = l.filter((a) => a.mark).slice(0, 4)));
  });
  const domain = location.hostname.replace(/^console\./, "");
  const models = clients.filter((c) => c.kind === "chat").slice(0, 3);
</script>

<div class="art" aria-hidden="true">
  {#if area === "Get started"}
    <div class="track">{#each steps as ok, i (i)}<i class:ok>{#if ok}<Icon name="check" size={13} />{/if}</i>{/each}</div>
  {:else if area === "How it works"}
    <div class="house"><span><Icon name="team" size={15} /></span><span><Icon name="apps" size={15} /></span><span><Mascot mood="neutral" size={17} /></span><span><Icon name="backup" size={15} /></span></div>
  {:else if area === "People and sign-in"}
    <div class="faces">{#each [0, 1, 2, 3] as i (i)}<span style:--i={i}><Icon name="user" size={18} /></span>{/each}<em><Icon name="key" size={14} /></em></div>
  {:else if area === "Apps"}
    <div class="tiles">{#each tiles as t, i (i)}<AppIcon title={t.title} mark={t.mark} size={44} />{:else}{#each [0, 1, 2, 3] as i (i)}<b></b>{/each}{/each}</div>
  {:else if area === "Data and backups"}
    <div class="copies">{#each [3, 2, 1, 0] as i (i)}<span style:--i={i}>{#if !i}<Icon name="lock" size={16} />{/if}</span>{/each}</div>
  {:else if area === "Agents and changes"}
    <div class="crew"><Mascot mood="hello" size={34} /><Mascot mood="happy" size={50} /><Mascot mood="think" size={34} /></div>
  {:else if area === "AI models"}
    <div class="tiles">{#each models as m (m.id)}<AppIcon title={m.name} mark={mark([m.logo])} size={40} />{/each}<u></u><span class="home"><Icon name="home" size={18} /></span></div>
  {:else if area === "Mail"}
    <div class="mail"><Icon name="mail" size={20} /><span>you@<b>{domain}</b></span></div>
  {:else if area === "Machines and health"}
    <div class="rack">{#each [72, 44, 58] as w, i (i)}<span><i></i><u><s style:width="{w}%"></s></u></span>{/each}</div>
  {:else}
    <div class="words"><b>Aa</b><span><i></i><i></i><i></i></span></div>
  {/if}
</div>

<style>
  .art {
    height: 112px;
    display: grid;
    place-items: center;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--ink);
    overflow: hidden;
  }
  .track,
  .tiles,
  .crew,
  .faces {
    display: flex;
    align-items: center;
  }
  .track i {
    position: relative;
    width: 26px;
    height: 26px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
  .track i + i {
    margin-left: 14px;
  }
  .track i + i::before {
    content: "";
    position: absolute;
    right: 100%;
    width: 14px;
    border-top: 1.5px solid var(--line);
  }
  .track .ok {
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: none;
  }
  .track .ok + .ok::before {
    border-color: var(--ink);
  }
  .house {
    display: grid;
    grid-template-columns: repeat(4, 34px);
    gap: 8px;
    padding: 14px;
    border-radius: var(--r-lg);
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  .house span {
    height: 34px;
    display: grid;
    place-items: center;
    border-radius: 9px;
    background: var(--surface);
  }
  .faces span {
    width: 44px;
    height: 44px;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--surface);
    box-shadow: 0 0 0 3px var(--bg-page);
  }
  .faces span + span {
    margin-left: -10px;
  }
  .faces span:first-child {
    background: var(--ink);
    color: var(--bg-page);
  }
  .faces em {
    width: 28px;
    height: 28px;
    margin: 22px 0 0 -14px;
    z-index: 1;
    display: grid;
    place-items: center;
    border-radius: 50%;
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 3px var(--bg-page);
  }
  .tiles {
    gap: 10px;
  }
  .tiles > b {
    width: 44px;
    height: 44px;
    border-radius: 10px;
    background: var(--surface);
  }
  .tiles > u {
    width: 1.5px;
    height: 40px;
    background: var(--line);
  }
  .home {
    width: 40px;
    height: 40px;
    display: grid;
    place-items: center;
    border-radius: 9px;
    box-shadow: inset 0 0 0 1.5px var(--ink);
  }
  /* Copies, the newest in front and locked. */
  .copies {
    position: relative;
    width: 168px;
    height: 72px;
  }
  .copies span {
    position: absolute;
    right: calc(var(--i) * 30px);
    top: calc(var(--i) * 5px);
    width: 78px;
    height: calc(72px - var(--i) * 10px);
    display: grid;
    place-items: center;
    border-radius: var(--r-md);
    background: var(--surface);
    box-shadow: 0 0 0 2px var(--bg-page), inset 0 0 0 1.5px var(--line);
  }
  .copies span:last-child {
    background: var(--ink);
    color: var(--bg-page);
    box-shadow: 0 0 0 2px var(--bg-page);
  }
  .crew {
    gap: 22px;
  }
  .mail {
    display: flex;
    align-items: center;
    gap: 12px;
    max-width: calc(100% - 32px);
    padding: 12px 20px;
    border-radius: var(--r-pill);
    background: var(--surface);
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .mail span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .mail b {
    font-weight: 600;
    color: var(--ink);
  }
  .rack {
    display: grid;
    gap: 6px;
    width: 168px;
  }
  .rack span {
    display: grid;
    grid-template-columns: 7px minmax(0, 1fr);
    align-items: center;
    gap: 12px;
    padding: 8px 12px;
    border-radius: var(--r-sm);
    background: var(--surface);
  }
  .rack i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--ok);
  }
  .rack u {
    height: 5px;
    border-radius: 3px;
    background: var(--hl);
    overflow: hidden;
  }
  .rack s {
    display: block;
    height: 100%;
    border-radius: 3px;
    background: var(--ink);
    transform-origin: left;
  }
  .words {
    display: flex;
    align-items: center;
    gap: 18px;
  }
  .words b {
    font-size: 40px;
    font-weight: 600;
    letter-spacing: -0.04em;
  }
  .words span {
    display: grid;
    gap: 8px;
  }
  .words i {
    width: 96px;
    height: 5px;
    border-radius: 3px;
    background: var(--line);
  }
  .words i:last-child {
    width: 60px;
  }
  @media (prefers-reduced-motion: no-preference) {
    :global(:root[data-lv]) .track i,
    :global(:root[data-lv]) .house span,
    :global(:root[data-lv]) .faces > * {
      animation: pop 0.4s var(--ease) 0.15s backwards;
    }
    :global(:root[data-lv]) .rack s {
      animation: growx 0.6s var(--ease) 0.2s backwards;
    }
    :global(:root[data-lv]) .copies span {
      animation: rise 0.5s var(--ease) calc(0.45s - var(--i) * 0.1s) backwards;
    }
  }
</style>
