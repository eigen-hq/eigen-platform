<script lang="ts">
  // What uses an app and what it uses (E-530), from getWiring over a week:
  // declared by the manifests and agents, and measured. A picture first,
  // what uses it on the left and what it uses on the right; then each link
  // with how much. The numbers are the platform's.
  import { distinct } from "./tech";
  import { api, must } from "../../../lib/api/client";
  import type { components } from "../../../lib/api/schema";
  import { logoKeys, mark } from "../../../lib/logos";
  import { ago } from "../../../lib/time";
  import Failure from "../../../lib/ui/Failure.svelte";
  import AppIcon from "../../../ds/AppIcon.svelte";
  import Icon from "../../../ds/Icon.svelte";
  import type { IconName } from "../../../ds/icons";
  import Row from "../../../ds/page/Row.svelte";
  import Tech from "../../../ds/page/Tech.svelte";

  type Wiring = components["schemas"]["Wiring"];
  type Link = components["schemas"]["WiringLink"];
  type Kind = components["schemas"]["WiringNode"]["kind"];
  let { app, title }: { app: string; title: string } = $props();

  let view = $state<Wiring | null>(null);
  let failed = $state<unknown>(null);
  let tries = $state(0);
  $effect(() => {
    void tries;
    let gone = false;
    failed = null;
    api
      .GET("/v0/wiring", { params: { query: { app, range: "7d" } } })
      .then((r) => {
        if (!gone) view = must(r);
      })
      .catch((e) => {
        if (!gone) failed = e;
      });
    return () => {
      gone = true;
    };
  });

  const id = $derived(`app/${app}`);
  const node = (nid: string) => view?.nodes.find((n) => n.id === nid);
  const usedBy = $derived(view?.links.filter((l) => l.to === id) ?? []);
  const uses = $derived(view?.links.filter((l) => l.from === id) ?? []);
  const users = $derived([...new Set(usedBy.map((l) => l.from))]);
  const used = $derived([...new Set(uses.map((l) => l.to))]);
  const icons: Record<Kind, IconName> = { app: "apps", database: "db", agent: "robot", model: "ai", person: "user", platform: "cloud", other: "net" };
  const isApp = (nid: string) => ["app", "database"].includes(node(nid)?.kind ?? "") && nid.startsWith("app/");

  // In words from the other side: what it does with this app, or what this app does with it.
  const byWays: Record<Link["via"], string> = { sharedDatabase: "Shares its database", model: "Asks it", platformApi: "Calls the platform for it", agent: "Works on it", calls: "Calls it", tools: "Uses its tools for people" };
  const toWays: Record<Link["via"], string> = $derived({ sharedDatabase: "A database it shares", model: "Asked for answers", platformApi: "Called for its people", agent: "An agent of it", calls: `Called by ${title}`, tools: `Its tools, used for ${title}'s people` });
  const units: Record<string, [string, string]> = { calls: ["call", "calls"], toolCalls: ["tool call", "tool calls"], actions: ["action", "actions"], tokens: ["token", "tokens"], busyMinutes: ["busy minute", "busy minutes"] };
  function amount(l: Link) {
    if (!l.used) return "";
    const [one, many] = units[l.used.unit] ?? [l.used.unit, l.used.unit];
    const n = l.used.count;
    return `${n.toLocaleString("en")} ${n === 1 ? one : many} this week${l.used.peak ? `, up to ${l.used.peak} connections at once` : ""}`;
  }
  const said = $derived(`${users.length ? `${users.length} use ${title}` : `Nothing uses ${title}`}; ${used.length ? `it uses ${used.length}` : "it uses nothing"}`);
</script>

{#snippet face(nid: string, size: number)}
  {@const n = node(nid)}
  {#if isApp(nid)}<AppIcon title={n?.title ?? nid} mark={mark(logoKeys({ name: nid.slice(4) }))} {size} />{:else}<span class="mt neu"><Icon name={icons[n?.kind ?? "other"]} /></span>{/if}
{/snippet}

{#snippet side(ids: string[], none: string)}
  <span class="sd">
    {#each ids.slice(0, 4) as nid (nid)}<span class="nd">{@render face(nid, 22)}<span>{node(nid)?.title ?? nid}</span></span>{/each}
    {#if ids.length > 4}<small>and {ids.length - 4} more</small>{/if}
    {#if !ids.length}<small>{none}</small>{/if}
  </span>
{/snippet}

{#snippet wire(l: Link, other: string, ways: Record<Link["via"], string>)}
  {@const n = node(other)}
  {@const much = amount(l)}
  <Row title={n?.title ?? other} note={much ? `${ways[l.via]}, ${much}` : ways[l.via]} href={isApp(other) ? `/apps/${encodeURIComponent(other.slice(4))}` : undefined}>
    {#snippet lead()}{@render face(other, 32)}{/snippet}
    {#snippet trail()}{#if l.declared}<span class="okm">declared</span>{/if}{/snippet}
  </Row>
{/snippet}

{#if failed}
  <Failure error={failed} doing="reading what uses {title}" onretry={() => tries++} />
{:else if !view}
  <p class="ax-note">Reading …</p>
{:else}
  <div class="ap-h">
    <div class="ap-s">
      <span class="ap-n">What uses {title} and what it uses, in the last 7 days</span>
      <span class="ap-z"><span class="zs {users.length || used.length ? 'ok' : 'none'}"><i></i>{users.length ? `${users.length} ${users.length === 1 ? "uses" : "use"} it` : "Nothing uses it"}</span><span>{used.length ? `it uses ${used.length}` : "it uses nothing"}</span></span>
    </div>
  </div>
  <div class="ax-pic">
    <div class="wp" role="img" aria-label={said}>
      {@render side(users, "Nothing")}
      <span class="l" class:none={!users.length}><small>use it</small></span>
      <span class="hub"><AppIcon {title} mark={mark(logoKeys({ name: app }))} size={36} /><b>{title}</b></span>
      <span class="l" class:none={!used.length}><small>it uses</small></span>
      {@render side(used, "Nothing")}
    </div>
  </div>
  {#if usedBy.length}
    <h3 class="ax-h">Uses {title}</h3>
    <div class="ax-card">{#each usedBy as l (l.from + l.via)}{@render wire(l, l.from, byWays)}{/each}</div>
    <p class="ax-note">What breaks without {title}.</p>
  {/if}
  {#if uses.length}
    <h3 class="ax-h">{title} uses</h3>
    <div class="ax-card">{#each uses as l (l.to + l.via)}{@render wire(l, l.to, toWays)}{/each}</div>
  {/if}
  {#if !usedBy.length && !uses.length}<p class="ax-note">Nothing used {title} this week, and it used nothing. A declared link would show all the same.</p>{/if}
  {#each view.problems as p (p)}<p class="ax-note bad">{p}</p>{/each}
  <Tech
    cells={distinct([
      ["Measured", `${new Date(view.since).toLocaleString()} to ${new Date(view.at).toLocaleString()}`],
      ...view.links.map((l) => [`${l.from} to ${l.to}, ${l.via}`, `${l.declared ? "declared" : "measured"}${l.used ? `, ${l.used.count} ${l.used.unit}${l.used.last ? `, last ${ago(l.used.last)}` : ""}` : ", nothing measured"}`] as [string, string]),
    ])}
  />
{/if}

<style>
  /* The picture: what uses it, the app, what it uses, joined by lines. */
  .wp {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(40px, 0.6fr) auto minmax(40px, 0.6fr) minmax(0, 1fr);
    align-items: center;
    gap: 8px;
  }
  .sd {
    display: grid;
    gap: 6px;
    min-width: 0;
    font-size: var(--t-sm);
  }
  .sd:last-child {
    justify-items: end;
  }
  .sd small {
    color: var(--mute);
    font-size: var(--t-cap);
  }
  .nd {
    display: flex;
    align-items: center;
    gap: 8px;
    min-width: 0;
  }
  .nd > span:last-child {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .nd .mt {
    width: 22px;
    height: 22px;
    flex: none;
  }
  .hub {
    display: grid;
    justify-items: center;
    gap: 4px;
    padding: 10px 14px;
    border-radius: var(--r-md);
    background: var(--surface);
    font-size: var(--t-sm);
    text-align: center;
  }
  .l {
    position: relative;
    display: grid;
    place-items: center;
    height: 36px;
  }
  .l::before {
    content: "";
    position: absolute;
    left: 0;
    right: 0;
    top: 50%;
    border-top: 1.5px solid var(--viz);
  }
  .l.none::before {
    border-top: 1.5px dashed var(--line);
  }
  .l small {
    position: relative;
    padding: 0 6px;
    background: var(--bg-page);
    color: var(--mute);
    font-size: var(--t-cap);
    transform: translateY(-12px);
    white-space: nowrap;
  }
  @container sheet (max-width: 520px) {
    .wp {
      grid-template-columns: minmax(0, 1fr);
      justify-items: center;
    }
    .sd,
    .sd:last-child {
      justify-items: center;
    }
    .l {
      width: 100%;
      height: 28px;
    }
    .l::before {
      left: 50%;
      right: auto;
      top: 0;
      bottom: 0;
      border-top: 0;
      border-left: 1.5px solid var(--viz);
    }
    .l.none::before {
      border-top: 0;
      border-left: 1.5px dashed var(--line);
    }
    .l small {
      transform: translateX(44px);
    }
  }
</style>
