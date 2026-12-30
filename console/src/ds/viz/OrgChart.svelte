<script lang="ts" module>
  import type { Mark } from "../../lib/logos";
  /** One person or agent in the chart; tone and note only when something stands out, and the one press that helps. */
  export type OrgHelp = { label: string; aria: string; off?: boolean; go: () => void };
  export type OrgMember = { key: string; name: string; initials?: string; agent?: boolean; admin?: boolean; note?: string; tone?: "warn" | "idle" | "sleep"; off?: boolean; fresh?: boolean; done?: string; help?: OrgHelp };
  export type OrgBox = { key: string; name: string; apps: { title: string; mark?: Mark }[]; members: OrgMember[]; teams?: { key: string; name: string; members: OrgMember[] }[] };
</script>

<script lang="ts">
  // The company as a tree (E-552, E-1800): its name on top, one trunk
  // down between the departments and a branch into each, with everyone in it
  // as a face. Whoever needs a hand has the press that helps
  // right under their name. A department's head shows the apps it opens.
  import Icon from "@cell/ui/Icon.svelte";
  import Mascot from "@cell/ui/Mascot.svelte";
  import AppIcon from "../AppIcon.svelte";
  import Strands from "./Strands.svelte";
  import { hue } from "./Wires.svelte";

  let { root, boxes, onpick, onbox }: { root: string; boxes: OrgBox[]; onpick: (key: string) => void; onbox?: (key: string) => void } = $props();
  /** More faces than this stand behind one press. */
  const MOST = 12;
  let all = $state<Record<string, boolean>>({});
  let w = $state(0), og = $state<HTMLElement>(), top = $state<HTMLElement>(), deps = $state<HTMLElement>();
  let at = $state.raw<{ x: number; y: number; w: number; h: number }[]>([]), from = $state(0);
  $effect(() => {
    void boxes;
    if (!deps || !og) return;
    const read = () => {
      from = top?.offsetHeight ?? 0;
      at = ([...deps!.children] as HTMLElement[]).map((b) => ({ x: deps!.offsetLeft + b.offsetLeft, y: deps!.offsetTop + b.offsetTop, w: b.offsetWidth, h: b.offsetHeight }));
    };
    const ro = new ResizeObserver(read);
    ro.observe(og);
    for (const b of deps.children) ro.observe(b);
    return () => ro.disconnect();
  });
  // One trunk down the gap nearest the middle, one branch into each box: across just above it, then in.
  const lines = $derived.by(() => {
    const first = at[0]?.y, row = at.filter((b) => b.y === first);
    if (first === undefined || row.length < 2) return [];
    const mid = w / 2, R = 14;
    const gap = row.slice(1).map((b, i) => (row[i]!.x + row[i]!.w + b.x) / 2).reduce((a, g) => (Math.abs(g - mid) < Math.abs(a - mid) - 1 ? g : a));
    const line = (id: string, x: number, d: string) => ({ id, d, color: hue(Math.min(0.99, x / w)), flow: 0.25, look: "lit" as const });
    /** From a point down, across at a height and down again, round where it turns. */
    const bend = (x0: number, y0: number, bus: number, x: number, y: number) => {
      const r = Math.min(R, Math.abs(x - x0) / 2, bus - y0, y - bus), s = Math.sign(x - x0);
      return r < 1 ? `M${x0} ${y0}L${x0} ${y}` : `M${x0} ${y0}L${x0} ${bus - r}Q${x0} ${bus} ${x0 + s * r} ${bus}L${x - s * r} ${bus}Q${x} ${bus} ${x} ${bus + r}L${x} ${y}`;
    };
    const top = (first + from) / 2, last = Math.max(...at.map((b) => b.y)), more = last > first;
    return [
      ...(more ? [line("/", gap, `${bend(mid, from, top, gap, first)}L${gap} ${last - 18 - R}`)] : []),
      ...at.map((b, i) => {
        const x = b.x + b.w / 2, id = boxes[i]?.key ?? String(i);
        return line(id, x, b.y === first ? bend(mid, from, top, x, b.y) : bend(gap, b.y - 18 - R, b.y - 18, x, b.y));
      }),
    ];
  });
</script>

{#snippet member(m: OrgMember)}
  <li class="og-m" class:off={m.off} class:ag={m.agent} class:fresh={m.fresh}>
    <button type="button" class="og-p" onclick={() => onpick(m.key)}>
      <span class="og-f">
        {#if m.agent}<Mascot mood="neutral" size={56} ring />{:else}<span class="fa" aria-hidden="true" data-i={m.initials}></span>{/if}
        {#if m.tone === "warn"}<i class="og-w" aria-hidden="true"></i>{/if}
      </span>
      <b>{m.name}</b>{" "}
      {#if m.note}<small>{m.note}</small>{:else if m.admin}<small>Admin</small>{/if}
    </button>
    {#if m.done}<span class="og-ok" role="status"><Icon name="check" size={14} />{m.done}</span>
    {:else if m.help}<button type="button" class="b sm" disabled={m.help.off} aria-label={m.help.aria} onclick={m.help.go}>{m.help.label}</button>{/if}
  </li>
{/snippet}

{#snippet faces(key: string, members: OrgMember[])}
  {@const more = members.length > MOST && !all[key]}
  <ul>
    {#each more ? members.slice(0, MOST - 1) : members as m (m.key)}{@render member(m)}{/each}
    {#if more}<li class="og-m"><button type="button" class="og-p" onclick={() => (all[key] = true)}><span class="og-f"><span class="fa og-more" aria-hidden="true">+{members.length - MOST + 1}</span></span><b>Show all</b></button></li>{/if}
  </ul>
{/snippet}

{#snippet head(b: { key: string; name: string; apps: { title: string; mark?: Mark }[] }, sub = false)}
  {#if onbox && !b.key.startsWith("/")}
    <button type="button" class="og-h" class:sub onclick={() => onbox(b.key)} title="{b.name}: {b.apps.length === 1 ? '1 app' : `${b.apps.length} apps`}. Who may use what">
      <b>{b.name}</b>{@render icons(b.apps)}
    </button>
  {:else}
    <div class="og-h" class:sub><b>{b.name}</b>{@render icons(b.apps)}</div>
  {/if}
{/snippet}

{#snippet icons(apps: { title: string; mark?: Mark }[])}
  {#if apps.length}
    <span class="pi" title={apps.map((a) => a.title).join(", ")}>
      {#each apps.slice(0, apps.length > 4 ? 3 : 4) as a, i (i)}<AppIcon title={a.title} mark={a.mark} size={24} />{/each}
      {#if apps.length > 4}<em>+{apps.length - 3}</em>{/if}
    </span>
  {/if}
{/snippet}

<div class="og" role="group" aria-label="Org chart" bind:this={og} bind:clientWidth={w}>
  <div class="og-lines">{#if w && lines.length}<Strands strands={lines} width={w} area={og} />{/if}</div>
  <div class="og-top" bind:this={top}><div class="og-root"><b>{root}</b></div></div>
  {#if boxes.length}
    <div class="og-deps" bind:this={deps}>
      {#each boxes as b (b.key)}
        <div class="og-d">
          {@render head(b)}
          {#if b.members.length}{@render faces(b.key, b.members)}{/if}
          {#each b.teams ?? [] as t (t.key)}
            {@render head({ ...t, apps: [] }, true)}
            {#if t.members.length}{@render faces(t.key, t.members)}{:else}<span class="og-0">nobody yet</span>{/if}
          {/each}
          {#if !b.members.length && !b.teams?.some((t) => t.members.length)}<span class="og-0">nobody yet</span>{/if}
        </div>
      {/each}
    </div>
  {/if}
</div>

<style>
  .og {
    position: relative;
    margin-top: var(--s4);
  }
  .og-lines {
    position: absolute;
    inset: 0;
    pointer-events: none;
  }
  .og-top {
    position: relative;
    display: flex;
    justify-content: center;
  }
  .og-root {
    display: grid;
    gap: 2px;
    justify-items: center;
    text-align: center;
    padding: 14px 28px;
    border-radius: var(--r-md);
    background: var(--bg-page);
    color: var(--ink);
    min-width: 200px;
  }
  .og-root b {
    font-size: var(--t-lead);
    font-weight: 600;
    letter-spacing: var(--tr-s);
  }
  .og-deps {
    position: relative;
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(100%, calc(252px * var(--k))), 1fr));
    gap: 36px 28px;
    margin-top: 52px;
  }
  .og-d {
    display: flex;
    flex-direction: column;
    gap: var(--s2);
    padding: var(--s3);
    border-radius: var(--r-md);
    background: var(--bg-page);
    min-width: 0;
  }
  .og-h {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    padding: 4px 6px 4px 8px;
    border-radius: var(--r-sm);
    border: 0;
    background: none;
    font: inherit;
    color: inherit;
    text-align: left;
    min-height: 36px;
  }
  button.og-h {
    cursor: pointer;
    transition: background var(--d1) var(--ease);
  }
  button.og-h:hover,
  button.og-h:focus-visible {
    background: var(--tint-ink);
  }
  .og-h b {
    font-size: var(--t-body);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .og-h.sub b {
    font-size: var(--t-sm);
    color: var(--mute);
  }
  .pi {
    display: flex;
    align-items: center;
    gap: 4px;
    flex: none;
  }
  .pi em {
    font-style: normal;
    font-size: var(--t-cap);
    color: var(--mute);
    margin-left: 2px;
    font-variant-numeric: tabular-nums;
  }
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, calc(120px * var(--k))), 1fr));
    gap: 6px;
    margin: 0;
    padding: 0;
    list-style: none;
  }
  .og-m {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 8px;
    min-width: 0;
    padding-bottom: 8px;
    border-radius: var(--r-md);
    transition: background var(--d1) var(--ease);
  }
  .og-m:hover {
    background: var(--tint-ink);
  }
  .og-p {
    display: grid;
    justify-items: center;
    gap: 2px;
    width: 100%;
    padding: 10px 4px 0;
    border: 0;
    border-radius: var(--r-md);
    background: none;
    color: inherit;
    font: inherit;
    text-align: center;
    cursor: pointer;
  }
  .og-p b {
    max-width: 100%;
    font-size: var(--t-sm);
    font-weight: 600;
    letter-spacing: var(--tr-s);
    line-height: 1.3;
    overflow-wrap: anywhere;
  }
  .og-p small {
    font-size: var(--t-cap);
    color: var(--mute);
    line-height: 1.35;
    text-wrap: balance;
  }
  .og-f {
    position: relative;
    margin-bottom: 6px;
    transition: transform var(--d2) var(--ease);
  }
  .og-p:is(:hover, :focus-visible) .og-f {
    transform: translateY(-3px);
  }
  .fa {
    width: 56px;
    height: 56px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    background: color-mix(in oklch, var(--ink) 12%, var(--bg-page));
    color: var(--ink);
    font-size: var(--t-sm);
    font-weight: 600;
  }
  .og-more {
    background: none;
    box-shadow: inset 0 0 0 1.5px var(--line);
  }
  .og-m.off .fa {
    color: var(--mute);
    background: color-mix(in oklch, var(--ink) 5%, var(--bg-page));
  }
  .og-m.fresh .fa {
    background: transparent;
    box-shadow: inset 0 0 0 1.5px color-mix(in oklch, var(--ink) 25%, transparent);
    color: var(--mute);
  }
  .og-w {
    position: absolute;
    right: 0;
    top: 0;
    width: 12px;
    height: 12px;
    border-radius: 50%;
    background: var(--warn);
    box-shadow: 0 0 0 3px var(--bg-page);
  }
  .og-m .b {
    background: var(--tint2);
    margin-top: auto;
  }
  .og-ok {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-cap);
  }
  .og-0 {
    padding: 0 8px 8px;
    font-size: var(--t-cap);
    color: var(--mute);
  }
  /* One beside the other no longer fits: the boxes stand under the name. */
  @container sec (max-width: 560px) {
    .og-deps {
      gap: var(--s3);
      margin-top: var(--s3);
    }
  }
</style>
