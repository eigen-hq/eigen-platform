<script lang="ts">
  import { backCloses, went } from "../ds/back";
  // Search (E-552): a place, an app, or, when nothing fits, a question for
  // the agent. Arrows move, Enter opens, Esc closes.
  import { onMount } from "svelte";
  import { dialog } from "@cell/ui/keyboard";
  import Icon from "@cell/ui/Icon.svelte";
  import type { IconName } from "@cell/ui/icons";
  import { api } from "../lib/api/client";
  import type { components } from "../lib/api/schema";
  import { logoKeys, mark } from "../lib/logos";
  import { itemPath } from "../lib/route";
  import { seen } from "../lib/seen";
  import AppIcon from "../ds/AppIcon.svelte";
  import { wishes } from "../pages/start";
  import { task } from "../lib/task";
  import { ago } from "../lib/time";
  import { ask } from "./ask.svelte";
  import { AREAS, MOVE, SETTINGS, START_TABS, visible, type Area, type Place, type Role } from "./nav";

  type S = components["schemas"];
  let { role, onclose }: { role: Role; onclose: () => void } = $props();

  type Hit = { key?: string; label: string; note: string; icon: IconName; href?: string; words?: string; app?: S["App"] };
  let q = $state("");
  let active = $state(0);
  let apps = $state<Hit[]>([]);
  const been = seen();
  // What people asked the agents: by its words or its number, once there is something to look for.
  let talks = $state<Hit[]>([]);

  const areas = AREAS.filter((a): a is Area => typeof a !== "string" && visible(a, role));
  const guide: Place = { href: "/guide", label: "Guide", icon: "book", words: "help how to" };
  const places: Hit[] = [...START_TABS, ...areas.flatMap((a): Place[] => (a.tabs.length ? a.tabs.map((t) => ({ ...t, words: `${t.words ?? ""} ${a.label}` })) : [a])), MOVE, SETTINGS, guide]
    .filter((p, i, all) => visible(p, role) && all.findIndex((x) => x.href === p.href) === i)
    .map((p) => ({ label: p.label, note: "", words: p.words, icon: p.icon, href: p.href }));

  onMount(() => {
    if (role === "none") return;
    api.GET("/v0/apps").then(
      (r) => (apps = (r.data ?? []).map((a) => ({ label: a.title || a.name, note: "App", words: a.name, icon: "apps" as IconName, href: itemPath("/apps", a.name), app: a }))),
      (e: unknown) => console.error("search: the apps did not load", e),
    );
    if (ask.can)
      api.GET("/v0/tasks").then(
        (r) => (talks = (r.data ?? []).filter((t) => t.kind === "ask").map((t) => ({ label: task(t, "", false), note: `Conversation · ${t.name} · ${ago(t.finishedAt ?? t.createdAt)}`, icon: "chat" as IconName, href: itemPath("/agents", t.name) }))),
        (e: unknown) => console.error("search: the conversations did not load", e),
      );
  });

  // Before a word is typed (E-1824): where one was last, and what people come for most.
  const open = $derived.by((): Part[] => {
    const all = [...apps, ...places], last = been.map((href) => all.find((h) => h.href === href)).filter((h): h is Hit => !!h && h.href !== location.pathname).slice(0, 4);
    const rest = last.some((h) => h.app) || !apps.length ? [] : apps.filter((h) => !last.includes(h)).slice(0, 4);
    const deeds = wishes(role === "admin").map((w): Hit => ({ label: w.label, note: "", icon: w.icon, href: w.href }));
    const parts: Part[] = [{ name: "Recent", hits: last }, { name: "Apps", hits: rest }, { name: "Actions", hits: deeds }].filter((p) => p.hits.length);
    return parts.length ? parts : [{ name: "", hits: places.slice(0, 7) }];
  });
  type Part = { name: string; hits: Hit[] };
  const found = $derived.by(() => {
    const t = q.trim().toLowerCase();
    const all = [...places, ...apps];
    const deeds = wishes(role === "admin").map((w): Hit => ({ label: w.label, note: "", icon: w.icon, href: w.href }));
    const found = [...all, ...deeds].filter((h) => `${h.label} ${h.words ?? ""}`.toLowerCase().includes(t)).sort((a, b) => Number(b.label.toLowerCase().startsWith(t)) - Number(a.label.toLowerCase().startsWith(t)));
    const said = t.length > 1 ? talks.filter((h) => `${h.label} ${h.note}`.toLowerCase().includes(t)).slice(0, 3) : [];
    return [...found.slice(0, 8 - said.length), ...said, ...(ask.can ? [{ label: `Ask the agent: “${q.trim()}”`, note: "It answers right here, in the corner", icon: "spark" as IconName }] : [])];
  });
  const parts = $derived(q.trim() ? [{ name: "", hits: found }] : open);
  const hits = $derived(parts.flatMap((p) => p.hits));
  $effect(() => {
    void q;
    active = 0;
  });

  $effect(() => backCloses(() => onclose()));

  function go(h: Hit) {
    onclose();
    if (h.href) {
      went(h.href);
      dispatchEvent(new PopStateEvent("popstate"));
    } else ask.open(q.trim());
  }
  function keys(e: KeyboardEvent) {
    if (e.key === "ArrowDown") (e.preventDefault(), (active = Math.min(hits.length - 1, active + 1)));
    else if (e.key === "ArrowUp") (e.preventDefault(), (active = Math.max(0, active - 1)));
    else if (e.key === "Enter" && hits[active]) (e.preventDefault(), go(hits[active]!));
  }
</script>

<svelte:window onkeydown={(e) => e.key === "Escape" && onclose()} />

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<div class="over" onclick={onclose}>
  <div class="box" role="dialog" aria-label="Search" tabindex="-1" use:dialog onclick={(e) => e.stopPropagation()}>
    <label class="in">
      <Icon name="search" size={18} />
      <input data-first bind:value={q} onkeydown={keys} type="text" placeholder="An app, a place or a question" autocomplete="off" spellcheck="false" aria-label="Search" aria-controls="hits" />
      <kbd class="kbd">Esc</kbd>
      <button type="button" class="x" aria-label="Close" onclick={onclose}><Icon name="x" size={14} /></button>
    </label>
    <div id="hits" role="listbox" aria-label="Results">
      {#each parts as p (p.name)}
        <div role="group" aria-label={p.name || "Results"}>
          {#if p.name}<span class="grp" aria-hidden="true">{p.name}</span>{/if}
          {#each p.hits as h (h)}
            {@const i = hits.indexOf(h)}
            <button role="option" aria-selected={i === active} class:act={i === active} onpointermove={() => (active = i)} onclick={() => go(h)}>
              {#if h.app}<AppIcon title={h.label} mark={mark(logoKeys(h.app))} size={32} />{:else}<span class="ic"><Icon name={h.icon} /></span>{/if}<span class="nm">{h.label}{#if h.note}<small>{h.note}</small>{/if}</span>
            </button>
          {/each}
        </div>
      {/each}
    </div>
  </div>
</div>

<style>
  .over {
    position: fixed;
    inset: 0;
    z-index: 70;
    display: flex;
    justify-content: center;
    align-items: flex-start;
    padding: 64px var(--s4) 0 calc(var(--nav-w) + var(--s4));
    background: rgba(0, 0, 0, 0.32);
    animation: fadein 0.18s ease both;
  }
  .box {
    width: min(560px, 100%);
    padding: 6px;
    border-radius: var(--r-lg);
    background: var(--bg-page);
    box-shadow: var(--shadow-lg);
    outline: 0;
    animation: popin 0.22s var(--ease) both;
  }
  .in {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 48px;
    padding: 0 12px;
    color: var(--mute);
    box-shadow: 0 1px 0 var(--edge);
  }
  .in input {
    flex: 1;
    min-width: 0;
    border: 0;
    outline: 0;
    background: transparent;
    font-size: var(--t-lead);
    color: var(--ink);
  }
  #hits {
    display: grid;
    gap: 2px;
    padding: 6px 2px 2px;
    border-top: 1px solid var(--hl);
  }
  #hits {
    max-height: calc(100dvh - 160px);
    overflow-y: auto;
  }
  #hits > div + div {
    margin-top: var(--s2);
  }
  .grp {
    display: block;
    padding: var(--s2) 12px 4px;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  #hits button {
    width: 100%;
    display: grid;
    grid-template-columns: 32px minmax(0, 1fr);
    gap: 12px;
    align-items: center;
    padding: 8px 12px;
    border: 0;
    border-radius: var(--r-md);
    background: transparent;
    text-align: left;
    font-size: var(--t-sm);
  }
  #hits button.act {
    background: var(--tint-ink);
  }
  .ic {
    width: 32px;
    height: 32px;
    border-radius: var(--r-sm);
    display: grid;
    place-items: center;
    background: var(--surface);
  }
  .nm {
    font-weight: 600;
    min-width: 0;
  }
  small {
    display: block;
    font-weight: 400;
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .x {
    display: none;
  }
  /* On a phone it starts at the top, over the keyboard, and closes with a tap. */
  @media (max-width: 720px) {
    .over {
      padding: var(--s2) var(--s2) 0;
    }
    #hits {
      max-height: calc(100dvh - 84px);
      overflow-y: auto;
      overscroll-behavior: contain;
    }
    kbd {
      display: none;
    }
    .x {
      flex: none;
      width: 32px;
      height: 32px;
      border: 0;
      border-radius: 50%;
      display: grid;
      place-items: center;
      background: var(--surface);
      color: var(--ink);
    }
  }
</style>
